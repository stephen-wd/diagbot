# DiagBot

DiagBot is a GitHub Issue driven diagnostics platform skeleton.

This repository currently contains:

1. Product and architecture documents in [docs](./docs)
2. Example configuration and GitHub templates in [examples](./examples)
3. A Go backend skeleton for webhook intake, issue parsing, admin APIs, and embedded static asset serving
4. A SvelteKit CSR admin shell for runs, approvals, and configuration views

## Layout

```text
cmd/
  api/        HTTP server
  worker/     background worker placeholder
internal/
  api/        HTTP handlers
  config/     runtime config
  domain/     API and parser models
  github/     GitHub webhook parsing and signature checks
  parser/     rule-first Issue markdown parser
  service/    command parsing helpers
  store/      in-memory sample data store
web/          SvelteKit CSR admin UI
```

## Backend

Run the single Go service:

```bash
go run ./cmd/api
```

Useful env vars:

```bash
ADDR=:8080
DATA_FILE=.data/diagbot.json
GITHUB_WEBHOOK_SECRET=replace-me
FRONTEND_ORIGIN=http://localhost:5173
```

The API exposes:

1. `GET /api/v1/healthz`
2. `GET /api/v1/dashboard`
3. `GET /api/v1/issues`
4. `GET /api/v1/runs`
5. `GET /api/v1/approvals`
6. `POST /api/v1/webhooks/github`

The Go process serves the CSR admin UI from embedded assets under `internal/ui/static`.

Quick commands:

```bash
make dev-api
make web-install
make dev-ui
make test
make build
make clean-data
```

By default the Go service persists issue, run, approval, and webhook state to `DATA_FILE`. For local resets, use `make clean-data`.

## Frontend

The UI is a SvelteKit CSR app under `web/`. Its production build writes directly into `internal/ui/static`, and the Go binary embeds that directory with `go:embed`, so deployment stays as one service.

Install and run when you're ready:

```bash
cd web
npm install
npm run dev
```

Optional env:

```bash
PUBLIC_API_BASE_URL=
```

For local UI development, the bundled Vite config already proxies `/api` to `http://localhost:8080`, so you can keep the UI on same-origin-style requests without hardcoding a second service into the app.

## Release Build

Build the UI, then compile the Go service:

```bash
make web-install
make build
```

`npm run build` writes the CSR bundle directly into `internal/ui/static`, which is the directory embedded by Go.
