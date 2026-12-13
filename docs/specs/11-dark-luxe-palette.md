# Spec 11 — Dark-Luxe Palette

## Status

Draft for owner approval (grilled 2026-12-10 before drafting). Palette plus two minimal theme-driven touches (Owned badge, accordion-style collapsibles): no new routes, no data changes.

## Context

The app ships stock Bootstrap light styling. The owner wants a deliberate identity: dark luxe — gold on near-black — fitting a slow personal buying ritual.

## Palette (binding)

Single source of truth: `templates/theme.html`, a `<style>` block loaded after the CDN stylesheet. The CDN build bakes several derivations at compile time, so overriding `--bs-primary` alone is not enough — the block sets the full set:

- `--bs-primary: #a07d2c`, `--bs-primary-rgb: 160, 125, 44` (bronze; badges, focus rings, and anything reading the global key off these)
- `.btn-primary` full set: bg/border `#a07d2c`, hover `#b8923f`, active `#c9a45c`, text `#f4ede0` (cream — bronze is too dark for dark text), focus shadow `160, 125, 44`, disabled `#6e5620`. The compiled `.btn-primary` hardcodes its own `--bs-btn-*` literals, so the global key never reaches buttons — caught by screenshot 2026-12-10.
- `.btn-outline-primary` full set in bronze with cream hover/active text, same reason.
- Links resolve through `--bs-link-color-rgb` / `--bs-link-hover-color-rgb` (`184, 146, 63` / `201, 164, 92`), not just `--bs-link-color` — both pairs are set.
- `--bs-body-bg: #101214` (near-black, darker than Bootstrap's default dark surface)
- `--bs-primary-bg-subtle: #241e10`, `--bs-primary-text-emphasis: #ddc084` (alert/badge tint variants)
- Accordion chevrons recolored by matching Bootstrap's own `[data-bs-theme="dark"] .accordion-button::after` selector (0-2-1 beats a `:root` override at 0-1-0) and winning on source order: bronze chevron collapsed, light-gold when open.
- Favicon: the navbar flacon as a `data:` SVG `rel="icon"` link in the shared theme partial, so it tracks the logo.
- Oxblood secondary for settled/kept state: `--frag-oxblood: #7a2e35` (+ `-rgb`, `-contrast #f3e4e6`), consumed only by `.badge-owned` (oxblood fill, cream text). Red stays strictly destructive.
- Real Bootstrap accordion on the detail page (single `fragranceAccordion`: open-by-default Bookmarks item, collapsed 10ML `refinfo` item, exclusive open via `data-bs-parent`), driven by the official bundle from the same CDN. Applied to both collapsibles so they match. (Owner decision 2026-12-11: real component over the CSS imitation; spec 09's no-JS rule amended accordingly.)

Fixed dark theme: `<html data-bs-theme="dark">` on every page, so all components use their dark variants. No light theme, no toggle.

## Scope (binding on implementation)

- New `templates/theme.html` partial with the variable block above; included in `list`, `detail`, and `add` heads.
- `data-bs-theme="dark"` on each page's `<html>` tag.
- No template restructures, no new components, no route or Store changes.
- Handler tests assert the theme contract: `data-bs-theme="dark"` present, bronze key plus the per-component literals (`--bs-btn-bg`, link `-rgb` pairs) present, oxblood badge CSS present, collapsible bookmarks present; no hardcoded hex colors outside the theme block. Owned badge renders on owned detail pages only.

## Out of scope

- Further component upgrades (list groups, alerts, nav-pills) — follow-up spec. The Owned badge is in scope as the oxblood carrier.
- Dark-mode toggle, light theme, custom fonts, hand-written application JavaScript, Sass build. (The Bootstrap bundle is in scope since the accordion decision: official CDN build only, used as the framework docs prescribe.)

## Acceptance

- [ ] `go build ./...`, `go vet ./...`, `gofmt -l .` clean, `go test ./...` green.
- [ ] Manual pass on the preview: wish list, Owned view, detail page (open and collapsed bookmarks), and add page all render dark with bronze primary actions; buttons show cream text; links bronze with a lighter hover; owned detail pages show the oxblood Owned badge.
- [ ] Owner visual sign-off before merge.
