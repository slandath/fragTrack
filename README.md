# Frag Tracker

A single-user cologne buy list. Keep a short list of fragrances you like or want. When a bottle runs out, open the wish list, pick the next one, and click through to a retailer to buy it.

One Go process serves the pages and stores the data. There is no price tracking, no scraping, no background jobs, and no login system.

## Features

- Capture a fragrance in seconds: brand, name, size, and an owned/not-owned flag.
- Wish list: the not-owned fragrances, ordered alphabetically by brand and name, each linking to its detail page.
- Purchase bookmarks: freeform label + URL links per fragrance, several allowed. Exact-URL duplicates are rejected.
- Optional 10ML lookup while adding: picking a match fills brand, name, accords, year, gender, family, key notes, the character blurb, and the 10ML link. No image comes back from that API, so none is stored.
- Collapsible "10ML info" panel on the list and detail pages showing the stored lookup data.
- Renaming a fragrance clears its 10ML reference copy so it never shows another fragrance's data.

## Tech Stack

- **Backend:** Go with the standard library only (`net/http`, `html/template`, `encoding/json`, `database/sql`).
- **Storage:** one SQLite file (cgo-free pure-Go driver) on a Railway Volume, behind a small `Store` interface. No ORM, no migration framework.
- **Frontend:** server-rendered HTML with Bootstrap 5.3 (CSS and its JS bundle) via CDN, built from Bootstrap components. No JavaScript framework, no build step.
- **Live code:** `app/` — the Go service. (The retired Node stack was removed from the repo — see [Remove legacy Node stack files from the repo · #78](https://github.com/slandath/fragTrack/issues/78). History survives in git and specs 01–08.)

## Run Locally

```sh
cd app
APP_SECRET=change-me DATA_PATH=./data/fragtrack.db go run .
```

Visit `http://localhost:3000/?key=change-me` once (the secret becomes a cookie). All routes except `GET /healthz` return 401 without it.

| Variable     | Required | Description                                                                                                                                                         |
| ------------ | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `APP_SECRET` | Yes      | Shared secret gating every non-health route.                                                                                                                        |
| `PORT`       | No       | Server port; default `3000`.                                                                                                                                        |
| `DATA_PATH`  | No       | SQLite file path; default `./data/fragtrack.db`. On Railway, mount the volume at the data directory (e.g. `/app/data`) and point `DATA_PATH` at the file inside it. |
| `BACKUP_DIR` | No       | Timestamped copies go here (default `<data dir>/backups`). An empty value still falls back to the default; backups cannot be disabled via the environment.          |

## Data

One SQLite file in WAL mode. Schema version lives in `meta(version)` (current: 4); a newer-version database refuses to start. Evolution is additive-only: new tables and nullable-or-defaulted columns under the startup script. The one exception is the version 1 to 2 migration, which drops the old price/timestamp/status columns and deletes duplicate links — back up the database before starting an app build that upgrades a version 1 database.

- Each backup checkpoints (`PRAGMA wal_checkpoint`) first, so the copy is self-contained. An uncheckpointed copy is not a backup.
- Restore: stop, copy back to `DATA_PATH`, start. Pull off Railway: `railway volume files download /backups ./backups`.

## Quality Gates

```sh
cd app
go build ./...
go vet ./...
gofmt -l .   # must report no files
go test ./...
```

GitHub Actions runs the same four jobs on every PR (see `.github/workflows/go.yml`). Branch protection requires all checks green. PR Environments give per-PR previews — check health plus one add/delete round-trip before merging.

## Deployment

One Railway service built from `app/Dockerfile`, with the SQLite file on a mounted volume at the data dir and `APP_SECRET` exported. The legacy Node/Postgres stack was sunset on 2026-12-07 after all fragrances and links were migrated into the Go database — see [Remove deployment of the old Node backend · #68](https://github.com/slandath/fragTrack/issues/68).
