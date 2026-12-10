// Setup Sync service for Sopwith Camel.
// Stores licenses (hash only) and opaque encrypted snapshots. It never sees plaintext.
// API contract matches internal/setupsync (Go client).

interface D1Result<T = unknown> {
	results: T[];
	meta: { changes: number };
}
interface D1PreparedStatement {
	bind(...values: unknown[]): D1PreparedStatement;
	first<T = unknown>(): Promise<T | null>;
	run(): Promise<D1Result>;
}
interface D1Database {
	prepare(query: string): D1PreparedStatement;
	batch(statements: D1PreparedStatement[]): Promise<D1Result[]>;
}

interface Env {
	DB: D1Database;
	STRIPE_WEBHOOK_SECRET?: string;
	STRIPE_SECRET_KEY?: string;
	STRIPE_PRICE_YEARLY?: string;
	STRIPE_PRICE_QUARTERLY?: string;
	STRIPE_PRICE_ID?: string;
	RESEND_API_KEY?: string;
	EMAIL_FROM?: string;
	ADMIN_TOKEN?: string;
}

const MAX_BLOB_BYTES = 256 * 1024;
const GRACE_DAYS = 7;
const DAY_MS = 86_400_000;

const json = (body: unknown, status = 200): Response =>
	new Response(JSON.stringify(body), {
		status,
		headers: { 'content-type': 'application/json', 'cache-control': 'no-store' },
	});

const err = (status: number, message: string, extra: Record<string, unknown> = {}) =>
	json({ error: message, ...extra }, status);

const hex = (buf: ArrayBuffer | Uint8Array): string =>
	[...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, '0')).join('');

async function sha256Hex(text: string): Promise<string> {
	return hex(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)));
}

function timingSafeEqual(a: string, b: string): boolean {
	const ea = new TextEncoder().encode(a);
	const eb = new TextEncoder().encode(b);
	if (ea.length !== eb.length) return false;
	let diff = 0;
	for (let i = 0; i < ea.length; i++) diff |= ea[i] ^ eb[i];
	return diff === 0;
}

function newLicenseKey(): string {
	const raw = crypto.getRandomValues(new Uint8Array(20));
	return 'sc_' + hex(raw);
}

async function insertLicense(
	env: Env,
	key: string,
	expiresAt: number,
	note: string | null,
	subscription: string | null,
): Promise<void> {
	await env.DB.prepare(
		'INSERT INTO licenses (hash, expires_at, note, stripe_subscription, created_at) VALUES (?, ?, ?, ?, ?)',
	)
		.bind(await sha256Hex(key), expiresAt, note, subscription, Date.now())
		.run();
}

interface License {
	hash: string;
	expires_at: number;
}

async function authenticate(req: Request, env: Env): Promise<License | Response> {
	const header = req.headers.get('authorization') ?? '';
	if (!header.startsWith('Bearer ') || header.length < 12) return err(401, 'missing license key');
	const hash = await sha256Hex(header.slice(7));
	const lic = await env.DB.prepare('SELECT hash, expires_at FROM licenses WHERE hash = ?')
		.bind(hash)
		.first<License>();
	if (!lic) return err(401, 'invalid license key');
	if (lic.expires_at <= Date.now()) {
		return err(402, 'license expired on ' + new Date(lic.expires_at).toISOString().slice(0, 10));
	}
	return lic;
}

async function handleSnapshot(req: Request, env: Env, lic: License): Promise<Response> {
	if (req.method === 'GET') {
		const row = await env.DB.prepare('SELECT revision, updated_at, envelope FROM snapshots WHERE hash = ?')
			.bind(lic.hash)
			.first<{ revision: number; updated_at: number; envelope: string }>();
		if (!row) return err(404, 'no snapshot stored yet');
		return json({
			revision: row.revision,
			updatedAt: new Date(row.updated_at).toISOString(),
			envelope: JSON.parse(row.envelope),
		});
	}
	if (req.method !== 'PUT') return err(405, 'method not allowed');

	const baseHeader = req.headers.get('x-base-revision');
	const base = baseHeader === null ? NaN : Number(baseHeader);
	if (!Number.isInteger(base) || base < 0) return err(400, 'X-Base-Revision header required');

	const raw = await req.text();
	if (raw.length > MAX_BLOB_BYTES) return err(413, 'snapshot too large');
	let env_: { v?: number; ct?: string };
	try {
		env_ = JSON.parse(raw);
	} catch {
		return err(400, 'invalid envelope: not JSON');
	}
	if (env_.v !== 1 || !env_.ct) return err(400, 'not a valid encrypted snapshot');

	const now = Date.now();
	let changed = 0;
	if (base === 0) {
		const res = await env.DB.prepare(
			'INSERT INTO snapshots (hash, revision, updated_at, envelope) VALUES (?, 1, ?, ?) ON CONFLICT(hash) DO NOTHING',
		)
			.bind(lic.hash, now, raw)
			.run();
		changed = res.meta.changes;
	} else {
		const res = await env.DB.prepare(
			'UPDATE snapshots SET revision = revision + 1, updated_at = ?, envelope = ? WHERE hash = ? AND revision = ?',
		)
			.bind(now, raw, lic.hash, base)
			.run();
		changed = res.meta.changes;
	}
	if (changed !== 1) {
		const cur = await env.DB.prepare('SELECT revision FROM snapshots WHERE hash = ?')
			.bind(lic.hash)
			.first<{ revision: number }>();
		return err(409, 'another machine pushed first; pull before pushing', { revision: cur?.revision ?? 0 });
	}
	return json({ revision: base + 1, updatedAt: new Date(now).toISOString() });
}

