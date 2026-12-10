# Spec 11 — Dark-Luxe Palette

## Status

Draft for owner approval (grilled 2026-12-10 before drafting). Palette-only: no component rework, no new routes, no data changes.

## Context

The app ships stock Bootstrap light styling. The owner wants a deliberate identity: dark luxe — gold on near-black — fitting a slow personal buying ritual.

## Palette (binding)

Single source of truth: `templates/theme.html`, a `<style>` block loaded after the CDN stylesheet. The CDN build bakes several derivations at compile time, so overriding `--bs-primary` alone is not enough — the block sets the full set:

- `--bs-primary: #c9a227`, `--bs-primary-rgb: 201, 162, 39` (gold; badges, focus rings, and anything reading the global key off these)
- `.btn-primary` full set: bg/border `#c9a227`, hover `#d4af37`, active `#e3c565`, text `#141414`, focus shadow `201, 162, 39`, disabled `#8a7226`. The compiled `.btn-primary` hardcodes its own `--bs-btn-*` literals, so the global key never reaches buttons — caught by screenshot 2026-12-10.
- `.btn-outline-primary` full set in gold with dark hover/active text, same reason.
- Links resolve through `--bs-link-color-rgb` / `--bs-link-hover-color-rgb` (`212, 175, 55` / `227, 197, 101`), not just `--bs-link-color` — both pairs are set.
- `--bs-body-bg: #101214` (near-black, darker than Bootstrap's default dark surface)
- `--bs-primary-bg-subtle: #2a2410`, `--bs-primary-text-emphasis: #e8cf7a` (alert/badge tint variants)

Fixed dark theme: `<html data-bs-theme="dark">` on every page, so all components use their dark variants. No light theme, no toggle.

## Scope (binding on implementation)

- New `templates/theme.html` partial with the variable block above; included in `list`, `detail`, and `add` heads.
- `data-bs-theme="dark"` on each page's `<html>` tag.
- No template restructures, no new components, no route or Store changes.
- Handler tests assert the theme contract: `data-bs-theme="dark"` present, `--bs-primary: #c9a227` present, no hardcoded hex colors outside the theme block.

## Out of scope

- Component upgrades (list groups, badges, alerts, nav-pills) — follow-up spec.
- Dark-mode toggle, light theme, custom fonts, Bootstrap JS bundle, Sass build.

## Acceptance

- [ ] `go build ./...`, `go vet ./...`, `gofmt -l .` clean, `go test ./...` green.
- [ ] Manual pass on the preview: wish list, Owned view, detail page (open and collapsed bookmarks), and add page all render dark with gold primary actions; gold buttons show dark text; links gold with a lighter hover.
- [ ] Owner visual sign-off before merge.
