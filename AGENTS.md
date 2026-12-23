<!--GO STACK START-->

# fragTrack — Go single-user buy list

One Go process (`app/`, flat `package main`): stdlib `net/http` + `html/template`, SQLite file on a Railway Volume. No ORM, no migration framework, no frontend build step.

## Commands

- `cd app && go build ./... && go vet ./... && gofmt -l . && go test ./...`
- CI runs the same four jobs on every PR (`.github/workflows/go.yml`); all green before merge.
- Go docs are authoritative: https://pkg.go.dev/std and https://go.dev/doc/effective_go.

## Conventions

- All persistence goes through the `Store` interface behind hand-written SQL (`database/sql`, cgo-free driver). GORM and migration frameworks are excluded by decision, not oversight.
- Schema evolves additively only: idempotent `CREATE TABLE IF NOT EXISTS` + guarded `ALTER TABLE`, keyed to `meta(version)`. Anything non-additive ships as a named one-off file, never a startup rewrite.
- Money is integer minor units, never floats. Link validation (http/https, host required, no credentials, exact-URL dedupe) is enforced server-side; forms mirror it for UX only.
- Frontend is server-rendered templates + Bootstrap CDN. No JS bundle; the only async interaction is the compare-run event stream.
- `app/Dockerfile` builds from the repo root; mount the volume at the data dir and point `DATA_PATH` at the file inside it. The volume is persistence, not backup — only checkpointed copies (`PRAGMA wal_checkpoint` first) are trustworthy.

## Landmines

- Every route except `GET /healthz` needs the shared secret (`APP_SECRET`); URL `?key=` sets a cookie on first visit.
- The retired Node stack (`server/`, `client/`, Node configs) was removed from the repo (see #78) — history lives in git and specs 01–08.
- The Railway `BUILDING` state can stick after a failed buildkit push; check build logs before retriggering deploys.

## Agent Routing

- Coordinator plans, workers execute cheap: fan bulk/subagent work to the cheapest worker model at low effort, keep coordination on the stronger default model.
- Escalate only on complexity: multi-file, ambiguous spec, or failing tests go up one tier, then to the frontier model for architecture/hard debug.
- Never use the frontier model for renames, single-file edits, or triage.

## Specs

- Specs live in `docs/specs/<n>-<feature>.md`. `docs/specs/active.md` names the governing spec and is source of truth for scope and acceptance.
- Read `docs/specs/active.md` first. Implement exactly what it points to; on conflict, the active spec wins over chat and prior code.
- Scope changes require a spec edit plus user approval. No build starts without an active spec.

## Go MCP (official)

- Use the official gopls MCP server (gopls ≥ v0.20, experimental): `claude mcp add gopls -- gopls mcp`.
- Model instructions: `gopls mcp -instructions`. Docs: https://tip.golang.org/gopls/features/mcp.
- Prefer official gopls over community MCP wrappers; they shell out to the same engine with a larger trust surface.

<!--GO STACK END-->