// ---- Stripe ---------------------------------------------------------------

async function verifyStripeSignature(body: string, header: string, secret: string): Promise<boolean> {
	const parts = Object.fromEntries(
		header.split(',').map((p) => {
			const i = p.indexOf('=');
			return [p.slice(0, i), p.slice(i + 1)];
		}),
	);
	const t = Number(parts['t']);
	if (!t || Math.abs(Date.now() / 1000 - t) > 300) return false;
	const key = await crypto.subtle.importKey(
		'raw',
		new TextEncoder().encode(secret),
		{ name: 'HMAC', hash: 'SHA-256' },
		false,
		['sign'],
	);
	const mac = await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(`${t}.${body}`));
	return timingSafeEqual(hex(mac), parts['v1'] ?? '');
}

interface StripeEvent {
	id: string;
	type: string;
	data: { object: Record<string, any> };
}

async function handleStripe(req: Request, env: Env): Promise<Response> {
	if (req.method !== 'POST') return err(405, 'method not allowed');
	if (!env.STRIPE_WEBHOOK_SECRET) return err(503, 'billing not configured');
	const body = await req.text();
	const ok = await verifyStripeSignature(body, req.headers.get('stripe-signature') ?? '', env.STRIPE_WEBHOOK_SECRET);
	if (!ok) return err(400, 'invalid signature');

	const event = JSON.parse(body) as StripeEvent;
	// Stripe retries webhooks; process each event once.
	const seen = await env.DB.prepare('INSERT INTO stripe_events (id, received_at) VALUES (?, ?) ON CONFLICT(id) DO NOTHING')
		.bind(event.id, Date.now())
		.run();
	if (seen.meta.changes === 0) return json({ received: true, duplicate: true });

	const obj = event.data.object;
	if (event.type === 'checkout.session.completed' && obj.payment_status !== 'unpaid') {
		const key = newLicenseKey();
		const subscription: string | null = obj.subscription ?? null;
		const email: string | null = obj.customer_details?.email ?? null;
		let expires = Date.now() + (365 + GRACE_DAYS) * DAY_MS;
		if (subscription && env.STRIPE_SECRET_KEY) {
			const subRes = await fetch(`https://api.stripe.com/v1/subscriptions/${encodeURIComponent(subscription)}`, {
				headers: { authorization: `Bearer ${env.STRIPE_SECRET_KEY}` },
			});
			if (subRes.ok) {
				const sub = (await subRes.json()) as { status?: string; trial_end?: number | null; current_period_end?: number };
				if (sub.status === 'trialing' && sub.trial_end) {
					expires = sub.trial_end * 1000;
				} else if (sub.current_period_end) {
					expires = sub.current_period_end * 1000 + GRACE_DAYS * DAY_MS;
				}
			}
		} else if (obj.payment_status === 'no_payment_required') {
			expires = Date.now() + 7 * DAY_MS;
		}
		await insertLicense(env, key, expires, email, subscription);
		await env.DB.prepare('INSERT INTO pending_keys (session_id, license_key, created_at) VALUES (?, ?, ?)')
			.bind(obj.id, key, Date.now())
			.run();
		if (email && env.RESEND_API_KEY) {
			await sendLicenseEmail(env, email, key, expires);
		}
	} else if (event.type === 'invoice.paid' && obj.subscription && Number(obj.amount_paid ?? 0) > 0) {
		const periodEnd: number | undefined = obj.lines?.data?.[0]?.period?.end;
		if (periodEnd) {
			await env.DB.prepare('UPDATE licenses SET expires_at = ? WHERE stripe_subscription = ?')
				.bind(periodEnd * 1000 + GRACE_DAYS * DAY_MS, obj.subscription)
				.run();
		}
	} else if (
		(event.type === 'customer.subscription.updated' || event.type === 'customer.subscription.deleted') &&
		obj.id
	) {
		// Cancelling during a trial or paid cycle preserves access until the scheduled end date.
		const nowSec = Math.floor(Date.now() / 1000);
		const endSec = obj.trial_end && obj.trial_end > nowSec ? Number(obj.trial_end) : Number(obj.current_period_end ?? 0);
		if (endSec > 0) {
			await env.DB.prepare('UPDATE licenses SET expires_at = MAX(expires_at, ?) WHERE stripe_subscription = ?')
				.bind(endSec * 1000, obj.id)
				.run();
		}
	}
	return json({ received: true });
}

