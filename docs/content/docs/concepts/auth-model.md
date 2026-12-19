---
title: Auth model
weight: 4
---

Everything is implemented in `lib/auth`. See
[components/lib/auth]({{< relref "/docs/components/lib/auth.md" >}}) for file-level details and
[concepts/configuration]({{< relref "/docs/concepts/configuration.md#auth" >}}) for every knob.

## Users

- Fields: id (UUID), email (normalized, unique), name, role, password_hash,
  email_verified_at, metadata (raw JSON text for project fields), timestamps.
- New users get `AUTH_DEFAULT_ROLE` (default `user`).
- `auth.GetUser`, `CreateUser`, `UpdateUser`, `DeleteUser`, `ListUsers`,
  `SetPasswordHash`, `MarkEmailVerified` are available for project code.
- Password hashes, failed login counters and lock expiry are never serialized
  to JSON.

## Passwords

- Argon2id in PHC string format (`$argon2id$v=19$m=...,t=...,p=...$salt$key`),
  random 16-byte salt per hash.
- Verification reads cost parameters from the stored hash, so raising defaults
  does not invalidate existing passwords.
- Policy: length only — minimum 12, maximum 128 bytes, no composition rules.
  Inputs longer than the maximum are SHA-256 normalized before hashing to
  avoid CPU exhaustion. Minimum of 8 is enforced by config validation.
- Unknown-email sign-in still runs a dummy argon2 verification so timing does
  not reveal registered accounts.

## Sessions and tokens

Two credentials are issued together when a session starts:

| Credential | Form | Storage | Use |
|---|---|---|---|
| Session token (cookie / `refreshToken`) | 32 random bytes, base64url | SHA-256 hash in `sessions.token_hash` | `session` cookie or `POST /auth/token/refresh` |
| Access token | JWT HS256 or EdDSA | stateless | `Authorization: Bearer` |

- Session row fields: user, token hash, audience, user agent, IP, expiry,
  last used, revoked timestamp. `AuthenticateSession` checks revocation and
  expiry and touches `last_used_at`.
- Access JWT claims: `sub` (user id), `role`, `sid` (session id), `aud`
  (when set), `iat`, `nbf`, `exp`. Verified without touching the database.
- Refresh (`POST /auth/token/refresh`) rotates the session token hash and
  issues a fresh access token.
- Sign-out revokes one session; password reset revokes all sessions of the
  user.
- Transport gating: `AUTH_TRANSPORTS` (default `cookie,bearer`) controls which
  credentials are accepted and whether `Set-Cookie` is emitted. If `bearer` is
  removed, bearer authentication is refused; if `cookie` is removed, no
  session cookie is set and cookie credentials are ignored.

## CSRF

Cookie-session mutations are protected by double-submit CSRF
(`auth.CSRF`, on by default via `AUTH_CSRF=true`):

- The middleware ensures a readable `csrf` cookie (`AUTH_CSRF_COOKIE_NAME`,
  not `HttpOnly`) on safe requests (`GET`/`HEAD`/`OPTIONS`) and stores the
  token on the request context (`auth.CSRFTokenFromContext`).
- Unsafe methods (`POST`/`PUT`/`PATCH`/`DELETE`) with a session cookie must
  echo the token in the `X-CSRF-Token` header; comparison is constant-time
  and failure returns `403` problem+json (`invalid csrf token`).
- Bearer requests (`Authorization: Bearer …` with the bearer transport
  enabled), anonymous requests (auth guards still return `401`), and
  cookie-transport-disabled setups bypass the check. `AUTH_CSRF=false`
  installs a no-op middleware.
- `GET /auth/csrf` returns `{csrfToken}` (and sets the cookie when the
  middleware is absent) for clients that need a token before their first
  safe request.
- Validation: when enabled, the CSRF cookie name must be non-empty and
  differ from the session cookie name.

Browser clients read the `csrf` cookie (or call `GET /auth/csrf`) and send
`X-CSRF-Token` on mutations; the example SPA does this in its `api()` helper.

## Account lockout

- `AUTH_LOCK_AFTER` consecutive failed sign-ins (default 5) lock the account
  for `AUTH_LOCK_FOR` (default 15m).
- `AUTH_LOCK_AFTER=0` disables lockout.
- Locked accounts get `ErrAccountLocked` → `429` on sign-in/ token routes.

## Email verification

- Sign-up sends a verification email with a token stored hashed in
  `verifications` (`purpose=email_verify`, TTL `AUTH_VERIFY_TTL`). Sending
  happens after user creation; a mail failure is logged and does not fail
  sign-up.
- `POST /auth/verify-email` consumes the token (single use, expiry checked)
  and sets `email_verified_at`.
- `POST /auth/resend-verification` issues a new token (invalidates previous
  ones); no-op when already verified.
- `AUTH_REQUIRE_VERIFIED=true` rejects sign-in with `403` until verified and
  skips auto-login after sign-up.
- Links are built from `AUTH_BASE_URL` as
  `<base>/verify-email?token=...`; the SPA calls the POST endpoint.

## Password reset

- `POST /auth/forgot-password` invalidates prior reset tokens, stores a new
  hashed token (`purpose=password_reset`, TTL `AUTH_RESET_TTL`), and emails
  `<base>/reset-password?token=...`. Unknown emails and send failures still
  return `204` and are never revealed to the caller.
- `POST /auth/reset-password` validates the token, updates the password hash,
  marks the token used and revokes all sessions for the user.

## Email delivery

`auth.Sender { Send(ctx, Message) error }` is the delivery contract.
`LogSender` (default) logs to, subject and body, which makes verification and
reset links visible in development logs. Plug SMTP/Resend with
`auth.WithSender`; see
[how-to/plug-an-email-sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}}).

## Guards

| Chi | Huma | Effect |
|---|---|---|
| `RequireAuth(auth, log)` | `HumaMiddleware(api, auth, log)` | `401` when unauthenticated; stores `Principal` |
| `Optional(auth, log)` | `HumaOptional(api, auth, log)` | Attaches principal if present, otherwise continues |
| `RequireRole(roles...)` | `HumaRequireRole(api, roles...)` | `403` unless principal has one of the roles; assumes auth ran first |

`Authenticator` is the interface the guards need (`AuthenticateAccessToken`,
`AuthenticateSession`, `Config`); `*auth.Service` satisfies it, which keeps
guard tests free of a database.

## Cleanup

`Service.PurgeExpiredSessions(ctx)` deletes revoked and expired session rows.
It exists but is not scheduled by the boilerplate; with jobs enabled, register
a handler that calls it (for example via a delayed-workflow step pattern), or
wire your own periodic job. Status classification: not included as a running
job.
