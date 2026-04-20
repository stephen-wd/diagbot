# DiagBot

DiagBot is a GitHub Issue driven evidence collection and diagnostics workspace.

The current product direction is:

`GitHub Issue -> AI parsing -> evidence snapshot -> artifact storage -> system issue page -> GitHub summary link`

GitHub remains the entry point and notification surface. The DiagBot system page is the primary workspace for collected evidence, raw artifacts, and follow-up analysis.

This repository currently contains:

1. Product and architecture documents in [docs](./docs)
2. A deployment guide in [docs/diagbot-deployment.md](./docs/diagbot-deployment.md)
3. Example configuration and GitHub templates in [examples](./examples)
4. A Go backend for webhook intake, AI-assisted issue parsing, evidence APIs, and embedded static asset serving
5. A SvelteKit CSR admin shell for issue workspaces, runs, approvals, and configuration views
6. An execution tracker in [docs/execution-plan.md](./docs/execution-plan.md)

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

## Product Shape

The system is designed around four core ideas:

1. `repo-aware AI parsing`
   Issues can stay as free text. The system uses the repository context, issue text, comments, and images to decide whether the issue is a runtime diagnostic case and what context is still missing.

2. `snapshot-first evidence collection`
   The primary goal is to preserve enough logs before rotation, not just grep a few lines and lose the rest later.

3. `issue -> many evidence records`
   A single issue can accumulate many evidence snapshots across reruns, hosts, paths, and time windows.

4. `system page as the main workspace`
   GitHub gets labels, summaries, and a link back into DiagBot. Raw artifacts and detailed evidence stay in DiagBot.

## Backend

Run the single Go service:

```bash
go run ./cmd/api
```

Useful env vars:

```bash
ADDR=:8080
CONFIG_FILE=examples/config/diagbot.example.yaml
DATA_FILE=.data/diagbot.json
ARTIFACT_DIR=.data/artifacts
ARTIFACT_RETENTION_DAYS=0
PUBLIC_BASE_URL=
GITHUB_API_BASE_URL=https://api.github.com
GITHUB_APP_ID=
GITHUB_APP_PRIVATE_KEY=
GITHUB_APP_PRIVATE_KEY_FILE=
GITHUB_TOKEN=
GITHUB_WEBHOOK_SECRET=replace-me
LOKI_BASE_URL=
LOKI_TENANT_ID=
LOKI_BEARER_TOKEN=
AI_BASE_URL=https://api.openai.com/v1
AI_API_KEY=
AI_MODEL=
AI_TIMEOUT_SECONDS=20
AI_IMAGE_MAX_COUNT=3
AI_IMAGE_MAX_BYTES=2097152
AI_IMAGE_FETCH_TIMEOUT_SECONDS=15
FRONTEND_ORIGIN=http://localhost:5173
AUTH_SESSION_SECRET=
GOOGLE_OAUTH_CLIENT_ID=
GOOGLE_OAUTH_CLIENT_SECRET=
```

For a production setup, including `systemd`, reverse proxy, GitHub webhook setup, and Google Workspace login, see [docs/diagbot-deployment.md](./docs/diagbot-deployment.md).

The API exposes:

1. `GET /api/v1/healthz`
2. `GET /api/v1/dashboard`
3. `GET /api/v1/issues`
4. `GET /api/v1/runs`
5. `GET /api/v1/approvals`
6. `GET /api/v1/evidence`
7. `GET /api/v1/issues/{org}/{repo}/{number}`
8. `GET /api/v1/evidence/{id}/artifact`
9. `POST /api/v1/webhooks/github`
10. `POST /api/v1/diagnostics/preview`
11. `POST /api/v1/diagnostics/dry-run`
12. `POST /api/v1/diagnostics/query`

The Go process serves the CSR admin UI from embedded assets under `internal/ui/static`.

Quick commands:

```bash
make dev-api
make dev-api-ollama
make web-install
make dev-ui
make test
make build
make clean-data
```

By default the Go service loads repo/project/env parser rules from `CONFIG_FILE`, persists issue/run/approval/webhook/evidence state to `DATA_FILE`, writes raw evidence artifacts into `ARTIFACT_DIR`, and can perform GitHub comment/label writeback when either `GITHUB_TOKEN` or `GITHUB_APP_ID` plus a private key is set. `GITHUB_APP_PRIVATE_KEY` accepts both multiline PEM and single-line `\n` escaped PEM. The first real log-source path now targets `ssh_file`, so the runtime host must have an `ssh` client available. For local resets, use `make clean-data`.

When `PUBLIC_BASE_URL` is set, DiagBot will hydrate system URLs and artifact download links in API responses and GitHub summary comments. This is the URL users can follow from GitHub back into the DiagBot issue detail page.

