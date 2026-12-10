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
	STRIPE_PRICE_ID?: string;
	STRIPE_COUPON_ID?: string;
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
		const expires = Date.now() + (365 + GRACE_DAYS) * DAY_MS;
		await insertLicense(env, key, expires, email, subscription);
		await env.DB.prepare('INSERT INTO pending_keys (session_id, license_key, created_at) VALUES (?, ?, ?)')
			.bind(obj.id, key, Date.now())
			.run();
		if (email && env.RESEND_API_KEY) {
			await sendLicenseEmail(env, email, key, expires);
		}
	} else if (event.type === 'invoice.paid' && obj.subscription && obj.billing_reason !== 'subscription_create') {
		const periodEnd: number | undefined = obj.lines?.data?.[0]?.period?.end;
		if (periodEnd) {
			await env.DB.prepare('UPDATE licenses SET expires_at = ? WHERE stripe_subscription = ?')
				.bind(periodEnd * 1000 + GRACE_DAYS * DAY_MS, obj.subscription)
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
			subject: 'Your Sopwith Camel Pro License Key',
			text:
				`Thank you for supporting Sopwith Camel!\n\n` +
				`License key: ${key}\nValid until: ${exp}\n\n` +
				`Sign in on your machine:\n  sopwith-camel setup login ${key}\n\n` +
				`Manage your license anytime at:\n  https://sopwith.chunnylab.com/portal\n`,
		}),
	}).catch((e) => console.error('email send failed', e));
}

