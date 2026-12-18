---
title: Plug an email sender
weight: 5
---

Auth sends verification and password-reset emails through the `auth.Sender`
interface. The default `LogSender` logs the message body (including links).

```go
// lib/auth/mail.go
type Message struct {
    To      string
    Subject string
    Text    string
}

type Sender interface {
    Send(ctx context.Context, msg Message) error
}
```

## 1. Implement `auth.Sender`

Example for an HTTP provider (SMTP works the same way with `net/smtp`):

```go
package mailer

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "time"

    "go.lakubudavid.me/go-web-app/lib/auth"
)

type Resend struct {
    APIKey string
    From   string
    Client *http.Client
}

func (r *Resend) Send(ctx context.Context, msg auth.Message) error {
    body, err := json.Marshal(map[string]any{
        "from":    r.From,
        "to":      []string{msg.To},
        "subject": msg.Subject,
        "text":    msg.Text,
    })
    if err != nil {
        return err
    }
    req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
    if err != nil {
        return err
    }
    req.Header.Set("Authorization", "Bearer "+r.APIKey)
    req.Header.Set("Content-Type", "application/json")
    client := r.Client
    if client == nil {
        client = &http.Client{Timeout: 10 * time.Second}
    }
    resp, err := client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    if resp.StatusCode >= 300 {
        return fmt.Errorf("mailer: provider returned %s", resp.Status)
    }
    return nil
}
```

## 2. Wire it

`auth.Service` accepts options in `auth.New(db, cfg, log, auth.WithSender(...))`,
but `lib.App.InitAuth(cfg)` calls `auth.New` without options. Two ways to plug
the sender:

**Option A — construct the service in `cmd/api`** instead of calling
`a.InitAuth`. Dialect detection is the only logic `InitAuth` adds:

```go
if cfg.Auth.Dialect == "" {
    cfg.Auth.Dialect = libmodels.DialectForDriver(cfg.Database.Driver)
}
authSvc, err := auth.New(a.DB, cfg.Auth, a.Log,
    auth.WithSender(&mailer.Resend{APIKey: os.Getenv("RESEND_API_KEY"), From: os.Getenv("MAIL_FROM")}),
)
if err != nil {
    return err
}
a.Auth = authSvc
```

**Option B — extend `lib.App.InitAuth`** to accept `opts ...auth.Option` and
forward them to `auth.New(a.DB, cfg, a.Log, opts...)`, then pass
`auth.WithSender(...)` through a small internal helper called from `cmd`.

`auth.New` validates the config and builds the signer before options run; a
failing provider call is returned to callers where handled (forgot password)
or logged (verification on sign-up), and never fails user creation.

## 3. Verify

Trigger sign-up or `POST /auth/forgot-password` with a real address and check
the provider delivered the message. Links use `AUTH_BASE_URL`; make sure it is
reachable from the recipient's browser.

The sender is also injectable in tests with `auth.WithSender(fakeSender)`.
