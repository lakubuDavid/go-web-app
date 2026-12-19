---
title: "5. Accounts & auth"
weight: 5
---

**Goal:** let users register and sign in, understand the two credential
transports, and protect mutating car operations.

**Files:** `lib/auth/` (`routes.go`, `service.go`, `middleware.go`, `config.go`,
`migrations/00001_auth.sql`), `cmd/api/main.go`.

Everything auth-related lives in `lib/auth`; the project only registers its
routes and attaches guards to protected operations. Reference pages:
[components/lib/auth]({{< relref "/docs/components/lib/auth.md" >}}) and
[auth model]({{< relref "/docs/concepts/auth-model.md" >}}).

In this step you'll wire up accounts. The interesting design point is the hybrid credential: an opaque, revocable session cookie for browsers plus short-lived JWTs for API clients — with CSRF protection layered on the cookie mutations only.

By the end of this step, you will have:

- signed in with a cookie jar and fetched a CSRF token,
- issued and refreshed a bearer token pair,
- verified sign-out revocation and the verification/reset email flows.

## Routes

`auth.RegisterRoutes` mounts eleven operations:

| Method + path | Auth | What it does |
|---|---|---|
| `GET /auth/csrf` | public (only when `AUTH_CSRF=true`) | Return `{csrfToken}` and set the readable `csrf` cookie if needed |
| `POST /auth/sign-up` | public | Create a user, send the verification email, optionally open a session (`201`) |
| `POST /auth/sign-in` | public | Verify credentials; set the session cookie (`200`) |
| `POST /auth/token` | public | Return `{accessToken, refreshToken, expiresIn}` for API clients |
| `POST /auth/token/refresh` | public | Rotate the refresh token and issue a new token pair |
| `POST /auth/sign-out` | optional | Revoke the current session and clear the cookie (`204`) |
| `GET /auth/session` | required | Return the signed-in user |
| `POST /auth/verify-email` | public | Consume a verification token (`204`) |
| `POST /auth/resend-verification` | required | Send a fresh verification link |
| `POST /auth/forgot-password` | public | Send a reset link; always `204` for unknown emails |
| `POST /auth/reset-password` | public | Set a new password and revoke all sessions |

The routes are registered in `cmd/api/main.go` with
`auth.RegisterRoutes(a.API, auth.Deps{Service: a.Auth, Log: a.Log})`.

## Two credentials, one session

When a sign-in or sign-up creates a session, two credentials are issued:

1. **Session cookie** — an opaque 32-byte random token. Stored in the
   `sessions` table only as a SHA-256 hash. Sent as `Set-Cookie: session=...;
   HttpOnly; SameSite=Lax` (configurable via `AUTH_COOKIE_*`). Because the
   session is a row, signing out or resetting a password revokes it
   immediately.
2. **JWT access token** — short-lived (default `15m`) and stateless, with
   claims `sub`, `role`, `sid`, `aud`, `iat`, `nbf`, `exp`. Used as
   `Authorization: Bearer <token>` by CLI and native clients. The signing
   algorithm is HS256 by default or EdDSA (`AUTH_JWT_ALG=eddsa` with a PKCS#8
   Ed25519 key file).

The same opaque session token doubles as the refresh token: `POST
/auth/token/refresh` rotates its hash and returns a new pair. Guards try the
bearer token first, then the cookie, and check `AUTH_TRANSPORTS` (default
`cookie,bearer`) so you can disable either transport.

## CSRF protection

Cookie-session mutations are protected by a double-submit token
(`auth.CSRF`, on by default):

- Safe requests receive a readable `csrf` cookie (not `HttpOnly`); clients
  echo its value in `X-CSRF-Token` on `POST`/`PUT`/`PATCH`/`DELETE`.
  Comparison is constant-time; failure returns `403` (`invalid csrf token`).
- Bearer requests, anonymous requests (guards return `401`), and
  `AUTH_CSRF=false` setups bypass the check.
- `GET /auth/csrf` returns the token from the request context, or mints one
  and sets the cookie when the middleware is not installed.

The SPA does this automatically in its `api()` helper (see
[step 7]({{< relref "/docs/tutorial/07-frontend.md" >}})). Full details:
[auth model]({{< relref "/docs/concepts/auth-model.md#csrf" >}}).

## Passwords and protection

