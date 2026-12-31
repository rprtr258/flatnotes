# WildPaper

- Markdown files are the source of truth. Preserve edits made outside the app and keep indexes and caches rebuildable.
- Keep Markdown rendering consistent with how search, queries and diagnostics interpret the same syntax.
- Whenever you add or change a Markdown rendering feature, update `.meta/CHEATSHEET` in the same change with an example users can try.
- Run `make ci` to typecheck, lint and test the project.
