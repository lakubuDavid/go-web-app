---
title: How-to
weight: 8
---

Task-oriented guides. Each assumes the repository is checked out and `mise`
is installed.

| Guide | Task |
|---|---|
| [Getting started]({{< relref "/docs/how-to/getting-started.md" >}}) | Install tools, configure env, migrate, seed and run locally |
| [Add a resource]({{< relref "/docs/how-to/add-a-resource.md" >}}) | Use the scaffold generator and wire model, service, routes and migration |
| [Switch database]({{< relref "/docs/how-to/switch-database.md" >}}) | Use Postgres/MySQL instead of the default SQLite |
| [Configure auth]({{< relref "/docs/how-to/configure-auth.md" >}}) | Secrets, EdDSA keys, cookies, transports, verification and lockout |
| [Plug an email sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}}) | Implement `auth.Sender` and wire it into the app |
| [Deploy]({{< relref "/docs/how-to/deploy.md" >}}) | Build an image, run migrations, production env, behind a proxy, Koyeb notes |
