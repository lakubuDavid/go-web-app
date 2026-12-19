---
title: Configure auth
weight: 4
---

All variables are listed with defaults in
[concepts/configuration]({{< relref "/docs/concepts/configuration.md#auth" >}}); this guide
covers the common changes.

## Secret (HS256, default)

`AUTH_SECRET` must be at least 32 bytes; the app fails at startup otherwise.

```sh
openssl rand -base64 48
```

Put it in `.env.local` locally, or a platform secret in production. Never
commit it.

## Ed25519 keys (`AUTH_JWT_ALG=eddsa`)

Use when another service must verify tokens with only the public key.

```sh
mkdir -p keys
openssl genpkey -algorithm ED25519 -out keys/jwt-ed25519.pem
```

`keys/` is gitignored. Then:

```sh
AUTH_JWT_ALG=eddsa
AUTH_JWT_KEY_FILE=./keys/jwt-ed25519.pem
```

The file must be a PKCS#8 PEM private key (`-----BEGIN PRIVATE KEY-----`);
it is read at startup, and missing/invalid keys fail startup.

## Cookie settings

| Variable | When to change |
|---|---|
| `AUTH_COOKIE_SECURE` | Set `true` in production behind HTTPS |
| `AUTH_COOKIE_SAMESITE` | `lax` default; `strict` tightens cross-site sending; `none` only with `Secure=true` and cross-site frontends. CSRF protection itself comes from `AUTH_CSRF` below |
| `AUTH_COOKIE_NAME` | Change to avoid collisions on a shared domain |
| `AUTH_CSRF` | `true` default; double-submit check on cookie-session mutations. Bearer clients are unaffected |
| `AUTH_CSRF_COOKIE_NAME` | `csrf` default (readable, not `HttpOnly`); must differ from `AUTH_COOKIE_NAME` |

Cookie transport is enabled by default (`AUTH_TRANSPORTS=cookie,bearer`).

## CSRF

Browser clients must echo the `csrf` cookie value in `X-CSRF-Token` on
unsafe cookie-session requests (`POST`/`PUT`/`PATCH`/`DELETE`); the example
SPA reads the cookie and calls `GET /auth/csrf` on startup if needed. Missing
or mismatched tokens return `403`. Bearer-token requests bypass the check
entirely, so pure API clients can ignore it. Set `AUTH_CSRF=false` only when
another CSRF mechanism covers every cookie-authenticated mutation. See
[auth model]({{< relref "/docs/concepts/auth-model.md#csrf" >}}).

## Transports

- Cookie-only: `AUTH_TRANSPORTS=cookie`
- Bearer-only API: `AUTH_TRANSPORTS=bearer` (no `Set-Cookie` on sign-up/sign-in)
- Default: `AUTH_TRANSPORTS=cookie,bearer`

`/auth/token` and `/auth/token/refresh` always return tokens. Removing a
transport stops the guards from accepting it.

## Verification, lockout, password policy

```sh
AUTH_REQUIRE_VERIFIED=true    # reject sign-in until email is verified; skips auto-login at sign-up
AUTH_AUTO_LOGIN=false         # do not open a session at the end of sign-up
AUTH_LOCK_AFTER=0             # disable account lockout (default: 5 failures / 15m)
AUTH_PASSWORD_MIN=12          # minimum is 8
AUTH_ARGON2_MEMORY=65536      # KiB
AUTH_ARGON2_TIME=3
AUTH_ARGON2_THREADS=2
```

`AUTH_BASE_URL` must point at the public web origin in production so email
links target the right host.

## Roles

New users get `AUTH_DEFAULT_ROLE` (default `user`). Guard routes in code:

```go
Middlewares: huma.Middlewares{
    auth.HumaMiddleware(api, a.Auth, log),
    auth.HumaRequireRole(api, "admin"),
}
```

No template route uses role guards; see
[concepts/auth-model]({{< relref "/docs/concepts/auth-model.md#guards" >}}).

## Email delivery

The default `LogSender` logs verification and reset links, which is enough
for local development. For real delivery see
[plug-an-email-sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}}).