When `global.parsing.mode` is `ai_first` and `AI_API_KEY` plus `AI_MODEL` are configured, issue parsing will call the AI parser first and use rules as validation and fallback. The AI parser is asked to classify issues into `runtime_diagnostic`, `product_issue`, or `change_request`, and it is explicitly told not to confuse module prefixes with issue types.

Issue parsing now supports images and structured comments. The server will automatically extract image URLs from markdown images and HTML `img` tags in the issue body and comment bodies, and you can also pass explicit `imageUrls` plus `commentItems` in `parse/preview/dry-run/query` requests. Each `commentItem` can include `authorLogin`, `authorAssociation`, `createdAt`, `updatedAt`, and `body`, so the parser and model can treat later owner/member comments as stronger evidence. For local Ollama testing, the server will fetch accessible HTTP(S) images and inline them as Base64 data URLs before sending them to the model, because current local Ollama OpenAI compatibility rejects remote `image_url` links and expects data URLs instead.

For `ssh_file` log sources, use `ssh_port` when the target host is not listening on the default SSH port `22`.

Each issue can accumulate multiple evidence records. A single issue may have one artifact per host, log path, time window, or rerun. The issue detail API and UI are designed around `issue -> many evidence snapshots`, not a single merged file.

The current code already persists evidence and artifacts, but the next major product step is to make collection more `snapshot-first` than `query-first`, so the system preserves enough logs for later manual analysis even when exact identifiers are missing.

When an issue does not supply an explicit time range, the planner now anchors the snapshot on the issue reference time (webhook `created_at`, or the `createdAt` field on `preview/dry-run/query` requests) and takes a symmetric window around it. The default windows follow PRD §7.4: ±15 minutes for `prod` and ±30 minutes for `dev/staging/test`. Explicit time ranges (e.g. `last 30m`, `2026-04-17 10:20 ~ 10:35 UTC+7`) still take precedence.

Artifact retention: when `ARTIFACT_RETENTION_DAYS` is set to a positive integer, the API process runs an hourly-bootstrap plus daily purge that deletes any artifact whose mtime is older than the configured window and prunes empty per-issue directories. If the env var is unset or zero, the retention value falls back to `policies.retention.raw_artifact_days` in the config file. A value of `0` disables automatic cleanup; operators must then manage disk usage out of band.

Image handling is bounded and degradable:
- only the first `AI_IMAGE_MAX_COUNT` images are considered
- each image is limited to `AI_IMAGE_MAX_BYTES`
- image fetches use `AI_IMAGE_FETCH_TIMEOUT_SECONDS`
- if an image cannot be fetched or is too large, the parser falls back to text-only analysis and adds an explicit image failure note into the model prompt

Regular `issue_comment.created` events are also part of the main flow now. When a user replies on an issue to add missing context such as `environment`, `trace_id`, screenshots, or follow-up analysis, the service reparses the issue with the latest comment content and can move the issue forward from `needs_info` into `collecting`.

Approval no longer blocks the first low-risk evidence snapshot. The current direction is:

1. preserve a bounded snapshot first
2. keep raw artifacts inside DiagBot
3. use approvals for restricted follow-up actions such as raw artifact exposure, expanded collection windows, or higher-risk production access

Evidence and issue detail endpoints:

```bash
GET /api/v1/issues/{org}/{repo}/{number}
GET /api/v1/evidence
GET /api/v1/evidence/{id}/artifact
```

The UI now exposes per-issue detail pages under `/issues/{org}/{repo}/{number}`, where collected evidence, findings, sample lines, and raw artifact links are grouped together. This page is the primary workspace for a diagnostic issue.

For local Ollama testing, use:

```bash
make dev-api-ollama
```

The target defaults to `gemma4:latest`. You can override it per run:

```bash
make dev-api-ollama OLLAMA_MODEL=deepseek-r1:1.5b
```

For analysis-only tests, prefer `POST /api/v1/diagnostics/dry-run`. It never writes back to GitHub or persists evidence, and it accepts an optional `createdAt` so default time windows can be estimated from the original issue creation time instead of the current time.

## Server Setup

To quickly provision a read-only SSH user for file-based log access on a Linux server, use:

```bash
sudo bash scripts/setup-logread-user.sh \
  --pubkey-file /path/to/diagbot.pub \
  --source-ip YOUR_DIAGBOT_SERVER_IP
```

Defaults:
- SSH user: `diagbot-logread`
- log root: `/home/themartian/servers/logs`

The script will:
- create or update the SSH user
- disable password login
- install the SSH public key with `restrict`
- grant ACL-based read access to the log root and traverse access to parent directories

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

`npm run build` writes the CSR bundle directly into `internal/ui/static`, which is the directory embedded by Go. The static build now includes SPA fallback output so dynamic client-side routes like `/issues/{org}/{repo}/{number}` remain available when served by the Go binary.
