# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Run tests
go test ./...

# Run a single test
go test ./internal/handler/... -run TestAddRecipe

# Build binary
go build -o recipe-shelf .

# Start local stack (app only — no external DB needed)
podman-compose up
```

> **Containers**: This project uses **Podman** (`podman`, `podman-compose`), not Docker. The Dockerfile and `docker-compose.yml` are standard format — only the CLI differs.

## Environment

Copy `.env.example` to `.env`. Required variables:

- `DATABASE_URL` — SQLite file path (default: `./recipes.db`)
- `GEMINI_API_KEY` — Google Gemini API key
- `PORT` (default: `8080`)
- `WORKER_COUNT` (default: `3`)
- `MEDIA_DIR` (default: `./media`) — directory where downloaded Instagram videos are saved

## Architecture

```plaintext
HTTP Request (Add URL)
    ↓
handler → repository (queued status)
    ↓
worker pool polls SQLite (UPDATE … RETURNING, serialized by WAL mode)
    ├─ fetcher  (Instagram / blog content extraction)
    └─ gemini   (LLM-based structured extraction)
    ↓
repository (ready / failed status)
```

**Request lifecycle for adding a recipe:**

1. User POSTs a URL → `urlutil` normalizes it and detects source type (`instagram` / `blog`)
2. `repository.Create` deduplicates via normalized URL and inserts with `queued` status
3. Background workers (`worker.Pool`) continuously poll `ClaimQueued()` and process jobs
4. Processing: fetch raw content via `fetcher`, extract structured recipe via `gemini`, update status to `ready` or `failed`
5. Detail page uses `<meta http-equiv="refresh">` to poll until status changes (zero JavaScript)

**Key packages under `internal/`:**

| Package | Role |
| --- | --- |
| `config` | Env var loading and validation |
| `model` | `Recipe` struct; `Status` and `SourceType` enums |
| `db` | SQLite connection; applies embedded schema on startup |
| `repository` | CRUD, duplicate detection, `ClaimQueued` for workers |
| `handler` | Chi HTTP handlers for all routes |
| `worker` | Goroutine pool; graceful shutdown via context cancellation |
| `fetcher` | Source-specific content fetch (Instagram, blog); detects JSON-LD to skip Gemini |
| `gemini` | Gemini API client; strict JSON prompt, 4000-char input cap |
| `urlutil` | URL normalization (strips tracking params), source detection |
| `testutil` | Mock implementations for use in tests |

**Database:** SQLite (via `modernc.org/sqlite`, pure Go — no CGO). Single `recipes` table; ingredients and steps stored as JSON TEXT. Schema is embedded in `internal/db/schema.sql` and applied idempotently via `CREATE TABLE IF NOT EXISTS` on every startup. On startup, any `processing` recipes are reset to `queued` for crash recovery. WAL mode is enabled for concurrent reads alongside writes.

## Testing

Tests use the standard `testing` package with mocks from `testutil`. Do **not** call the real Gemini API or real external URLs in tests — use the mock fetcher and mock extractor interfaces. All tests must pass with `go test ./...` offline.
