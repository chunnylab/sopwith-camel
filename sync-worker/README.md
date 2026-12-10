# Setup Sync service

Cloudflare Worker + D1 behind `https://sopwith.chunnylab.com`. It stores license hashes and encrypted snapshots only. The API matches `internal/setupsync` in the Go client (`https://sopwith.chunnylab.com/sync`).

| Route | Purpose |
|---|---|
| `GET /sync/v1/license` | License status (Bearer license key) |
| `GET/PUT /sync/v1/snapshot` | Pull or push the encrypted snapshot (`X-Base-Revision` on PUT) |
| `POST /sync/v1/stripe/webhook` | Stripe events: issue key on checkout, extend on renewal |
| `GET /welcome?session_id=cs_...` | Shows the new license key once after checkout |
| `POST /sync/v1/admin/license` | Issue a license by hand (Bearer `ADMIN_TOKEN`) |

## Deploy

```bash
cd sync-worker
wrangler d1 migrations apply sopwith-camel-sync --remote
wrangler deploy
```

Secrets (never commit them):

```bash
wrangler secret put ADMIN_TOKEN
wrangler secret put STRIPE_WEBHOOK_SECRET
```

## Connect Stripe

1. In Stripe, create a product "Sopwith Camel Supporter" with a recurring price of $3.00 per year.
2. Create a Payment Link for that price. Set the after-payment redirect to `https://sopwith.chunnylab.com/welcome?session_id={CHECKOUT_SESSION_ID}`.
3. Add a webhook endpoint `https://sopwith.chunnylab.com/sync/v1/stripe/webhook` for `checkout.session.completed` and `invoice.paid`.
4. Copy the webhook signing secret (`whsec_...`) into `wrangler secret put STRIPE_WEBHOOK_SECRET`.

Each paid year adds a 7 day grace period. Cancelled subscriptions simply stop extending, so the license expires at the end of the paid period.

## Issue a license by hand

```bash
curl -X POST https://sopwith.chunnylab.com/sync/v1/admin/license \
  -H "authorization: Bearer $(cat ~/.config/sopwith-camel/sync-admin-token)" \
  -d '{"days":365,"note":"customer@example.com"}'
```

## Local development

Create `.dev.vars` with `ADMIN_TOKEN=...` and `STRIPE_WEBHOOK_SECRET=...`, then run `wrangler d1 migrations apply sopwith-camel-sync --local` and `wrangler dev`.
