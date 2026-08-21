# gd-demo-3-addons — step 3: backing services

Third of the five graduated demo repositories for
[git-deploy-operator](https://github.com/fsamin/git-deploy-operator).

**What this repository proves:** asking for a database is one command, and the
user never handles a credential. The platform provisions the service, injects
its connection URL, and holds the application's release until the database is
actually reachable.

## Demo

```sh
git-deploy -n demo init --name addons
```

Open the page first: both blocks say `(not attached — try: git-deploy addon
add …)`. That "before" state is half the demo. Then:

```sh
git-deploy addon add postgresql     # a CloudNativePG cluster; DATABASE_URL injected
git-deploy addon list
git-deploy addon add redis          # an ephemeral cache; REDIS_URL injected
```

Reload the page: the visit counter climbs on every refresh, so the database is
really being written to. The connection URLs are printed with their password
masked — the application can use them, nobody had to read them.

Finish on the UI's *Configuration* page: `DATABASE_URL` and `REDIS_URL` are
listed there as read-only rows marked `⚙ the postgresql add-on` — the page never
claims less than what the application really has, and refuses to let you edit a
value whose real source is elsewhere.

> Removing the postgresql add-on deletes its database, data included. The visit
> counter starting from 1 again is how you see it.

## Locally

```sh
DATABASE_URL=postgres://localhost/demo?sslmode=disable REDIS_URL=redis://localhost:6379 go run .
```