async function sendLicenseEmail(env: Env, to: string, key: string, expiresAt: number): Promise<void> {
	if (!env.RESEND_API_KEY) return;
	const from = env.EMAIL_FROM || 'Sopwith Camel <noreply@chunnylab.com>';
	const exp = new Date(expiresAt).toISOString().slice(0, 10);
	await fetch('https://api.resend.com/emails', {
		method: 'POST',
		headers: {
			authorization: `Bearer ${env.RESEND_API_KEY}`,
			'content-type': 'application/json',
		},
		body: JSON.stringify({
			from,
			to: [to],
			subject: 'Your Sopwith Camel Plus License Key',
			text:
				`Thank you for supporting Sopwith Camel!\n\n` +
				`License key: ${key}\nValid until: ${exp}\n\n` +
				`Sign in on your machine:\n  sopwith-camel setup login ${key}\n\n` +
				`Manage your license anytime at:\n  https://sopwith.chunnylab.com/portal\n`,
		}),
	}).catch((e) => console.error('email send failed', e));
}

const esc = (s: string): string =>
	s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

const page = (title: string, bodyHtml: string, activeNav: 'home' | 'portal' | 'welcome' = 'home'): Response =>
	new Response(
		`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
			`<title>${esc(title)}</title><style>` +
			`:root{--bg:#f7f4ee;--card:#ffffff;--ink:#1c1917;--muted:#6b645c;--line:#e7e1d7;--accent:#c85a17;--accent-soft:#fff4ec;--ok:#15803d;--ok-bg:#dcfce7;--warn:#b91c1c;--warn-bg:#fee2e2}` +
			`*{box-sizing:border-box}body{margin:0;font:15px/1.6 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;color:var(--ink);background:var(--bg)}` +
			`.nav{border-bottom:1px solid var(--line);background:rgba(255,255,255,.85);backdrop-filter:blur(8px);position:sticky;top:0;z-index:10}` +
			`.nav-in{max-width:60rem;margin:0 auto;padding:.85rem 1.25rem;display:flex;align-items:center;justify-content:space-between;gap:1rem}` +
			`.brand{display:flex;align-items:center;gap:.6rem;font-weight:800;font-size:1.05rem;letter-spacing:-.02em;color:var(--ink);text-decoration:none}` +
			`.brand-badge{font-size:.7rem;font-weight:700;padding:.15rem .5rem;border-radius:999px;background:var(--accent-soft);color:var(--accent);border:1px solid #f4d3b8}` +
			`.nav-links{display:flex;align-items:center;gap:.5rem;flex-wrap:wrap}` +
			`.nav-link{padding:.4rem .75rem;border-radius:8px;text-decoration:none;color:var(--muted);font-weight:600;font-size:.88rem}` +
			`.nav-link:hover,.nav-link.is-active{color:var(--ink);background:#efeae0}` +
			`.wrap{max-width:60rem;margin:0 auto;padding:2.5rem 1.25rem 4rem}` +
			`h1{font-size:clamp(1.85rem,4vw,2.65rem);line-height:1.12;letter-spacing:-.035em;margin:0 0 .75rem}` +
			`h2{font-size:1.35rem;letter-spacing:-.02em;margin:0 0 .5rem}h3{font-size:1rem;margin:0 0 .35rem}` +
			`.lead{font-size:1.08rem;color:var(--muted);max-width:42rem;margin:0 0 1.5rem}` +
			`.hero-actions{display:flex;gap:.75rem;flex-wrap:wrap;align-items:center;margin-bottom:2rem}` +
			`.btn{display:inline-flex;align-items:center;justify-content:center;gap:.4rem;padding:.65rem 1.15rem;border-radius:10px;text-decoration:none;font-weight:650;font-size:.92rem;border:1px solid var(--line);cursor:pointer;transition:transform .12s ease,background .12s ease}` +
			`.btn:active{transform:translateY(1px)}.btn-sm{padding:.45rem .85rem;font-size:.84rem}` +
			`.btn-primary{background:var(--accent);color:#fff;border-color:var(--accent)}.btn-primary:hover{background:#ad4b10}` +
			`.btn-secondary{background:var(--card);color:var(--ink)}.btn-secondary:hover{background:#f5f1e8}` +
			`.grid-2{display:grid;grid-template-columns:repeat(auto-fit,minmax(270px,1fr));gap:1rem;margin:1.5rem 0 2.5rem}` +
			`.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:1.4rem;position:relative}` +
			`.card-pro{border:2px solid var(--accent);background:linear-gradient(180deg,#fffaf5 0%,#ffffff 45%)}` +
			`.pop-tag{position:absolute;top:-11px;right:16px;background:var(--accent);color:#fff;font-size:.72rem;font-weight:700;padding:.2rem .65rem;border-radius:999px;letter-spacing:.02em}` +
			`.price-row{display:flex;align-items:baseline;gap:.45rem;margin:.6rem 0 .25rem}.price-big{font-size:2rem;font-weight:800;letter-spacing:-.03em}` +
			`.price-sub{color:var(--muted);font-size:.86rem}.ul-clean{list-style:none;padding:0;margin:1rem 0 1.25rem;display:flex;flex-direction:column;gap:.5rem}` +
			`.ul-clean li{display:flex;align-items:flex-start;gap:.5rem;font-size:.9rem}.ck{color:var(--ok);font-weight:800;flex-shrink:0}` +
			`.table-wrap{overflow-x:auto;background:var(--card);border:1px solid var(--line);border-radius:16px;margin-bottom:2rem}` +
			`table{width:100%;border-collapse:collapse;font-size:.9rem}th,td{padding:.75rem 1rem;border-bottom:1px solid var(--line);text-align:left}` +
			`tr:last-child td{border-bottom:none}th{background:#faf7f2;font-weight:700}` +
			`.grp-row td{background:#f4efe6;font-weight:700;font-size:.78rem;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);padding:.5rem 1rem}` +
			`.pro-col{background:rgba(200,90,23,.04)}.muted{color:var(--muted);font-size:.88rem}` +
			`.trust-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:.9rem;margin:2rem 0}` +
			`.trust-item{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:1rem 1.1rem}` +
			`details{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:.85rem 1rem;margin-bottom:.6rem}` +
			`summary{font-weight:650;cursor:pointer}details p{margin:.5rem 0 0;color:var(--muted);font-size:.9rem}` +
			`code,.code-box{background:#f2ece1;padding:.55rem .8rem;border-radius:10px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.85rem;word-break:break-all;display:block}` +
			`.copy-row{display:flex;gap:.5rem;align-items:center;margin:.5rem 0}.copy-row code{flex:1;margin:0}` +
			`input{width:100%;padding:.65rem .85rem;border:1px solid var(--line);border-radius:10px;font-size:.95rem;background:#fcfbf9;margin:.45rem 0 .85rem}` +
			`.pill{display:inline-flex;align-items:center;padding:.2rem .65rem;border-radius:999px;font-size:.78rem;font-weight:700}` +
			`.pill-ok{background:var(--ok-bg);color:var(--ok)}.pill-warn{background:var(--warn-bg);color:var(--warn)}` +
			`.portal-head{display:flex;justify-content:space-between;align-items:flex-start;gap:1rem;flex-wrap:wrap;margin-bottom:1rem}` +
			`.portal-meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:.75rem;margin:1rem 0}` +
			`.meta-box{background:#faf7f2;border:1px solid var(--line);border-radius:10px;padding:.75rem .9rem}.meta-lbl{font-size:.74rem;color:var(--muted);text-transform:uppercase;letter-spacing:.04em}` +
			`.meta-val{font-weight:700;font-size:.95rem;margin-top:.15rem}` +
			`.bill-toggle{display:inline-flex;gap:.25rem;padding:.25rem;background:#efeae0;border-radius:12px;border:1px solid var(--line);margin-bottom:1.25rem}` +
			`.bill-btn{border:none;background:transparent;padding:.45rem .9rem;border-radius:9px;font-weight:650;font-size:.86rem;color:var(--muted);cursor:pointer}` +
			`.bill-btn.is-active{background:var(--card);color:var(--ink);box-shadow:0 1px 2px rgba(0,0,0,.06)}` +
			`.save-pill{background:var(--ok-bg);color:var(--ok);font-size:.72rem;font-weight:700;padding:.12rem .45rem;border-radius:999px;margin-left:.3rem}` +
			`.strike{text-decoration:line-through;color:var(--muted);font-size:1.15rem;font-weight:600}` +
			`</style></head><body>` +
			`<nav class="nav"><div class="nav-in">` +
			`<a class="brand" href="/">Sopwith Camel <span class="brand-badge">v0.1.0</span></a>` +
			`<div class="nav-links">` +
			`<a class="nav-link ${activeNav === 'home' ? 'is-active' : ''}" href="/">Plans</a>` +
			`<a class="nav-link ${activeNav === 'portal' ? 'is-active' : ''}" href="/portal">Customer Portal</a>` +
			`<a class="nav-link" href="https://github.com/chunnylab/sopwith-camel" target="_blank" rel="noopener">GitHub</a>` +
			`<a class="btn btn-primary btn-sm" href="/checkout">Try free 1 week</a>` +
			`</div></div></nav>` +
			`<main class="wrap">${bodyHtml}</main>` +
			`<script>document.querySelectorAll('[data-copy]').forEach(b=>b.addEventListener('click',()=>{navigator.clipboard?.writeText(b.dataset.copy);const t=b.textContent;b.textContent='Copied';setTimeout(()=>b.textContent=t,1500)}));</script>` +
			`</body></html>`,
		{ headers: { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' } },
	);

function handleLanding(req: Request): Response {
	if ((req.headers.get('accept') ?? '').includes('application/json')) {
		return json({ service: 'sopwith-camel-sync', ok: true });
	}
	return page(
		'Sopwith Camel Plus — AI Coding Agent Hub & Setup Sync',
		`<h1>One home for your AI coding agents.</h1>` +
			`<p class="lead">Install, update, and configure Claude Code, Codex, OpenCode, Cursor, Antigravity, and Copilot in Autopilot mode. Core CLI &amp; Web Hub are free forever.</p>` +
			`<div class="hero-actions">` +
			`<a class="btn btn-primary" href="/checkout?plan=yearly">Try Plus free for 7 days</a>` +
			`<a class="btn btn-secondary" href="/portal">Customer Portal</a>` +
			`<a class="btn btn-secondary" href="https://github.com/chunnylab/sopwith-camel" target="_blank" rel="noopener">View on GitHub</a>` +
			`</div>` +
			`<div class="bill-toggle" role="group" aria-label="Billing cycle">` +
			`<button type="button" class="bill-btn" id="bill-q" data-plan="quarterly">Quarterly</button>` +
			`<button type="button" class="bill-btn is-active" id="bill-y" data-plan="yearly">Yearly <span class="save-pill">Save 58%</span></button>` +
			`</div>` +
			`<div class="grid-2">` +
			`<div class="card"><h2>Free</h2><div class="price-row"><span class="price-big">$0</span><span class="price-sub">forever · open source</span></div>` +
			`<p class="muted">Everything you need to set up and manage AI agents on one machine.</p>` +
			`<ul class="ul-clean">` +
			`<li><span class="ck">✓</span>Install, update &amp; uninstall Tier 1 CLIs</li>` +
			`<li><span class="ck">✓</span>Autopilot (yolo) &amp; Safe config + PATH shims</li>` +
			`<li><span class="ck">✓</span>Automatic config backups &amp; diagnostic logs</li>` +
			`<li><span class="ck">✓</span>MCP add-ons &amp; workflow skills sync</li>` +
			`<li><span class="ck">✓</span>Customer Portal access</li>` +
			`</ul><a class="btn btn-secondary" href="https://github.com/chunnylab/sopwith-camel#installation" target="_blank" rel="noopener">Install Free</a></div>` +
			`<div class="card card-pro"><span class="pop-tag">MOST POPULAR</span><h2>Plus</h2>` +
			`<div class="price-row"><span class="strike" id="pro-strike">$1.00</span><span class="price-big" id="pro-price">$0.42</span><span class="price-sub">/ mo</span></div>` +
			`<p class="muted" id="pro-bill-note">Billed <strong>$5/year</strong> (regularly $10) · Try free for 7 days · <strong>Cancel anytime</strong></p>` +
			`<ul class="ul-clean">` +
			`<li><span class="ck">✓</span>Everything in Free</li>` +
			`<li><span class="ck">✓</span>Scheduled background Auto-Update</li>` +
			`<li><span class="ck">✓</span>Encrypted Setup Sync across unlimited machines</li>` +
			`<li><span class="ck">✓</span>Priority registry updates &amp; key rotation</li>` +
			`</ul><a class="btn btn-primary" id="pro-cta" href="/checkout?plan=yearly">Start 7-day free trial · Cancel anytime</a></div>` +
			`</div>` +
			`<h2>Compare plans</h2>` +
			`<div class="table-wrap"><table><thead><tr><th>Feature</th><th>Free ($0)</th><th class="pro-col">Plus (from $0.42/mo · billed yearly)</th></tr></thead><tbody>` +
			`<tr class="grp-row"><td colspan="3">Core CLI &amp; Account</td></tr>` +
			`<tr><td>Install, update &amp; uninstall Tier 1 agents</td><td><span class="ck">✓</span></td><td class="pro-col"><span class="ck">✓</span></td></tr>` +
			`<tr><td>Autopilot (<code>yolo</code>) &amp; Safe permission modes</td><td><span class="ck">✓</span></td><td class="pro-col"><span class="ck">✓</span></td></tr>` +
			`<tr><td>Automatic config backups &amp; rollback</td><td><span class="ck">✓</span></td><td class="pro-col"><span class="ck">✓</span></td></tr>` +
			`<tr><td>Web GUI Hub, Headless CLI &amp; Customer Portal</td><td><span class="ck">✓</span></td><td class="pro-col"><span class="ck">✓</span></td></tr>` +
			`<tr class="grp-row"><td colspan="3">Automation &amp; Multi-Machine Sync</td></tr>` +
			`<tr><td>Scheduled background Auto-Update (cron / Task Scheduler)</td><td class="muted">Manual CLI only</td><td class="pro-col"><span class="ck">✓</span> Included</td></tr>` +
			`<tr><td>Encrypted Setup Sync across PC, WSL2, macOS &amp; Linux</td><td class="muted">—</td><td class="pro-col"><span class="ck">✓</span> Included</td></tr>` +
			`<tr><td>Zero-knowledge AES-256-GCM client encryption</td><td class="muted">—</td><td class="pro-col"><span class="ck">✓</span> Included</td></tr>` +
			`</tbody></table></div>` +
			`<div class="trust-grid">` +
			`<div class="trust-item"><h3>Zero-Knowledge Sync</h3><p class="muted">Snapshots are encrypted on your machine with PBKDF2-SHA256 + AES-256-GCM before upload. We never see your keys or configs.</p></div>` +
			`<div class="trust-item"><h3>No Project Git Needed</h3><p class="muted">Setup Sync only carries your agent list, MCP plugins, skills, and permission modes. Your project code stays untouched.</p></div>` +
			`<div class="trust-item"><h3>Cancel Anytime</h3><p class="muted">Try free for 7 days. Cancel during the trial and pay $0, while keeping full Plus access until day 7.</p></div>` +
			`</div>` +
			`<h2>FAQ</h2>` +
			`<details><summary>How does the 7-day free trial and cancellation work?</summary><p>Start checkout with Stripe and pay $0 today. If you cancel anytime during the 7-day trial, you are never charged and your license remains valid until the end of your 7-day trial period.</p></details>` +
			`<details><summary>How much is Plus after the trial?</summary><p>Choose Yearly at $5/year ($0.42/mo) or Quarterly at $3 every 3 months ($1.00/mo). Cancel anytime from the Stripe Billing link in Customer Portal.</p></details>` +
			`<details><summary>Does Setup Sync upload my project files or chat history?</summary><p>No. It only snapshots installed agent IDs, Autopilot/Safe mode, MCP add-ons, and skill IDs.</p></details>` +
			`<script>` +
			`(function(){var q=document.getElementById('bill-q'),y=document.getElementById('bill-y'),s=document.getElementById('pro-strike'),p=document.getElementById('pro-price'),n=document.getElementById('pro-bill-note'),c=document.getElementById('pro-cta');` +
			`function set(plan){var isY=plan==='yearly';q.classList.toggle('is-active',!isY);y.classList.toggle('is-active',isY);` +
			`s.textContent=isY?'$1.00':'$1.50';p.textContent=isY?'$0.42':'$1.00';` +
			`n.innerHTML=isY?'Billed <strong>$5/year</strong> (regularly $10) · Try free for 7 days · <strong>Cancel anytime</strong>':'Billed <strong>$3 every 3 months</strong> · Try free for 7 days · <strong>Cancel anytime</strong>';` +
			`c.href='/checkout?plan='+plan;}` +
			`q.addEventListener('click',function(){set('quarterly')});y.addEventListener('click',function(){set('yearly')});})();` +
			`</script>`,
		'home',
	);
}

async function handleCheckout(req: Request, env: Env): Promise<Response> {
	const plan = new URL(req.url).searchParams.get('plan') === 'quarterly' ? 'quarterly' : 'yearly';
	const priceId = plan === 'quarterly' ? env.STRIPE_PRICE_QUARTERLY : env.STRIPE_PRICE_YEARLY || env.STRIPE_PRICE_ID;
	if (!env.STRIPE_SECRET_KEY || !priceId) {
		return err(503, 'checkout not configured');
	}
	const form = new URLSearchParams({
		mode: 'subscription',
		'line_items[0][price]': priceId,
		'line_items[0][quantity]': '1',
		'subscription_data[trial_period_days]': '7',
		success_url: 'https://sopwith.chunnylab.com/welcome?session_id={CHECKOUT_SESSION_ID}',
		cancel_url: 'https://sopwith.chunnylab.com/',
	});
	const res = await fetch('https://api.stripe.com/v1/checkout/sessions', {
		method: 'POST',
		headers: {
			authorization: `Bearer ${env.STRIPE_SECRET_KEY}`,
			'content-type': 'application/x-www-form-urlencoded',
		},
		body: form.toString(),
	});
	const data = (await res.json()) as { url?: string; error?: { message?: string } };
	if (!res.ok || !data.url) {
		return err(502, data.error?.message ?? 'failed to create checkout session');
	}
	return Response.redirect(data.url, 303);
}

async function handlePortal(req: Request, env: Env): Promise<Response> {
	if (req.method === 'GET') {
		return page(
			'Sopwith Camel — Customer Portal',
			`<h1>Customer Portal</h1>` +
				`<p class="lead">Manage your Sopwith Camel Plus license, check Setup Sync status, rotate keys, or manage Stripe billing.</p>` +
				`<form class="card" method="POST" action="/portal" style="max-width:32rem">` +
				`<label for="portal-key"><strong>License Key</strong></label>` +
				`<input id="portal-key" type="password" name="key" placeholder="sc_..." required />` +
				`<input type="hidden" name="action" value="view" />` +
				`<div class="hero-actions" style="margin:0">` +
				`<button class="btn btn-primary" type="submit">Open My Products</button>` +
				`<a class="btn btn-secondary" href="/checkout">Need a license? Try free 1 week</a>` +
				`</div></form>`,
			'portal',
		);
	}
	if (req.method !== 'POST') return err(405, 'method not allowed');
	const form = await req.formData();
	const key = String(form.get('key') ?? '').trim();
	const action = String(form.get('action') ?? 'view');
	if (!key.startsWith('sc_')) {
		return page('Customer Portal', `<div class="card"><h2>Invalid license key</h2><p class="muted">License keys start with <code>sc_</code>.</p><a class="btn btn-secondary" href="/portal">Try again</a></div>`, 'portal');
	}
	const hash = await sha256Hex(key);
	const lic = await env.DB.prepare('SELECT hash, expires_at, note, stripe_subscription FROM licenses WHERE hash = ?')
		.bind(hash)
		.first<{ hash: string; expires_at: number; note: string | null; stripe_subscription: string | null }>();
	if (!lic) {
		return page('Customer Portal', `<div class="card"><h2>License not found</h2><p class="muted">Check your key or start a 7-day free trial.</p><a class="btn btn-secondary" href="/portal">Try again</a></div>`, 'portal');
	}
	if (action === 'billing' && lic.stripe_subscription && env.STRIPE_SECRET_KEY) {
		const subRes = await fetch(`https://api.stripe.com/v1/subscriptions/${encodeURIComponent(lic.stripe_subscription)}`, {
			headers: { authorization: `Bearer ${env.STRIPE_SECRET_KEY}` },
		});
		const sub = (await subRes.json()) as { customer?: string };
		if (subRes.ok && sub.customer) {
			const bpRes = await fetch('https://api.stripe.com/v1/billing_portal/sessions', {
				method: 'POST',
				headers: {
					authorization: `Bearer ${env.STRIPE_SECRET_KEY}`,
					'content-type': 'application/x-www-form-urlencoded',
				},
				body: new URLSearchParams({
					customer: sub.customer,
					return_url: 'https://sopwith.chunnylab.com/portal',
				}).toString(),
			});
			const bp = (await bpRes.json()) as { url?: string };
			if (bpRes.ok && bp.url) {
				return Response.redirect(bp.url, 303);
			}
		}
		return page('Customer Portal', `<div class="card"><h2>Billing portal unavailable</h2><p class="muted">Could not open Stripe Billing Portal for this license.</p><a class="btn btn-secondary" href="/portal">Back</a></div>`, 'portal');
	}
	if (action === 'rotate') {
		const nextKey = newLicenseKey();
		const nextHash = await sha256Hex(nextKey);
		await env.DB.batch([
			env.DB.prepare('UPDATE licenses SET hash = ? WHERE hash = ?').bind(nextHash, hash),
			env.DB.prepare('UPDATE snapshots SET hash = ? WHERE hash = ?').bind(nextHash, hash),
		]);
		const loginCmd = `sopwith-camel setup login ${nextKey}`;
		return page(
			'Customer Portal — New License Key',
			`<div class="card"><h1>New license key issued</h1>` +
				`<p class="muted">Your previous key is now inactive. All encrypted Setup Sync snapshots were preserved.</p>` +
				`<div class="copy-row"><code>${nextKey}</code><button type="button" class="btn btn-secondary btn-sm" data-copy="${nextKey}">Copy key</button></div>` +
				`<p class="muted" style="margin-top:1rem">Sign in on your machines:</p>` +
				`<div class="copy-row"><code>${loginCmd}</code><button type="button" class="btn btn-secondary btn-sm" data-copy="${loginCmd}">Copy command</button></div>` +
				`<p style="margin-top:1.25rem"><a class="btn btn-primary" href="/portal">Sign in with new key</a></p></div>`,
			'portal',
		);
	}
	const snap = await env.DB.prepare('SELECT revision, updated_at FROM snapshots WHERE hash = ?')
		.bind(hash)
		.first<{ revision: number; updated_at: number }>();
	const active = lic.expires_at > Date.now();
	const exp = new Date(lic.expires_at).toISOString().slice(0, 10);
	const snapInfo = snap ? `Revision ${snap.revision} (${new Date(snap.updated_at).toISOString().slice(0, 16)}Z)` : 'No snapshot yet';
	const loginCmd = `sopwith-camel setup login ${key}`;
	return page(
		'My Products — Sopwith Camel',
		`<h1>My Products</h1>` +
			`<div class="card">` +
			`<div class="portal-head"><div><h2>Sopwith Camel Plus</h2><p class="muted" style="margin:0">Try free 7 days · $0.42/mo (billed $5/yr) · Cancel anytime</p></div>` +
			`<span class="pill ${active ? 'pill-ok' : 'pill-warn'}">${active ? 'Active' : 'Expired'}</span></div>` +
			`<div class="portal-meta">` +
			`<div class="meta-box"><div class="meta-lbl">Valid Until</div><div class="meta-val">${exp}</div></div>` +
			`<div class="meta-box"><div class="meta-lbl">Account</div><div class="meta-val">${esc(lic.note ?? 'Direct license')}</div></div>` +
			`<div class="meta-box"><div class="meta-lbl">Setup Sync</div><div class="meta-val">${snapInfo}</div></div>` +
			`</div>` +
			`<p class="muted" style="margin:1rem 0 .25rem">Quick connect on any machine:</p>` +
			`<div class="copy-row"><code>${esc(loginCmd)}</code><button type="button" class="btn btn-secondary btn-sm" data-copy="${esc(loginCmd)}">Copy</button></div>` +
			`<div class="hero-actions" style="margin:1.25rem 0 0">` +
			(lic.stripe_subscription
				? `<form method="POST" action="/portal" style="margin:0"><input type="hidden" name="key" value="${esc(key)}" /><input type="hidden" name="action" value="billing" /><button class="btn btn-primary btn-sm" type="submit">Manage Stripe Billing</button></form>`
				: '') +
			`<form method="POST" action="/portal" style="margin:0"><input type="hidden" name="key" value="${esc(key)}" /><input type="hidden" name="action" value="rotate" /><button class="btn btn-secondary btn-sm" type="submit">Rotate License Key</button></form>` +
			`</div></div>` +
			`<div class="card"><h3>3-step Setup Sync guide</h3><p class="muted">1. Run <code>sopwith-camel setup login &lt;key&gt;</code> · 2. Run <code>sopwith-camel setup push</code> on your main machine · 3. Run <code>sopwith-camel setup pull</code> on any new machine.</p></div>`,
		'portal',
	);
}

// Shown once after checkout; the key is deleted from the server as soon as it is displayed.
async function handleWelcome(url: URL, env: Env): Promise<Response> {
	const sid = url.searchParams.get('session_id') ?? '';
	if (!/^cs_[A-Za-z0-9_]+$/.test(sid)) {
		const bad = page('Sopwith Camel', '<div class="card"><h1>Invalid link</h1><p class="muted">Missing or invalid checkout session ID.</p></div>', 'welcome');
		return new Response(bad.body, { status: 400, headers: bad.headers });
	}
	const row = await env.DB.prepare('SELECT license_key FROM pending_keys WHERE session_id = ?')
		.bind(sid)
		.first<{ license_key: string }>();
	if (!row) {
		return page(
			'Sopwith Camel',
			'<div class="card"><meta http-equiv="refresh" content="3"><h1>Preparing your license...</h1>' +
				'<p class="muted">This page refreshes automatically. If the key was already shown, check your email or contact support to reissue it.</p></div>',
			'welcome',
		);
	}
	await env.DB.prepare('DELETE FROM pending_keys WHERE session_id = ?').bind(sid).run();
	const loginCmd = `sopwith-camel setup login ${row.license_key}`;
	return page(
		'Your Sopwith Camel Plus License',
		`<div class="card"><span class="pill pill-ok">Ready</span><h1 style="margin-top:.5rem">Your license key</h1>` +
			`<p class="muted">Copy and save it now. For your security, it is shown only once.</p>` +
			`<div class="copy-row"><code>${row.license_key}</code><button type="button" class="btn btn-secondary btn-sm" data-copy="${row.license_key}">Copy key</button></div>` +
			`<p class="muted" style="margin-top:1rem">Connect your machine:</p>` +
			`<div class="copy-row"><code>${loginCmd}</code><button type="button" class="btn btn-secondary btn-sm" data-copy="${loginCmd}">Copy command</button></div>` +
			`<p style="margin-top:1.25rem"><a class="btn btn-primary" href="/portal">Open Customer Portal</a></p></div>`,
		'welcome',
	);
}

async function handleAdminLicense(req: Request, env: Env): Promise<Response> {
	if (req.method !== 'POST') return err(405, 'method not allowed');
	const token = (req.headers.get('authorization') ?? '').replace(/^Bearer /, '');
	if (!env.ADMIN_TOKEN || !timingSafeEqual(token, env.ADMIN_TOKEN)) return err(401, 'unauthorized');
	const { days = 365, note = null } = (await req.json().catch(() => ({}))) as { days?: number; note?: string | null };
	const key = newLicenseKey();
	const expires = Date.now() + Number(days) * DAY_MS;
	await insertLicense(env, key, expires, note, null);
	return json({ licenseKey: key, expiresAt: new Date(expires).toISOString() });
}

export default {
	async fetch(req: Request, env: Env): Promise<Response> {
		const url = new URL(req.url);
		try {
			switch (url.pathname) {
				case '/':
					return handleLanding(req);
				case '/checkout':
					return await handleCheckout(req, env);
				case '/portal':
					return await handlePortal(req, env);
				case '/welcome':
					return await handleWelcome(url, env);
				case '/sync/v1/stripe/webhook':
					return await handleStripe(req, env);
				case '/sync/v1/admin/license':
					return await handleAdminLicense(req, env);
				case '/sync/v1/license': {
					const lic = await authenticate(req, env);
					if (lic instanceof Response) return lic;
					return json({ active: true, expiresAt: new Date(lic.expires_at).toISOString() });
				}
				case '/sync/v1/snapshot': {
					const lic = await authenticate(req, env);
					if (lic instanceof Response) return lic;
					return await handleSnapshot(req, env, lic);
				}
			}
			return err(404, 'not found');
		} catch (e) {
			console.error('unhandled', e);
			return err(500, 'internal error');
		}
	},
};
