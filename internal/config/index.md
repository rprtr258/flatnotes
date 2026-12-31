# Flatnotes guide

## Folders and index.md

Click the name of a folder such as Books in the tree to open Books/index.md.
The first visit creates an empty note if needed. The folder represents its index
in the tree. A root index.md is an ordinary note.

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

- [Edit CONFIG.md](/note/CONFIG)
- [Configuration schema](/note/.meta/docs/CONFIG)
- [Active settings](/note/.meta/CONFIG.resolved)
- [Query language and recipes](/note/.meta/docs/QUERY)
- [Check notes and attachments](/note/.meta/DOCTOR)

Only CONFIG.md is stored on disk. The .meta/ pages are read-only.
