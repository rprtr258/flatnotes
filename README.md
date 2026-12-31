# WildPaper

<p align="center">
  <img src="docs/logo.svg" width="160" alt="WildPaper" />
</p>

A self-hosted, programmable notebook that stores notes as Markdown files in folders you control. No database required.

## Contents

* [Design Principle](#design-principle)
* [Features](#features)
* [Configuration and queries](#configuration-and-queries)
* [Getting Started](#getting-started)
  * [Using Docker](#using-docker)
  * [Using Docker Compose](#using-docker-compose)

## Design Principle
WildPaper is designed to be a distraction-free note-taking app that puts your note content first. This means:

* A clean and simple user interface.
* Quick access to a full-text search from anywhere in the app (keyboard shortcut "Ctrl+/").

Another key design principle is not to take your notes hostage. Your notes are just markdown files. There's no database, proprietary formatting, complicated folder structures or anything like that. You're free at any point to just move the files elsewhere and use another app.

WildPaper rebuilds its search index and parsed Markdown cache from your files. You can add, edit and delete Markdown files outside of WildPaper while it is running.

## Features
* Use `[[#Getting Started]]` to jump to a heading in this note or `[[Guide#Getting Started]]` to jump to it in `Guide.md`. Both `[[path]]` and `[label](path)` resolve paths from the current note’s folder. Use `/root/link` from the notebook root, `dir/link` for a subfolder, or `../link` for the parent folder. Both forms also accept web URLs such as `https://example.com`.
* Drop files onto a note to insert Markdown links at the drop position. PNG, JPEG, GIF, WebP and BMP images display inline. Files within the upload limit are stored in the shared `assets/` directory in the notes directory.
* Advanced search functionality.
* Note "tagging" functionality.
* Light/dark themes.
* Restful API.

## Configuration and queries

Try Markdown in [the cheatsheet](internal/config/CHEATSHEET.md) by opening `.meta/CHEATSHEET` in WildPaper. Edits reset when you leave or reload.

Open the `.meta` folder in the note tree or use Ctrl+K. The read-only guide
at `.meta/docs/index.md` covers folder indexes, links and attachments. WildPaper
reserves `.meta/` for virtual notes. Keep your own files outside this directory.

Edit `CONFIG.md` in the data directory to override defaults. Settings in later
blocks take precedence. Open `.meta/docs/CONFIG.md` for the schema and
`.meta/CONFIG.resolved.md` for active settings.

```yaml config
ui:
  theme: dark
editor:
  lineNumbers: true
```

Add a query block to any note to list open tasks. See the [query guide](internal/query/QUERY.md) for
field types, filters and examples.

```query
from tasks
where not done
group by note
```

Open `.meta/DOCTOR.md` to scan current files for broken links, unused attachments,
invalid queries and other issues. The same checks and queries run offline using
the application binary. The server and both commands accept `--dir PATH` and default to `/data`.

```sh
wildpaper --dir ./data
wildpaper query 'from notes where tags like ".*project.*"' --dir ./data --format json
wildpaper query 'from links where target = current.title' --dir ./data --note Books/Dune
wildpaper check --dir ./data
```

External HTTP(S) checks send requests to linked sites. To allow them, set
`WILDPAPER_ALLOW_EXTERNAL_CHECKS=1` in the process environment and add
`doctor: {externalLinks: true}` to a configuration block. Start a check manually
from DOCTOR or run `wildpaper check --external --dir ./data`.

## Getting Started
This build has no authentication. Anyone with access can upload files and read, edit and delete notes. Keep the service on a trusted network or restrict access through a reverse proxy.

### Using Docker
```shell
mkdir -p data
docker run -d \
  -v "$(pwd)/data:/data" \
  -p "127.0.0.1:8080:8080" \
  ghcr.io/rprtr258/wildpaper:latest
```

### Using Docker Compose
Save [docker-compose.yaml](./docker-compose.yaml) in an empty directory and run

```shell
mkdir -p data
docker compose up -d
```

Both methods serve WildPaper at [http://localhost:8080](http://localhost:8080) and persist notes in `./data`. Use `docker compose down` to stop the Compose service.
