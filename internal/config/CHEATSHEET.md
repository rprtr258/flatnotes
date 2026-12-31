# WildPaper cheatsheet

**Try editing this page.** Tick a box, change a formula or add a heading. Leaving or reloading restores the original. Copy anything you want to keep into a regular note. Uploads and live queries are disabled here.

## Find your way

- `Ctrl+K` opens files by name, including system pages. `Ctrl+/` searches note text. Use `↑` and `↓` to choose a result, Enter to open it and Esc to dismiss.
- Search for `*` to list all notes or combine text and tags like `launch #project`. Order by score, title or last modified. Home shows recent notes unless configured otherwise.
- Expand folders with the arrows. Drag the explorer edge to resize it or focus the divider and press `←` or `→`. Esc closes mobile side panels.
- Open note information to browse properties, tags, YAML fields, the table of contents and backlinks. Select a heading to jump there.

## Create, move and delete

Choose New note and enter a path like `Books/Dune`. Press Enter to write. Regular notes save automatically. Edit the title to rename or move a note. Delete asks for confirmation. Use Undo in the notification to restore it.

Click a folder name to edit its index. Writing in a blank index creates `Books/index.md` and fills the folder icon. Clearing it removes just the index file. A root `index.md` behaves like any other note.

## Markdown playground

Move the cursor into **bold**, *italic*, ~~struck text~~ or `inline code` to see the markup. Use one to six leading hashes for headings.

> Start a quotation with `>`. Separate paragraphs with a blank line.

1. Start a numbered list with `1.` or a bullet with `-`.
2. Indent a child item with spaces.
   - Nest a bullet like this.

- [ ] Click this checkbox to try a task.
- [x] Type `- [x]` for a completed task. Todos groups saved tasks by note and can hide completed items.

| Feature | Syntax |
| --- | --- |
| Table | Separate cells with pipes and underline the header with dashes. |
| Divider | Put three dashes on their own line after a blank line. |

Wrap code in triple backticks with a language name for highlighting.

```js
const area = radius => Math.PI * radius ** 2;
```

Try inline math $A = \pi r^2$ or a display equation with double dollars.

$$
\int_0^1 x^2\,dx = \frac{1}{3}
$$

- `Ctrl+F` opens find and replace. `Ctrl+G` or `F3` finds the next match. Add Shift for the previous one. Esc closes search.
- `Ctrl+Alt+G` jumps to a line. `Ctrl+D` selects the next occurrence and `Ctrl+Shift+L` selects matching occurrences.
- `Ctrl+Z` undoes edits and `Ctrl+Shift+Z` redoes them. `Alt+/` toggles comments in supported languages. `Ctrl+Space` requests completions.
- `Alt+↑` or `Alt+↓` moves lines. Add Shift to duplicate them. `Ctrl+Shift+K` deletes a line. `Ctrl+[` and `Ctrl+]` adjust indentation.

## Links and files

- Jump here with [[#Links and files]]. Link to another heading with `[[Books/Dune#Characters]]` or use `[Cast](Books/Dune.md#Characters)`.
- Both link styles resolve from the current folder. Try `[[Sibling]]`, `[[Subfolder/Note]]`, `[[../Parent]]` or `[[/Books/Dune]]` from the root.
- Link to the web with `[Example](https://example.com)` or `[[https://example.com]]`. Use `/note/Books/Dune#L12` in a browser to open a specific line.
- Drop files onto a regular note to upload to the shared assets folder and insert links at the drop point. PNG, JPEG, GIF, WebP and BMP display inline. From Books, write `![Map](../assets/map.png)` or `[PDF](../assets/guide.pdf)`.

## Tags and properties

Write #project in prose or put YAML between delimiters at the very start of a note. Press ↑ at the beginning of the body to reveal hidden frontmatter. Follow a tag in the inspector or browse [all tags](/note/.meta/TAGS).

```yaml
---
tags: [project, reading]
status: active
owner: Sam
---
```

## Live queries

Copy this block into a regular note and move the cursor outside it. Click a result's text to edit the query. Checking a task in the results changes its source note.

```query
from tasks
where not done
group by note
view tasks
```

Choose notes, tasks, tags, links, files or diagnostics. Only from is required. Use clauses in this order to build a view.

```query
from notes
where meta.status = "active" and tags like "project"
sort modified desc
limit 10
group by meta.owner
select title, modified
view table
```

Use comparisons, parentheses, not, and, or and whole-string regular expressions with like. Try `from links where target = current.title` for backlinks. Views include list, table, tasks and count. See [fields and recipes](/note/.meta/docs/QUERY).

## Settings and checks

Switch light and dark themes from the interface. For notebook defaults, edit [CONFIG](/note/CONFIG). Later YAML config blocks override earlier ones. Valid changes autosave or use `Ctrl/Cmd+S`. Underlined errors leave the last valid settings active.

```yaml config
ui:
  theme: auto
  home: Books/index
editor:
  lineNumbers: true
doctor:
  ignore:
    - rule: missing-file
      path: Archive/**
```

See the [schema](/note/.meta/docs/CONFIG) and [active values](/note/.meta/CONFIG.resolved) with links to their sources. Open [Doctor](/note/.meta/DOCTOR) to locate broken links, unused attachments, malformed metadata and query errors. Manual external checks contact linked sites and require both `doctor.externalLinks: true` and server variable `WILDPAPER_ALLOW_EXTERNAL_CHECKS=1`.

## Files, API and command line

WildPaper watches ordinary Markdown files. Edit them outside the app too. Keep .meta/ reserved for virtual pages. The REST API supports notes, search, uploads, queries and diagnostics. Keep the unauthenticated service private.

```sh
wildpaper --dir ./data
wildpaper query 'from notes sort modified desc limit 5' --dir ./data --format json
wildpaper query 'from links where target = current.title' --dir ./data --note Books/Dune
wildpaper check --dir ./data
```

Add `--external` to check when external checks are enabled. See the [WildPaper guide](/note/.meta/docs/index) for more examples.
