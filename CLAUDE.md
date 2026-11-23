# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Recipe Shelf: a Go service that saves recipe URLs (Instagram, Facebook, YouTube, food blogs) or uploaded recipe photos/screenshots and turns them into structured recipes (title, summary, image, ingredients, steps) using Gemini. Product scope, out-of-scope features, and acceptance test cases are in `PROJECT.md`. Read it before adding features.

## Commands

```bash
go build -o recipe-shelf .            # build (CGO required: mattn/go-sqlite3)
GEMINI_API_KEY=... go run .           # run locally on :8080 (DB ./recipes.db, media ./media)
go test ./...                         # all tests
go test ./internal/worker -run TestName -v   # single test
docker compose up --build             # run in Docker (data in the `appdata` volume at /data)

# Reprocess failed recipes offline (or just requeue them with -requeue-only)
go run ./cmd/process_failed -db ./recipes.db [-requeue-only]

# Regenerate Swagger docs (docs/ is generated; don't hand-edit) after changing handler annotations
swag init    # requires github.com/swaggo/swag/cmd/swag
```

Env vars (see `internal/config/config.go`): `GEMINI_API_KEY`, `YOUTUBE_API_KEY` (optional; YouTube fetches fail without it), `DATABASE_URL`, `MEDIA_DIR`, `PORT`, `WORKER_COUNT`. Video sources need the `yt-dlp` binary on PATH (the Docker image installs it along with ffmpeg).

## Architecture

Requests and processing are decoupled through a SQLite-backed job queue:

1. **HTTP layer** (`main.go`, `internal/handler`): chi router. `POST /api/recipes` normalizes the URL (`internal/urlutil`: strips tracking params and fragments for dedup), detects the source type from the host, and inserts a row with status `queued`. A duplicate `normalized_url` returns **409** with the existing recipe. `POST /api/recipes/upload` (multipart field `image`) does the same for photos: `internal/upload` stores the file as `MEDIA_DIR/uploads/<sha256>.<ext>`, the recipe's `url` is that `/media/uploads/...` path and `normalized_url` is `upload:sha256:<hash>` (dedup by content). Deleting a photo recipe removes the uploaded file. Other routes: list, get, delete, `PATCH /{id}/pin`, `POST /{id}/retry`, `/api/version` (reports the yt-dlp version), `/swagger/*`, and `/media/*` for thumbnails.
2. **Worker pool** (`internal/worker`): `WORKER_COUNT` goroutines poll `repo.ClaimQueued()`, an atomic `UPDATE … RETURNING` that moves one row from `queued` to `processing`. The pipeline is fetch, then extract, then save the thumbnail, then `UpdateExtracted` (status `ready`). Any error sets `failed` with `error_message`.
3. **Fetchers** (`internal/fetcher`): `Default.Fetch` dispatches on `SourceType`. Instagram and Facebook go to `VideoFetcher` (yt-dlp metadata/description), YouTube goes to `YouTubeFetcher` (Data API snippet), `photo` goes to `PhotoFetcher` (reads the upload into `FetchResult.ImageData`), and everything else goes to `BlogFetcher`. **JSON-LD fast path:** if a blog page has schema.org `Recipe` JSON-LD, the fetcher sets `PreExtracted` and the worker skips Gemini entirely. Otherwise the page HTML is cleaned and converted to markdown for the LLM.
4. **Extractor** (`internal/gemini`): one prompt to `gemini-4-hydrogen` at temperature 0 with `ResponseSchema`. When `FetchResult.ImageData` is set, the image is sent as a multimodal part with `buildImagePrompt()` instead of text. Both prompts share `outputSpec`. JSON is parsed out of the response, including code fences. A project requirement is to send as little content as possible to the LLM, so keep `RawText` minimal.
5. **Thumbnails** (`internal/thumbnail`): the source image is downloaded (or taken from `ImageData` for uploads), scaled, and saved as `MEDIA_DIR/<id>.jpg`. `image_url` stores the local `/media/<id>.jpg` path, not the remote URL.

### Data and persistence
- SQLite via sqlx with WAL and `SetMaxOpenConns(1)`, so there is one writer and all DB access is serialized. Keep it that way.
- `internal/db/schema.sql` is embedded and run on every startup (`CREATE … IF NOT EXISTS` only). There is no migration framework: new columns on existing DBs need a manual SQL script like `migrate_pinned.sql`, plus the column in `schema.sql` for fresh DBs.
- On startup, recipes stuck in `processing` are requeued (crash recovery).
- The `ingredients` and `steps` columns hold JSON as either `[]model.Section` (with optional section headers) or legacy `[]string`. `handler.parseSectionsAndFlat` accepts both and returns sectioned and flat lists in the API.

### Testing
- Handlers and the worker depend on small `Repo` interfaces defined in their own packages, not on the concrete repository. Mocks for the repo, fetcher, and extractor are in `internal/testutil/mocks.go`. Add new repo methods to the relevant interface and to the mock.
- Tests make no real network, Gemini, or yt-dlp calls. Fetcher tests exercise the parsing helpers directly.

### Frontend
`web/index.html` is a single file embedded into the binary via `go:embed`, built with Alpine.js from a CDN. The server returns it for every non-API path, which makes `/recipes/{id}` deep links work. Per `PROJECT.md`, keep the JS and CSS minimal: no build step, no framework additions.