const page = (title: string, bodyHtml: string): Response =>
	new Response(
		`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${title}</title>` +
			`<style>` +
			`body{font:16px/1.55 system-ui,-apple-system,sans-serif;max-width:44rem;margin:3rem auto;padding:0 1.25rem;color:#1f1d1a;background:#fcfbf9}` +
			`h1,h2{letter-spacing:-.02em}code{background:#f2efe9;padding:.45rem .7rem;border-radius:8px;display:block;word-break:break-all;font-size:.9rem}` +
			`.card{background:#fff;border:1px solid #e5e0d8;border-radius:14px;padding:1.25rem;margin:1rem 0}` +
			`.btn{display:inline-block;padding:.6rem 1rem;border-radius:10px;text-decoration:none;font-weight:600;border:1px solid #e5e0d8;cursor:pointer;font-size:.92rem}` +
			`.btn-primary{background:#d97706;color:#fff;border-color:#d97706}.btn-secondary{background:#fff;color:#1f1d1a}` +
			`input{width:100%;box-sizing:border-box;padding:.6rem .75rem;border:1px solid #e5e0d8;border-radius:10px;font-size:.95rem;margin:.5rem 0}` +
			`table{width:100%;border-collapse:collapse;background:#fff;border:1px solid #e5e0d8;border-radius:12px;overflow:hidden;font-size:.92rem}` +
			`th,td{padding:.65rem .85rem;border-bottom:1px solid #e5e0d8;text-align:left}th{background:#f7f4ee}` +
			`.muted{color:#6b655d;font-size:.9rem}` +
			`</style>${bodyHtml}`,
		{ headers: { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' } },
	);

function handleLanding(req: Request): Response {
	if ((req.headers.get('accept') ?? '').includes('application/json')) {
		return json({ service: 'sopwith-camel-sync', ok: true });
	}
	return page(
		'Sopwith Camel Pro',
		`<h1>Sopwith Camel</h1>` +
			`<p class="muted">Autopilot-first hub for AI coding agent CLIs. Core installer is free forever.</p>` +
			`<div class="card"><h2>Sopwith Camel Pro</h2>` +
			`<p><strong>Try free for 1 week</strong>, then <strong>$3 first year</strong> and <strong>$10/year</strong> after.</p>` +
			`<p><a class="btn btn-primary" href="/checkout">Start 7-day free trial</a> ` +
			`<a class="btn btn-secondary" href="/portal">Customer Portal</a></p></div>` +
			`<table><thead><tr><th>Feature</th><th>Free ($0)</th><th>Pro (Try free 1 week · $3 first yr, then $10/yr)</th></tr></thead><tbody>` +
			`<tr><td>Install, update &amp; uninstall Tier 1 CLIs</td><td>Included</td><td>Included</td></tr>` +
			`<tr><td>Autopilot &amp; Safe config + PATH shims</td><td>Included</td><td>Included</td></tr>` +
			`<tr><td>Local config backups &amp; diagnostic logs</td><td>Included</td><td>Included</td></tr>` +
			`<tr><td>Scheduled background Auto-Update</td><td class="muted">Manual only</td><td><strong>Included</strong></td></tr>` +
			`<tr><td>Encrypted Setup Sync across machines</td><td class="muted">Not included</td><td><strong>Included</strong></td></tr>` +
			`<tr><td>Customer Portal &amp; key recovery</td><td class="muted">Not included</td><td><strong>Included</strong></td></tr>` +
			`</tbody></table>`,
	);
}

async function handleCheckout(env: Env): Promise<Response> {
	if (!env.STRIPE_SECRET_KEY || !env.STRIPE_PRICE_ID) {
		return err(503, 'checkout not configured');
	}
	const form = new URLSearchParams({
		mode: 'subscription',
		'line_items[0][price]': env.STRIPE_PRICE_ID,
		'line_items[0][quantity]': '1',
		'subscription_data[trial_period_days]': '7',
		success_url: 'https://sopwith.chunnylab.com/welcome?session_id={CHECKOUT_SESSION_ID}',
		cancel_url: 'https://sopwith.chunnylab.com/',
	});
	if (env.STRIPE_COUPON_ID) {
		form.set('discounts[0][coupon]', env.STRIPE_COUPON_ID);
	}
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
			`<h1>Customer Portal</h1><p class="muted">Enter your license key to view your Sopwith Camel Pro product, sync revision, or rotate your key.</p>` +
				`<form class="card" method="POST" action="/portal">` +
				`<input type="password" name="key" placeholder="sc_..." required />` +
				`<input type="hidden" name="action" value="view" />` +
				`<button class="btn btn-primary" type="submit">Open My Products</button></form>` +
				`<p class="muted"><a href="/">Back to plans</a></p>`,
		);
	}
	if (req.method !== 'POST') return err(405, 'method not allowed');
	const form = await req.formData();
	const key = String(form.get('key') ?? '').trim();
	const action = String(form.get('action') ?? 'view');
	if (!key.startsWith('sc_')) {
		return page('Customer Portal', `<h1>Invalid key</h1><p>License keys start with <code>sc_</code>.</p><p><a href="/portal">Try again</a></p>`);
	}
	const hash = await sha256Hex(key);
	const lic = await env.DB.prepare('SELECT hash, expires_at, note, stripe_subscription FROM licenses WHERE hash = ?')
		.bind(hash)
		.first<{ hash: string; expires_at: number; note: string | null; stripe_subscription: string | null }>();
	if (!lic) {
		return page('Customer Portal', `<h1>License not found</h1><p>Please check your key or contact support.</p><p><a href="/portal">Try again</a></p>`);
	}
	if (action === 'rotate') {
		const nextKey = newLicenseKey();
		const nextHash = await sha256Hex(nextKey);
		await env.DB.batch([
			env.DB.prepare('UPDATE licenses SET hash = ? WHERE hash = ?').bind(nextHash, hash),
			env.DB.prepare('UPDATE snapshots SET hash = ? WHERE hash = ?').bind(nextHash, hash),
		]);
		return page(
			'Customer Portal — New License Key',
			`<h1>New license key issued</h1><p>Your old key has been deactivated and your encrypted Setup Sync snapshots were preserved.</p>` +
				`<code>${nextKey}</code><p>Run on your machines:</p><code>sopwith-camel setup login ${nextKey}</code>` +
				`<p><a class="btn btn-secondary" href="/portal">Back to Portal</a></p>`,
		);
	}
	const snap = await env.DB.prepare('SELECT revision, updated_at FROM snapshots WHERE hash = ?')
		.bind(hash)
		.first<{ revision: number; updated_at: number }>();
	const active = lic.expires_at > Date.now();
	const exp = new Date(lic.expires_at).toISOString().slice(0, 10);
	const snapInfo = snap ? `Revision ${snap.revision} (updated ${new Date(snap.updated_at).toISOString().slice(0, 16)}Z)` : 'No snapshot uploaded yet';
	return page(
		'My Products — Sopwith Camel',
		`<h1>My Products</h1>` +
			`<div class="card"><strong>Sopwith Camel Pro</strong>` +
			`<p class="muted">Plan: Try free 1 week · $3 first year, then $10/year</p>` +
			`<p>Status: <strong>${active ? 'Active' : 'Expired'}</strong> · Valid until <strong>${exp}</strong></p>` +
			`<p>Account: ${lic.note ?? 'Direct license'}</p>` +
			`<p>Setup Sync: ${snapInfo}</p>` +
			`<form method="POST" action="/portal" style="margin-top:1rem">` +
			`<input type="hidden" name="key" value="${key}" />` +
			`<input type="hidden" name="action" value="rotate" />` +
			`<button class="btn btn-secondary" type="submit">Rotate / Reissue License Key</button></form></div>` +
			`<p><a href="/">Back to plans</a></p>`,
	);
}

// Shown once after checkout; the key is deleted from the server as soon as it is displayed.
async function handleWelcome(url: URL, env: Env): Promise<Response> {
	const sid = url.searchParams.get('session_id') ?? '';
	if (!/^cs_[A-Za-z0-9_]+$/.test(sid)) {
		const bad = page('Sopwith Camel', '<h1>Invalid link</h1>');
		return new Response(bad.body, { status: 400, headers: bad.headers });
	}
	const row = await env.DB.prepare('SELECT license_key FROM pending_keys WHERE session_id = ?')
		.bind(sid)
		.first<{ license_key: string }>();
	if (!row) {
		return page(
			'Sopwith Camel',
			'<meta http-equiv="refresh" content="3"><h1>Preparing your license...</h1>' +
				'<p>This page refreshes automatically. If the key was already shown, contact support to reissue it.</p>',
		);
	}
	await env.DB.prepare('DELETE FROM pending_keys WHERE session_id = ?').bind(sid).run();
	return page(
		'Your Sopwith Camel license',
		`<h1>Your license key</h1><p>Copy it now. It is shown only once.</p><code>${row.license_key}</code>` +
			`<p>Then run:</p><code>sopwith-camel setup login ${row.license_key}</code>`,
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
					return await handleCheckout(env);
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
