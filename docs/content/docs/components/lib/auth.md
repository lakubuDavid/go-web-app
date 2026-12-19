---
title: Auth
weight: 1
---

Everything auth-related lives in `lib/auth`: models, service, token signing,
password hashing, guards, Huma routes and embedded migrations.

## Pieces

| File(s) | Responsibility |
|---|---|
| `config.go` | `Config`, `DefaultConfig`, `OverlayEnv`, `ConfigFromEnv`, `Validate` |
| `service.go` | `Service`: `SignUp`, `SignIn`, `Refresh`, `SignOut`, `User`, token/session authentication, `VerifyEmail`, `ResendVerification`, `ForgotPassword`, `ResetPassword`, `PurgeExpiredSessions` |
| `models.go` | `User`, `Session`, `Verification` types and SQL helpers |
| `password.go` | `Hasher` — argon2id PHC hashing and verification, length policy |
| `signer.go`, `jwt.go` | `Signer` interface, HS256 and EdDSA implementations, `Claims`, `Principal` |
| `token.go` | `NewOpaqueToken` (32 random bytes, base64url) and `HashToken` (SHA-256 hex) |
| `cookie.go` | Session cookie header builders and extractors; `BearerToken` |
| `csrf.go` | Double-submit CSRF middleware (`CSRF`), readable CSRF cookie, `CSRFTokenFromContext` |
| `mail.go` | `Sender` interface, `Message`, default `LogSender` |
| `middleware.go` | `RequireAuth`, `Optional`, `RequireRole` (chi) and `HumaMiddleware`, `HumaOptional`, `HumaRequireRole` (huma) |
| `routes.go` | `RegisterRoutes(api, Deps{Service, Log})` mounting `/auth/*` |
| `migrations.go`, `migrations/00001_auth.sql` | Embedded goose migrations (`users`, `sessions`, `verifications`) |

## Configuration

See [concepts/configuration]({{< relref "/docs/concepts/configuration.md#auth" >}}) for every
`AUTH_*` variable and default. Key points:

- `AUTH_SECRET` must be at least 32 bytes for `hs256`; `AUTH_JWT_ALG=eddsa`
  requires `AUTH_JWT_KEY_FILE` (PKCS#8 Ed25519 PEM).
- `AUTH_TRANSPORTS` defaults to `cookie,bearer`; remove one to stop accepting
  that credential transport.
- CSRF is on by default (`AUTH_CSRF=true`, cookie `csrf`); bearer transport is
  unaffected. Set `AUTH_CSRF=false` only if every mutation needs another
  CSRF mechanism (see below).
- `AUTH_LOCK_AFTER=0` disables account lockout.
- `AUTH_REQUIRE_VERIFIED=true` rejects sign-in until email is verified and
  skips auto-login at sign-up.

## Service construction

```go
svc, err := auth.New(db, cfg, log, auth.WithSender(mySender))
```

`New` validates config, builds the signer from the configured algorithm,
hashes a dummy password for timing equalization, and defaults to `LogSender`.
`lib.App.InitAuth(cfg)` calls `auth.New(db, cfg, log)` without options.

Service options: `WithSigner`, `WithSender`, `WithClock`.

## Token model

- **Session token**: opaque 32-byte token stored as a SHA-256 hash. Sent in the
  `session` cookie (`HttpOnly`, `Secure` per config, `SameSite` per config) and
  also returned as `refreshToken` by `/auth/token*`. Sessions are rows, so
  revocation is immediate.
- **Access token**: short-lived JWT (`sub`, `role`, `sid`, `aud`, `iat`, `nbf`,
  `exp`) signed with HS256 or EdDSA. Verified statelessly.
- `/auth/token/refresh` rotates the session token hash and issues a new access
  token.
- Password reset revokes all sessions for the user.

## CSRF

`auth.CSRF(cfg)` is installed in the global chain by
`lib.App.SetupMiddlewares` (after `Audit`, before `Recover`) when
`AUTH_CSRF=true` (the default) and is a no-op otherwise.

- **Mechanism**: double-submit cookie. The readable `csrf` cookie
  (`AUTH_CSRF_COOKIE_NAME`, not `HttpOnly`, same `Secure`/`SameSite`/TTL as
  the session cookie) must be echoed in the `X-CSRF-Token` header; values are
  compared in constant time. Tokens shorter than 32 chars are treated as
  missing.
- **Safe methods** (`GET`, `HEAD`, `OPTIONS`) always pass and receive a fresh
  CSRF cookie when one is missing. The token is stored on the request context
  (`auth.CSRFTokenFromContext`).
- **Unsafe methods** are checked only for cookie-session requests: if a
  session cookie is present (and the cookie transport is enabled), the header
  must match or the request fails `403` problem+json (`invalid csrf token`).
  Bearer requests, anonymous requests (left to the auth guards → `401`), and
  requests without the cookie transport bypass the check.
- **`GET /auth/csrf`** (registered only when CSRF is enabled) returns
  `{csrfToken}` — from context when the middleware ran, otherwise it mints a
  token and sets the cookie via a Huma `Set-Cookie` output field.

Browser clients read the `csrf` cookie (or call `GET /auth/csrf`) and send
`X-CSRF-Token` on mutations; the example SPA does this in its `api()` helper.
See [auth model]({{< relref "/docs/concepts/auth-model.md#csrf" >}}) for the full flow.

Full flow details are in
[concepts/auth-model]({{< relref "/docs/concepts/auth-model.md" >}}).

## Guards and context

```go
// chi
r.Group(func(r chi.Router) {
    r.Use(auth.RequireAuth(app.Auth, app.Log))
    r.Use(auth.RequireRole("admin"))
    r.Get("/admin", handler)
})

// huma, per operation
Middlewares: huma.Middlewares{
    auth.HumaMiddleware(api, app.Auth, app.Log),
    auth.HumaRequireRole(api, "admin"),
}
```

`auth.PrincipalFromContext(ctx)` returns the resolved `Principal` in both
styles; `RequirePrincipal(ctx)` returns `ErrUnauthenticated` when absent.
`auth.CapturePrincipal(ctx)` lets outer middleware (`RequestLog`, `Audit`) read
a principal resolved later in the chain.

Required in template: yes (wired in `cmd/api`). Status of individual auth
features is in the [feature matrix]({{< relref "/docs/overview.md#auth" >}}).
