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
}

interface Env {
	DB: D1Database;
	STRIPE_WEBHOOK_SECRET?: string;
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
		const expires = Date.now() + (365 + GRACE_DAYS) * DAY_MS;
		await insertLicense(env, key, expires, obj.customer_details?.email ?? null, subscription);
		await env.DB.prepare('INSERT INTO pending_keys (session_id, license_key, created_at) VALUES (?, ?, ?)')
			.bind(obj.id, key, Date.now())
			.run();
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

const page = (title: string, bodyHtml: string): Response =>
	new Response(
		`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${title}</title>` +
			`<style>body{font:16px/1.5 system-ui;max-width:34rem;margin:4rem auto;padding:0 1rem}code{background:#f2efe9;padding:.4rem .6rem;border-radius:6px;display:block;word-break:break-all}</style>${bodyHtml}`,
		{ headers: { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' } },
	);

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
					return json({ service: 'sopwith-camel-sync', ok: true });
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
