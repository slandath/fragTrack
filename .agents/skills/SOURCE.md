# Vendored Bootstrap skills: where they came from

`bootstrap-components/` and `bootstrap-forms/` are third-party reference skills, copied unmodified. They are background material: the `bootstrap-ui` skill sets this repo's rules and wins on any conflict.

- **Author:** `sjnims`, from the `bootstrap-expert` Claude Code plugin (Bootstrap 5.3.8, nine skills). Upstream was `https://github.com/sjnims/bootstrap-expert`, MIT-licensed according to its repository metadata. That repository no longer exists (404 as of 2026-12-30), so its LICENSE file couldn't be re-read.
- **Copied from:** the unmodified mirror in `Xceptance/posters-demo-store` at commit `03716034a8f46110d1b43406100fed59ebda3ea5`, path `.agents/skills/bootstrap-components/` and `.agents/skills/bootstrap-forms/`.
- **Retrieved:** 2026-12-30, owner-requested. The content was reviewed before vendoring: Bootstrap demo markup, no install steps or agent instructions beyond the skill text.
- **Why not the official skills:** the Bootstrap team's own skills (`twbs/bootstrap`, `skills/`) target Bootstrap 6 and cover authoring Bootstrap itself (Sass token maps, plugin TypeScript), not building pages with 5.3.

Notes for use:

- The example files load Bootstrap 5.3.8 from jsDelivr with `<script>`/`<link>` tags. Never copy those tags into this app. The layout already loads Bootstrap (see `bootstrap-ui`, "This project").
- Placeholder images point at `via.placeholder.com`. Don't ship those either.
- To refresh or drop these copies, replace or delete both folders together and update this file.
