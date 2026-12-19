---
title: Auth routes
weight: 1
---

Registered by `auth.RegisterRoutes(api, auth.Deps{Service, Log})` under
`/auth/*`. Source: `lib/auth/routes.go`.

## Endpoints

| Method | Path | Auth | Request body | Success | Notes |
|---|---|---|---|---|---|
| GET | `/auth/csrf` | public | none | `200 { csrfToken }` + readable `Set-Cookie` when no token in context | Only registered when `AUTH_CSRF=true`; token for cookie-session mutations |
| POST | `/auth/sign-up` | public | `{ email, name?, password }` | `201 { user }` + `Set-Cookie` when cookie transport is enabled and auto-login runs | Sends a verification email (failure is logged, not fatal). `409` email taken; `422` invalid email / password policy |
| POST | `/auth/sign-in` | public | `{ email, password }` | `200 { user }` + `Set-Cookie` when cookie transport enabled | `401` invalid credentials; `403` email not verified (only when `AUTH_REQUIRE_VERIFIED=true`); `429` account locked |
| POST | `/auth/token` | public | `{ email, password }` | `200 { accessToken, refreshToken, expiresIn }` | Credentials check same as sign-in; no cookie set |
| POST | `/auth/token/refresh` | public (refresh token in body) | `{ refreshToken }` | `200 { accessToken, refreshToken, expiresIn }` | Rotates the refresh token hash; `401` when expired, revoked or unknown |
| POST | `/auth/sign-out` | optional credentials | none | `204` + cookie clearing `Set-Cookie` | Revokes the session resolved from cookie or bearer; no-op when already dead |
| GET | `/auth/session` | required | none | `200 { user }` | `401` without a valid cookie/bearer |
| POST | `/auth/verify-email` | public | `{ token }` | `204` | `400` invalid, expired or already used token |
| POST | `/auth/resend-verification` | required | none | `204` | No-op when already verified |
| POST | `/auth/forgot-password` | public | `{ email }` | `204` always | Unknown emails are ignored (no account enumeration); sends reset link when found |
| POST | `/auth/reset-password` | public | `{ token, password }` | `204` | `400` bad token; `422` password policy; revokes all sessions |

## User object

```json
{
  "id": "uuid",
  "email": "seller@example.com",
  "name": "Demo Seller",
  "role": "user",
  "emailVerifiedAt": "2026-06-01T09:00:00Z",
  "metadata": {},
  "createdAt": "2026-06-01T09:00:00Z",
  "updatedAt": "2026-06-01T09:00:00Z"
}
```

`password_hash`, `failed_login_attempts` and `locked_until` are never
serialized. `metadata` is raw JSON for project-specific user fields.

## Tokens and cookies

- Session cookie: named by `AUTH_COOKIE_NAME` (default `session`), `HttpOnly`,
  `Path=/`, `Secure` when `AUTH_COOKIE_SECURE=true`, `SameSite` from config.
  Its value is the opaque session token, also returned as `refreshToken`.
- Access token: JWT with `sub`, `role`, `sid`, `aud`, `iat`, `nbf`, `exp`;
  lifetime `AUTH_ACCESS_TTL` (default 15m); `expiresIn` is seconds.
- `Set-Cookie` is emitted only when the cookie transport is enabled in
  `AUTH_TRANSPORTS`.

## CSRF token

Enabled by default (`AUTH_CSRF=true`); see
[configuration]({{< relref "/docs/concepts/configuration.md#auth" >}}).

- `GET /auth/csrf` returns `{ "csrfToken": "..." }`. With the global CSRF
  middleware installed, safe requests already carry a readable `csrf`
  cookie + context token; the route returns that token, or mints one and sets
  the cookie when middleware is absent.
- Unsafe cookie-session requests must echo the token in `X-CSRF-Token`;
  mismatch or absence → `403` problem+json (`invalid csrf token`).
- Bearer-token requests and anonymous requests bypass the check (guards still
  return `401` where auth is required). Safe methods (`GET`/`HEAD`/`OPTIONS`)
  always pass.
- The CSRF cookie (`AUTH_CSRF_COOKIE_NAME`, default `csrf`) is not `HttpOnly`
  so browser JS can read it; it shares `Secure`/`SameSite`/TTL with the
  session cookie.

## Email links

`AUTH_BASE_URL` + `/verify-email?token=...` and
`/reset-password?token=...` are sent by `ForgotPassword` / sign-up. The SPA
handles those paths and calls the POST endpoints above.
