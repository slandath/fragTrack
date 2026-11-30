# fragTrack Go app

Single-user cologne buy list — one Go process, SQLite file. Fragrances
carry freeform purchase bookmarks (label + URL) for click-through
buying. There is no price scraping: no fetcher, no browser, no
background jobs.

## Run

```sh
APP_SECRET=change-me DATA_PATH=./data/fragtrack.db go run .
```

Visit `http://localhost:3000/?key=change-me` once (secret becomes a cookie). All routes except `GET /healthz` return 401 without it.

- `APP_SECRET` — required. Gates every non-health route.
- `PORT` — default `3000`.
- `DATA_PATH` — default `./data/fragtrack.db`. On Railway, mount the volume at the data directory (e.g. `/app/data`) and point `DATA_PATH` at the file inside it (e.g. `/app/data/fragtrack.db`).
- `BACKUP_DIR` — timestamped copies go here (default `<data dir>/backups`); an empty value still falls back to the default.

## Data

One SQLite file (WAL). Each backup checkpoints (`PRAGMA wal_checkpoint`) first, so the copy is self-contained — an uncheckpointed copy is not a backup. Restore: stop, copy back to `DATA_PATH`, start. Pull off Railway: `railway volume files download /backups ./backups`.

Schema version lives in `meta(version)` (current: 3). Version 2 migrated the old price-tracking tables to bookmarks: retailer names became freeform labels, price/freshness columns were dropped (history discarded by owner decision), exact-URL duplicates are rejected. Version 3 added the optional accords reference column. A newer-version DB refuses to start.

The add-fragrance form offers an optional 10ML lookup (browser calls `mcp.10ml.com` directly, no key): picking a match fills brand, name, accords, year, gender, family, key notes, the character blurb, and the 10ML link. No image comes back from that API, so none is stored. The stored reference data renders in a collapsed "10ML info" panel on the list and detail pages. Renaming a fragrance clears its reference copy so it never shows another fragrance's data.

## Bookmarks

Links are label + URL, both freeform, several per fragrance. Duplicates are rejected by exact URL (409). Both the forms (required attributes, URL input) and the server (non-empty label, well-formed http/https URL, no credentials) validate; the server is the real gate.

## Deploy (Railway)

Build from `app/Dockerfile` (repo root also holds the legacy Node app, so set the service Dockerfile path explicitly). Mount the volume at the data dir, export `APP_SECRET`. PR Environments give per-PR previews — check health + one add/delete round-trip before merging.