- Passwords are hashed with Argon2id ([`golang.org/x/crypto/argon2`](https://pkg.go.dev/golang.org/x/crypto/argon2))
  in PHC string format, with a random 16-byte salt per hash. Cost defaults:
  64 MiB, 3 iterations, 2 threads.
- Policy is length only: minimum 12, maximum 128 bytes. Inputs over the
  maximum are SHA-256 normalized before hashing to prevent CPU exhaustion.
- Five consecutive failed sign-ins lock the account for 15 minutes
  (`AUTH_LOCK_AFTER`, `AUTH_LOCK_FOR`; set `AUTH_LOCK_AFTER=0` to disable).
- Unknown emails and wrong passwords produce the same `ErrInvalidCredentials`
  and run a dummy Argon2 verification, so responses do not reveal whether an
  account exists.
- Tokens (verification, password reset) are stored hashed and are single-use
  with expiry. A password reset revokes every session for the user.

## Protecting routes

Protect a Huma operation by adding the inline middleware:

```go
huma.Register(api, huma.Operation{
    OperationID: "create-car",
    Method:      http.MethodPost,
    Path:        "/api/cars",
    Middlewares: huma.Middlewares{auth.HumaMiddleware(api, a.Auth, log)},
}, func(ctx context.Context, in *createCarRequest) (*carResponse, error) {
    // auth.RequirePrincipal(ctx) is available here if you need the user ID.
})
```

`auth.HumaMiddleware` returns `401` when no valid cookie or bearer token is
present and attaches an `auth.Principal` to the context. `auth.RequireRole`
and `auth.HumaRequireRole(api, "admin")` are available for role checks — the
template does not restrict any route by role, but new users get
`AUTH_DEFAULT_ROLE=user`.

For plain chi handlers, use `auth.RequireAuth(a.Auth, log)` on a route group
or `router.With(...)`.

## Walk through it with curl

### Sign in and keep the cookie

```sh
curl -s -i -c /tmp/cars.cookies -X POST http://127.0.0.1:8080/auth/sign-in \
  -H 'Content-Type: application/json' \
  -d '{"email":"seller@example.com","password":"correct horse battery staple"}'
```

Expected (`200`):

```http
HTTP/1.1 200 OK
Content-Type: application/json
Set-Cookie: session=…; Path=/; Expires=…; Max-Age=604800; HttpOnly; SameSite=Lax
```

The body is `{"user": {"id": "…", "email": "seller@example.com", "name": "Demo Seller", "role": "user", "emailVerifiedAt": "…", "metadata": {}, "createdAt": "…", "updatedAt": "…"}}`.
`password_hash`, `failed_login_attempts` and `locked_until` never appear in
JSON.

Use the cookie:

```sh
curl -s -b /tmp/cars.cookies http://127.0.0.1:8080/auth/session | jq '.user | {id, email, role}'
```

Cookie-session mutations also need the CSRF token. Fetch it (the response
sets/refreshes the readable `csrf` cookie in your jar):

```sh
CSRF=$(curl -s -b /tmp/cars.cookies -c /tmp/cars.cookies \
  http://127.0.0.1:8080/auth/csrf | jq -r .csrfToken)
echo "$CSRF" | cut -c1-16
```

Expected: a 43-character token. Send it as `X-CSRF-Token` on writes, e.g.
`curl -b /tmp/cars.cookies -H "X-CSRF-Token: $CSRF" -X POST .../api/cars`.
Bearer-token requests (below) skip this check.

### Bearer tokens for API clients

```sh
curl -s -X POST http://127.0.0.1:8080/auth/token \
  -H 'Content-Type: application/json' \
  -d '{"email":"seller@example.com","password":"correct horse battery staple"}' \
  | jq '{expiresIn, accessToken: (.accessToken[0:24] + "..."), refreshToken: (.refreshToken[0:16] + "...")}'
```

```json
{
  "expiresIn": 900,
  "accessToken": "eyJhbGciOiJIUzI1NiIsInR5...",
  "refreshToken": "WH8tigEM6I6TkLWy..."
}
```

```sh
ACCESS=$(curl -s -X POST http://127.0.0.1:8080/auth/token \
  -H 'Content-Type: application/json' \
  -d '{"email":"seller@example.com","password":"correct horse battery staple"}' \
  | jq -r .accessToken)

curl -s -o /dev/null -w '%{http_code}\n' -X POST http://127.0.0.1:8080/api/cars \
  -H "Authorization: Bearer $ACCESS" \
  -H 'Content-Type: application/json' \
  -d '{"make":"Honda","model":"Fit","year":2018,"price":12500}'
```

Expected: `201`. Expired access tokens are refreshed with
`POST /auth/token/refresh` and the `refreshToken`; the old refresh token stops
working because the session hash was rotated.

### Sign out

```sh
curl -s -o /dev/null -w '%{http_code}\n' -b /tmp/cars.cookies \
  -H "X-CSRF-Token: $CSRF" -X POST http://127.0.0.1:8080/auth/sign-out
curl -s -o /dev/null -w '%{http_code}\n' -b /tmp/cars.cookies http://127.0.0.1:8080/auth/session
```

Expected: `204` then `401`. Signing out is itself a cookie-session mutation,
so it needs the CSRF header. Revoking happens immediately.

### Sign up and verification

```sh
curl -s -i -X POST http://127.0.0.1:8080/auth/sign-up \
  -H 'Content-Type: application/json' \
  -d '{"email":"buyer@example.com","name":"Buyer","password":"a-long-enough-password"}'
```

Expected: `201` with the user in the body and a `Set-Cookie` header (auto-login
is on by default). The server also logs the verification email through the
default `LogSender`:

```text
level=INFO msg="auth email" to=buyer@example.com subject="Verify your email" body="Use this link to verify your email: http://localhost:8080/verify-email?token=..."
```

Open the link in the browser (the SPA's `/verify-email` view posts the token to
`POST /auth/verify-email`) or post the token directly:

```sh
curl -s -o /dev/null -w '%{http_code}\n' -X POST http://127.0.0.1:8080/auth/verify-email \
  -H 'Content-Type: application/json' -d '{"token":"<token from the log>"}'
```

Expected `204`. Set `AUTH_REQUIRE_VERIFIED=true` to reject sign-in with `403`
until that verification happens. In production, plug a real email provider
(see [plug an email sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}})) before
relying on verification or password reset.

