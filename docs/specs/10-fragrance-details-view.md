# Spec 10 — Fragrance Details View (replaces buy mode)

## Status

Draft for owner approval. On approval, supersedes the buy-mode
sections of spec 09 (Approach/Data model read contract, API sketch
`GET /api/fragrances?owned=false` buy view, list/buy views).

## Context

Buy mode (`GET /buy`) lists every not-owned fragrance with its
links inline. As the list grows that page becomes a wall of links;
the owner navigates fragrance-by-fragrance. Each fragrance already
has its own page (`GET /fragrance/{id}`) carrying the edit form,
the 10ML reference panel, and its bookmarks.

## Goals

1. One fragrance, one detail page: 10ML reference info plus its
   e-commerce bookmarks, nothing else.
2. Bookmarks sit in a collapsible section. Superseded by #101 and the
   2026-12-30 owner amendment: it's the Bootstrap accordion on the
   detail page (Bookmarks plus the 10ML panel, driven by the official
   bundle), not a native `<details>`.
3. The wish list (`GET /`) is the not-owned overview: brand, name,
   size, link into each detail page. No per-row status — presence
   on the wish list means not owned.

## Scope (binding on implementation)

- Delete `GET /buy`, `buyPage`, `buyRow`/`buyData`, and
  `templates/buy.html`. `/buy` returns 404 afterwards.
- Wish list table: drop the Status column and the per-row `refinfo`
  Info column — reference info lives only on detail pages. Row link
  label changes from "Edit" to "Details" (target unchanged).
- `GET /` defaults to not-owned (`owned=false`); the existing
  `?owned=true` parameter keeps working for the full picture.
- Nav on every page becomes `Wish list · Owned · Add`, where Owned
  links to `/?owned=true`. The add form keeps its owned toggle.
- Detail page keeps the edit form including the owned toggle, the
  `refinfo` panel unchanged, and the add-link form. The bookmark
  rows move inside the Bookmarks item of the detail-page Bootstrap
  accordion, headed `Bookmarks (n)` (originally a `<details>`; see
  Goal 2).
- After fragrance create or edit, redirect to that fragrance's
  detail page (so a just-saved row is always visible, including
  one that just left the wish list). Link add/remove redirects
  stay on the detail page.
- Tests: rewrite the buy-view handler tests as detail-page
  equivalents, including an assertion that bookmarks render inside
  the collapsed component; middleware coverage uses another gated
  path instead of `/buy`.

## Grill record (2026-12-07)

- Wish-list membership defaults to not-owned; `?owned=true` covers
  the rest. Showing owned rows without a Status column would have
  contradicted the list's own name.
- Owned toggle stays on the add form; the Owned nav link plus
  detail-page landing keep just-added owned rows reachable.
- Per-row Info column goes: duplicating the 10ML panel on the
  overview defeats the purpose of the change.

## Out of scope

- Owned semantics and the `Store` interface are unchanged.
- No new fields and no new routes. Bootstrap's own bundle is allowed,
  and no JavaScript where CSS or a Bootstrap component would do (amended
  2026-12-30; see spec 09 Frontend).

## Acceptance

- [ ] `go build ./...`, `go vet ./...`, `gofmt -l .` clean,
      `go test ./...` green.
- [ ] Manual pass: wish list shows brand/name/size with no Status
      and no Info columns; every row opens its detail page; `Owned`
      nav shows the owned rows.
- [ ] Manual pass: detail page shows the 10ML panel and a collapsed
      Bookmarks section; expanding shows each link; add and remove
      of one link round-trips.
- [ ] Manual pass: `GET /buy` returns 404; owned toggle on the
      detail edit form still works.
