# KAGE

A privacy-preserving PII detection and anonymization platform. Its planned
headline feature is an **LLM privacy proxy**: mask sensitive values in a
prompt, send only masked text to a model, and restore values in the streamed
reply.

**Current status: Phase 1 (V1 skeleton).** The repository has a Go API with
health endpoints, a React shell, Docker Compose, and CI. Text processing is
not built yet. This page accepts no text. The app is not deployed yet.

## Repository layout

```text
.
├── backend/go-api/            Go API (standard library net/http)
│   ├── cmd/api/main.go        Entry point: config, server, shutdown
│   ├── internal/config/       Environment config with validation
│   ├── internal/httpapi/      Routes, handlers and middleware
│   ├── Dockerfile
│   └── go.mod
├── frontend/                  React + TypeScript + Vite + Tailwind CSS
│   ├── src/App.tsx            Workspace shell
│   ├── src/components/        Service status panel
│   ├── src/lib/api.ts         Health check call
│   ├── Dockerfile             Build with Vite, serve with nginx
│   ├── nginx.conf             Same-origin proxy to the API
│   └── vite.config.ts         Dev proxy to the API
├── docs/                      Spec, decisions, plan and contracts
├── scripts/check_offsets.py   Checks API example offsets
├── .github/workflows/ci.yml   Format, lint, tests and builds
├── docker-compose.yml
├── .env.example
└── README.md
```

`docs/` is listed in `.gitignore` right now. It is not tracked until that
open decision is settled.

## Requirements

- Go 1.27.1 or newer
- Node.js 24 and npm
- Docker with Compose (optional, for the container path)
- Python 3 with PyYAML (optional, for `scripts/check_offsets.py`)

## Local setup

Copy the example environment file. Every value has a safe default, so this
step is optional for a plain local run.

```bash
cp .env.example .env
```

### 1. Start the Go API

```bash
cd backend/go-api
go run ./cmd/api
```

The API listens on `http://localhost:8080` by default.

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}

curl http://localhost:8080/readyz
# {"status":"ready"}

curl http://localhost:8080/api/v1/health
# {"status":"ok","api_version":"v1"}
```

### 2. Start the frontend

Open a second terminal:

```bash
cd frontend
npm ci
npm run dev
```

Open `http://localhost:5173`. The Vite dev server forwards `/api`, `/healthz`
and `/readyz` to `http://localhost:8080`, so the browser stays on one origin.
The page shows the API health state with loading, connected and error states.

## Docker Compose

Docker Compose runs the API and the frontend with nginx.

```bash
cp .env.example .env
docker compose up --build
```

- Frontend: `http://localhost:3000`
- API: `http://localhost:8080`

The frontend container proxies `/api` to the API container, so the browser
needs no CORS. Stop the stack with `Ctrl+C`, then run `docker compose down`.

## Environment variables

| Variable                   | Default                  | Purpose                                             |
| -------------------------- | ------------------------ | --------------------------------------------------- |
| `APP_ENV`                  | `development`            | `development` or `production`                       |
| `PORT`                     | `8080`                   | API listen port, 1–65535                            |
| `LOG_LEVEL`                | `info`                   | `debug`, `info`, `warn` or `error`                  |
| `ALLOWED_ORIGINS`          | `http://localhost:5173`  | Comma-separated browser origins allowed to call the API |
| `MAX_REQUEST_BODY_BYTES`   | `65536`                  | Request body limit (64 KiB)                         |
| `SHUTDOWN_TIMEOUT_SECONDS` | `10`                     | Wait time for in-flight requests on shutdown        |
| `VITE_API_BASE_URL`        | empty                    | API origin when the frontend is served elsewhere    |

Invalid values stop the API at startup. Error messages name the variable and
the expected form, not the value.

## Commands

Backend:

```bash
cd backend/go-api
gofmt -l .            # must print nothing
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

Frontend:

```bash
cd frontend
npm run lint
npm run typecheck
npm run build
```

Contract example check:

```bash
python scripts/check_offsets.py
```

Compose config check:

```bash
docker compose config
```

CI runs formatting, vet, Go tests (with the race detector), the Go build,
frontend lint, typecheck and build, and both container builds.

## API (V1)

| Method | Path             | Purpose                      |
| ------ | ---------------- | ---------------------------- |
| GET    | `/healthz`       | Liveness: process is alive   |
| GET    | `/readyz`        | Readiness: ready for traffic |
| GET    | `/api/v1/health` | Versioned API health         |

- `GET /readyz` returns `{"status":"ready"}` or `503 {"status":"not_ready"}`
  while the server is shutting down.
- Health responses contain only a status field (and `api_version` for the
  versioned route). They never show config, secrets, addresses or stack traces.
- Every response has an `X-Request-ID` header. The server always creates it and
  ignores a client-supplied value.
- Unknown paths and wrong methods return JSON errors with a `request_id`.
- A request body over the limit returns `413 PAYLOAD_TOO_LARGE`.

Error format:

```json
{
  "error": {
    "code": "ROUTE_NOT_FOUND",
    "message": "The requested resource was not found.",
    "request_id": "req_0123456789abcdef01234567"
  }
}
```

The draft contract for all planned V1/V2 endpoints is `docs/openapi.yaml`.
Only the three health endpoints are implemented now.

## Architecture (V1)

```text
Browser (React) ──/api/v1/health──▶ Vite proxy (dev) or nginx (Docker) ──▶ Go API
```

- The Go API is stateless and uses no database.
- The backend uses the standard library only. No router dependency.
- Middleware order: request ID → logging → security headers → panic recovery →
  CORS → body limit → routes.
- Logs are JSON lines with `request_id`, `method`, `route`, `status`,
  `response_bytes` and `duration_ms`. The raw path, query, headers and body are
  never logged.
- Graceful shutdown marks readiness false, then waits for in-flight requests
  up to `SHUTDOWN_TIMEOUT_SECONDS`.
- HTTP timeouts: read headers 5 s, read 15 s, write 15 s, idle 60 s.

More detail is in `docs/ARCHITECTURE.md` and `docs/SECURITY.md`.

## Security and privacy

- V1 accepts no user text, stores nothing, and has no cookies or analytics.
- Logs contain operational metadata only. They never contain request bodies,
  matched values, mappings, session IDs, authorization headers or keys.
- Public errors use one JSON format and contain no internal details.
- CORS allows only the origins in `ALLOWED_ORIGINS`.
- Responses set `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`.
- Fixtures and examples are synthetic. Never add real personal data.

Detection can miss sensitive values and can flag harmless ones. Always review
results before sharing. KAGE is a privacy aid, not a guarantee of anonymity or
regulatory compliance.

## Limitations and next steps

- No deployment yet. Deployment needs approval.
- CI is defined but has not run, because the repository has not been pushed.
- Detection, anonymization, sessions, review UI, benchmarks, the LLM proxy and
  the Python NER service come in later phases. See `docs/IMPLEMENTATION_PLAN.md`.
- `docs/` is currently ignored by Git. This needs a decision.