Forgot/reset password works the same way: `POST /auth/forgot-password` always
returns `204`, the reset link is logged/emailed, and `POST /auth/reset-password`
with `{token, password}` stores the new Argon2id hash and revokes all sessions.

## Auth flow

```mermaid
sequenceDiagram
    participant B as Browser / API client
    participant R as auth routes
    participant S as auth.Service
    participant DB as users / sessions / verifications

    B->>R: POST /auth/sign-in {email, password}
    R->>S: SignIn(ctx, input)
    S->>DB: GetUserByEmail
    alt unknown email
      S->>S: dummy Argon2 verify (constant time)
      S-->>B: 401 invalid credentials
    else known email
      S->>S: Argon2id verify stored PHC hash
      alt wrong password or locked account
        S->>DB: record failure / lock
        S-->>B: 401 or 429
      else valid
        S->>DB: INSERT session (token hash, expiry)
        S->>S: sign JWT (sub, role, sid, aud, exp)
        S-->>B: 200 {user} + Set-Cookie session
      end
    end

    B->>R: GET /auth/session (cookie)
    R->>S: AuthenticateSession
    S->>DB: lookup SHA-256(token hash)
    S-->>B: 200 {user}

    B->>R: GET /auth/csrf
    R-->>B: {csrfToken} + Set-Cookie csrf
    B->>R: mutations send X-CSRF-Token (auth.CSRF verifies)
    B->>R: POST /auth/sign-out + X-CSRF-Token
    R->>S: SignOut(session id)
    S->>DB: mark session revoked
    S-->>B: 204 + clear cookie
```

## Check

```sh
# Revoke any test cookie jar, then confirm protected writes reject anonymous callers
curl -s -o /dev/null -w 'anonymous create: %{http_code}\n' -X POST http://127.0.0.1:8080/api/cars \
  -H 'Content-Type: application/json' -d '{}'
grep -n 'HumaMiddleware' internal/routes/car.go
```

## What to expect

- `anonymous create: 401`.
- `grep` reports three matches: `create-car`, `update-car` and `delete-car`.
- The bearer-token create above returns `201`; using an old cookie after sign
  out returns `401`.
- If you set `AUTH_REQUIRE_VERIFIED=true` and sign in with an unverified
  account, expect `403` with `"email not verified"`.

## Checkpoint

- [ ] `GET /auth/session` returns the demo seller with the cookie.
- [ ] A bearer token creates a car (`201`) with no CSRF header.
- [ ] After sign-out, the old cookie returns `401`.

Next: [photo uploads]({{< relref "/docs/tutorial/06-uploads.md" >}}).
