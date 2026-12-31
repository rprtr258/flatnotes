# Queries

A query turns part of a note into a live view of your workspace. A reading list can show every note tagged `#book`, for example. Adding the tag to another note brings it into the list automatically.

```query
from notes
where tags like "book"
sort modified desc
```

The example above is a complete Markdown block. In an editable note, the result appears when the cursor leaves the block. Clicking the result text or moving the cursor into the block reveals the query for editing. Only the block is saved to disk, so the list never needs a manual rewrite.

## A task overview

A note called `TASKS.md` could collect open tasks from across the workspace, grouped by source note.

```query
from tasks
where not done
group by note
view tasks
```

Checking a box updates the original Markdown task. It then leaves this list because it no longer matches `where not done`. Without that line, the list includes completed tasks too.

## A tag index

In `TAGS.md`, this table shows which tags you use most and links to the notes behind each count. Both TASKS.md and TAGS.md are ordinary notes. Their names and the text around the queries are up to you.

```query
from tags
sort count desc
select name, count, notes
view table
```

## Projects with custom fields

A note can carry extra data in YAML frontmatter at the very top of the file.

```markdown
---
status: active
owner: Sam
---

#project
```

These fields are available under `meta`. The built-in title still comes from the file path. This query shows the ten most recently edited active projects.

```query
from notes
where tags like ".*project.*" and meta.status = "active"
sort modified desc
limit 10
select title, meta.owner, modified
```

## Backlinks

`current` refers to the note containing the query. The same block can show different incoming links in each note.

```query
from links
where kind = "note" and target = current.title
select note, line, text
```

## How a query works

Only `from` is required. The optional clauses follow this order. Spaces and line breaks are interchangeable.

```text
from source
where expression
sort field asc|desc
limit number
group by field
select field, field
view list|table|tasks|count
```

- **where** filters rows. Comparisons include `=`, `!=`, `<`, `<=`, `>`, `>=` and `like`. Conditions can use parentheses, `not`, `and` and `or`, in that order of precedence.
- **like** matches a whole string against a double-quoted Go regular expression. For an array, any matching string is enough. `"project"` matches the exact tag, while `".*project.*"` also matches `project2026`. Matching is case-sensitive by default.
- **sort** defaults to ascending order. Missing values come last. **limit** caps the total rows before **group by** divides them into sections.
- **select** chooses the visible columns and defaults to a table. Without a selection, notes appear as links, tasks as checkboxes and other sources as tables.
- **view count** shows the number of matches per group or overall. **view tasks** needs the original task rows without a `select` clause.

Values can be double-quoted strings, numbers, `true`, `false` or `null`. Missing frontmatter fields return `null`, so `meta.rating != null` finds notes with a rating. Keys with punctuation use brackets, as in `meta["book-rating"]`.

A query error leaves the note editable. [Doctor](/note/.meta/DOCTOR) checks saved queries for syntax and type errors when you open the report.

## Sources and fields

A `NoteID` is a title such as `Books/Dune`. A `Path` includes the extension, as in `Books/Dune.md`. A `Datetime` is a UTC timestamp in RFC 3339 format. Line and column numbers start at 1.

### `notes`

Physical Markdown files, including CONFIG.md. Virtual pages are excluded. The meta object holds YAML frontmatter or an empty object. Creation time can be unknown.

| Field | Type |
| --- | --- |
| `title` | `NoteID` |
| `path` | `Path` |
| `modified` | `Datetime` |
| `created` | `Datetime \| null` |
| `tags` | `string[]` |
| `meta` | `Meta` |

### `tasks`

One row per checkbox. Task tags come from the task text itself.

| Field | Type |
| --- | --- |
| `note` | `NoteID` |
| `line` | `number` |
| `text` | `string` |
| `done` | `boolean` |
| `tags` | `string[]` |

### `links`

One row per link or image. The target excludes the fragment. A null value for broken means the link has not been verified.

| Field | Type |
| --- | --- |
| `note` | `NoteID` |
| `line` | `number` |
| `text` | `string` |
| `raw` | `string` |
| `kind` | `"note" \| "file" \| "external" \| "system"` |
| `target` | `string` |
| `fragment` | `string \| null` |
| `image` | `boolean` |
| `broken` | `boolean \| null` |

### `files`

Local attachments. Size is in bytes and references counts links and embedded images.

| Field | Type |
| --- | --- |
| `path` | `Path` |
| `size` | `number` |
| `mime` | `string \| null` |
| `modified` | `Datetime` |
| `references` | `number` |

### `tags`

Tag names omit the leading #. Count is the number of distinct notes using the tag.

| Field | Type |
| --- | --- |
| `name` | `string` |
| `count` | `number` |
| `notes` | `NoteID[]` |

### `diagnostics`

Findings from the same local checks as [Doctor](/note/.meta/DOCTOR), collected when the query runs.

| Field | Type |
| --- | --- |
| `severity` | `"error" \| "warning" \| "info"` |
| `rule` | `string` |
| `path` | `Path` |
| `line` | `number \| null` |
| `column` | `number \| null` |
| `message` | `string` |
| `target` | `string \| null` |
