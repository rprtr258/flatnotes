<p align="center">
  <img src="docs/logo.svg" width="300px"></img>
</p>

A self-hosted, database-less note-taking web app that utilises a flat folder of markdown files for storage.

## Contents

* [Design Principle](#design-principle)
* [Features](#features)
* [Getting Started](#getting-started)
  * [Using Docker](#using-docker)
  * [Using Docker Compose](#using-docker-compose)

## Design Principle
flatnotes is designed to be a distraction-free note-taking app that puts your note content first. This means:

* A clean and simple user interface.
* Quick access to a full-text search from anywhere in the app (keyboard shortcut "Ctrl+/").

Another key design principle is not to take your notes hostage. Your notes are just markdown files. There's no database, proprietary formatting, complicated folder structures or anything like that. You're free at any point to just move the files elsewhere and use another app.

Equally, the only thing flatnotes caches is the search index and that's incrementally synced on every search (and when flatnotes first starts). This means that you're free to add, edit & delete the markdown files outside of flatnotes even whilst flatnotes is running.

## Features
* Drop files onto a note to insert Markdown links at the drop position. PNG, JPEG, GIF, WebP and BMP images display inline. Files within the [upload limit](CONFIG.md#file-uploads) are stored in the shared `assets/` directory under `FLATNOTES_PATH`.
* Advanced search functionality.
* Note "tagging" functionality.
* Light/dark themes.
* Restful API.

## Getting Started
This build has no authentication. Anyone with access can upload files and read, edit and delete notes. Keep the service on a trusted network or restrict access through a reverse proxy. The notes directory is configured with `FLATNOTES_PATH` (default `/data`).

### Using Docker
```shell
mkdir -p data
docker run -d \
  -v "$(pwd)/data:/data" \
  -p "127.0.0.1:8080:8080" \
  ghcr.io/rprtr258/flatnotes:latest
```

### Using Docker Compose
Save [docker-compose.yaml](./docker-compose.yaml) in an empty directory and run

```shell
mkdir -p data
docker compose up -d
```

Both methods serve flatnotes at [http://localhost:8080](http://localhost:8080) and persist notes in `./data`. Use `docker compose down` to stop the Compose service.
