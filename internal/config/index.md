# WildPaper guide

## Folders and index.md

A folder such as Books opens its own Books/index.md. An outline icon means
the note is still a blank draft. The first nonblank edit creates the file and
fills the icon. Clearing the note removes the file. A root index.md is an
ordinary note.

Add an introduction, a relative link such as `[Dune](Dune.md)`, and this block
to Books/index.md to list the other notes in Books and its subfolders.

```query
from notes
where path like "Books/.*" and title != current.title
sort title
```

## Search and attachments

Use Ctrl+/ to search. Add hashtags such as #project to your notes.
Drag a file into the editor to store it under assets/ and insert its link.
Manual links are relative to the note, e.g. `![Map](../assets/map.png)` inside Books.

## System

- [Editable cheatsheet](/note/.meta/CHEATSHEET)
- [Edit CONFIG.md](/note/CONFIG)
- [Configuration schema](/note/.meta/docs/CONFIG)
- [Active settings](/note/.meta/CONFIG.resolved)
- [Query language and recipes](/note/.meta/docs/QUERY)
- [Browse tags](/note/.meta/TAGS)
- [Check notes and attachments](/note/.meta/DOCTOR)

Only CONFIG.md is stored on disk. The .meta/ pages are read-only except for CHEATSHEET, which resets when reopened.
