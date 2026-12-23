# Architecture

| Part          | Where       | Built with                                                                                   |
| ------------- | ----------- | -------------------------------------------------------------------------------------------- |
| **Editor**    | `web/`      | Vue 3 + Vite, run with Bun. Forms, drag-and-drop, click-to-edit on the preview, rich text     |
| **Server**    | `server/`   | Go, standard library only (the Mac app adds [Wails](https://v3.wails.io))                    |
| **Templates** | `template/` | [Typst](https://typst.app). Re-read on every render                                           |
| **Data**      | your folder | One folder per resume, plain JSON ([Your files](/guide/files))                               |

The server stores resumes, versions and cover letters, renders them with Typst, extracts the PDF text layer with
`pdftotext`, reads the PDF's tags with `pdfinfo -struct-text`, runs the readability checks, and writes the Word and
Markdown exports.

## A render

Every edit in the editor posts the document to `POST /api/preview` (or `/api/letter/preview`) a moment after you stop
typing:

1. `server/render.go` writes the template, `data.json` (the full document) and `resume.json` (content only, for the
   PDF attachment) into a temp folder and runs `typst compile`.
2. `typst eval 'query(<field>)'` reads the positions of the invisible field markers, so the editor knows which box on
   the page is which value.
3. `pdftotext` extracts the text layer, in reading order and layout, and `pdfinfo -url` lists the PDF's links.
4. `server/checks.go` and `server/links.go` compare the text layer and links with the document.
5. The response carries the page image URLs (`GET /api/pages/<hash>.svg`, named by content so an unchanged page isn't
   loaded again), the text, the checks, the Markdown export and the field boxes.

Two kinds of checks run separately so they never hold up a render: screen-reader checks (`POST /api/a11y`), because
`pdfinfo -struct-text` takes about a second, and link checks (`POST /api/links`), because a website may be slow.

## Server files

| File                          | Does                                                                         |
| ----------------------------- | ---------------------------------------------------------------------------- |
| `main.go`                     | Flags, routes, preview and PDF handlers                                      |
| `store.go`                    | Data folder, resumes, versions, side files, trash                            |
| `letters.go`                  | Cover letters                                                                |
| `transcripts.go`              | Transcripts (PDFs)                                                           |
| `render.go`                   | Running Typst                                                                |
| `fields.go`                   | Field markers → click-to-edit boxes                                           |
| `checks.go`, `a11y.go`, `dates.go`, `links.go` | The readability checks                                      |
| `docx.go`, `letter_export.go`                   | Word export                                                |
| `markdown.go`, `rich.go`      | Markdown export, inline formatting                                           |
| `sync.go`                     | Sync files                                                                   |
| `templates.go`                | Template registry and icon sets                                              |
| `desktop.go`, `desktop_update.go`, `shell.go` | Mac app window, updater, native dialogs                       |
| `bundle.go`, `bundle_release.go` (and `/bundle.go`) | Templates and editor: from the repo, or embedded in release builds |
| `release.go`                  | Looks for a newer GitHub release                                             |

## API

| Route                                                        | For                                     |
| ------------------------------------------------------------ | --------------------------------------- |
| `GET`/`PUT /api/settings`                                    | Data folder                             |
| `GET`/`POST /api/resumes`, `GET`/`PUT`/`PATCH`/`DELETE /api/resumes/{id}` | Resumes                    |
| `PUT`/`DELETE /api/resumes/{id}/star`                        | Star, unstar                            |
| `PUT`/`DELETE /api/resumes/{id}/applied`                     | Mark applied (`{date?}`), open          |
| `/api/resumes/{id}/versions[/{vid}[/restore]]`               | Versions                                |
| `/api/resumes/{id}/letters[/{lid}]`                          | Cover letters                           |
| `GET`/`PUT /api/profile`                                     | The Profile page (`profile.json`)       |
| `GET`/`PUT /api/references`                                  | The References page (`references.json`) |
| `GET`/`POST /api/transcripts`, `GET`/`DELETE /api/transcripts/{id}` | The Transcripts page (PDFs)      |
| `POST /api/resumes/{id}/sync`, `/reveal`                     | Sync files, open folder                 |
| `GET /api/templates`                                         | Templates and their icon sets           |
| `POST /api/preview`, `/a11y`, `/links`, `/pdf`, `/docx`, `/md`        | Resume render, checks and exports       |
| `POST /api/letter/preview`, `/a11y`, `/links`, `/pdf`, `/docx`, `/md` | Letter render, checks and exports       |
| `GET /api/pages/{hash}.svg`                                  | Preview page images                     |
| `POST /api/open`, `/choose-folder`, `/save`                  | Desktop app only: native shell          |

## Build tags

| Tag          | Adds                                                                          |
| ------------ | ----------------------------------------------------------------------------- |
| `release`    | Embeds `template/` and `web/dist/` (`bundle.go`), puts its own folder first on `PATH` for the bundled Typst |
| `desktop`    | The Wails window and native dialogs (needs CGO)                               |
| `production` | Wails production mode                                                         |
