---
name: resume-builder
description: Create, tailor and check resumes and cover letters stored by the Resume Builder app (dustinmichels/resume-builder) — plain files in ~/resume-builder/<Name>/resume.json (JSON) and cover-letters/*.md (Markdown), rendered with Typst. Use whenever the user wants to write or tailor a resume or CV for a job posting, draft a cover letter, check what applicant tracking systems read from their resume, export PDF/Word/Markdown, or save a "sent to X" version — even if they don't name the app.
---

# Resume Builder

The app keeps every resume as a folder of plain JSON in the user's data folder, and a local Go server renders them
with Typst, extracts the PDF text layer (what ATS parsers see) and runs readability checks. Work through that server
when you can: it validates every write, takes the same lock as the editor, and gives you the render-and-check loop.
Edit the files directly only when the server can't run.

## Find the data and the server

- Data folder: `dataDir` in `~/Library/Application Support/resume-builder/config.json` (macOS; `<user config dir>/resume-builder/config.json` elsewhere). Default `~/resume-builder/`.
- Server: `curl -s 127.0.0.1:8787/api/settings`. If nothing answers, start one headless:
  - release binary: `resume-builder -open=false`
  - from the repo checkout: `go run ./server -open=false` (run in the repo root; needs `typst`, from `mise install`)
  - The Mac app does **not** listen on a port; it can't serve this API.
- `pdftotext`/`pdfinfo` (Poppler) power the text-layer and tag checks; without them those checks come back as warnings saying so.

## Editing while the editor is open

The editor checks the open resume's files every couple of seconds and loads changes made on disk. If the user also has
unsaved edits to the same file, it asks them which version to keep (keeping theirs saves your version in Versions
first). Write each file whole, in one go, and tell the user what you changed so they can look before editing further.

## Layout

```
<dataDir>/
  profile.json                   Profile page, one for all resumes: contact details and standard application answers
                                 (dateOfBirth, work authorization, sponsorship, startDate, relocation, travel, vaccinated, driversLicense,
                                 gender, race, veteran and disability status, skills as a list of strings sorted
                                 alphabetically, notes in Markdown: text for "anything else?" boxes plus reminders), never
                                 printed. Read it before filling in a form; update it with GET/PUT /api/profile.
  references.json                References page, one for all resumes: {"references": [{name, position, organization
                                 (where they know the user from, free text), relationship (how), companyWebsite, email,
                                 phone, address, city, region, postalCode, country, canContact}]}. GET/PUT /api/references.
  transcripts/<name>.pdf         Transcripts page, one for all resumes: transcripts and other PDFs for applications
  <Resume name>/                 folder name = resume id = name shown in the editor
    resume.json
    resume.md                    Markdown export, written by sync
    starred                      empty marker: starred in the editor, listed first
    applied                      date applied (YYYY-MM-DD); no file = still open. Set it when the user applies
    out/resume.docx, .pdf        Word and PDF exports, written by sync
    cover-letters/<name>.md      Markdown with YAML front matter
    cover-letters/out/<name>.docx, .pdf   the letter's Word and PDF exports
    versions/<YYYYMMDD-HHMMSS Label>/   frozen snapshot: resume.json, cover-letters/, exports
  .trash/                        deleted resumes
```

## Workflow: tailor for a job

1. **Read** the base resume (`GET /api/resumes`, then `GET /api/resumes/{id}`) and the job posting.
2. **Copy, don't overwrite.** `POST /api/resumes {"name":"Acme – Data Analyst","from":"Main Resume"}` copies the
   resume with its letters (the profile and references are shared, not copied). Edit the copy. (Or, if the user keeps one resume and versions it, save a
   version first — see step 6.)
3. **Edit** with `PUT /api/resumes/{id}` and the whole document. Keep every existing `id`. Prefer `hidden: true`
   over deleting a section or entry that doesn't fit this job — it stays
   available for the next one.
4. **Render and check** with `POST /api/preview` (body: the resume JSON). Read:
   - `text` — the PDF text layer, what parsers read. Make sure the name, contacts, titles, employers and dates come
     through in order.
   - `checks` — `{group, level, title, detail}`; fix every `error` and `warn`, or tell the user why not.
   - `pages` length — page count. The resume must be no more than 2 pages; trim or hide content until it fits.
   - `warnings` — Typst warnings.
     A `422` with `{"error": …}` is a Typst compile error, usually from the content.
5. **Cover letter.** `POST /api/resumes/{id}/letters {"name":"Acme","letter":{…}}` or `{"name":…,"from":"<existing letter>"}`;
   update with `PUT /api/resumes/{id}/letters/{lid}`. Preview with `POST /api/letter/preview` and body
   `{"basics": <resume basics>, "style": <resume style>, "letter": <letter>}`; it must be no more than 1 page.
6. **Export / snapshot.** `POST /api/resumes/{id}/sync` writes `resume.md` beside every resume and `.docx/.pdf` into the
   `out/` folder beside every resume and letter (`out/resume.pdf`, `cover-letters/out/<name>.pdf`)
   (response `{written, failed}`). When the user sends an application, `POST /api/resumes/{id}/versions {"label":"Sent to Acme"}`
   freezes the resume and its letters, with exports (not the shared profile and references).
7. **Review before uploading.** You're encouraged to open a copy of the exported PDFs for the user to review
   (`open "<dataDir>/<id>/out/resume.pdf"` and `cover-letters/out/<name>.pdf`, which open in Preview on macOS) before attaching
   them to an application or email.

All endpoints, base `http://127.0.0.1:8787`; ids are URL-encoded folder/file names (spaces → `%20`):

| Method & path                                                                | Body → response                                                       |
| ---------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| `GET /api/resumes`                                                           | → `[{id, modified, starred?, applied?}]`: starred, open, applied      |
| `PUT / DELETE /api/resumes/{id}/star`                                        | star / unstar                                                         |
| `PUT / DELETE /api/resumes/{id}/applied`                                     | `{date?}` (YYYY-MM-DD, default today) → applied / back to open        |
| `POST /api/resumes`                                                          | `{name, from?, version?, doc?}` (`doc` imports a resume) → `201 {id}` |
| `GET / PUT /api/resumes/{id}`                                                | resume JSON                                                           |
| `PATCH /api/resumes/{id}` (and `…/letters/{lid}`)                            | `{name}` → rename                                                     |
| `DELETE /api/resumes/{id}`                                                   | moves to `.trash`                                                     |
| `GET / PUT /api/profile`, `/api/references`                                  | profile.json, references.json                                         |
| `GET / POST /api/transcripts` (`?name=`, PDF body), `GET / DELETE …/{id}`    | transcripts → `{id}`                                                  |
| `GET / POST /api/resumes/{id}/letters`, `GET / PUT / DELETE …/letters/{lid}` | letters                                                               |
| `GET / POST /api/resumes/{id}/versions`                                      | `{label}` → version                                                   |
| `POST /api/resumes/{id}/versions/{vid}/restore`                              | saves current state first                                             |
| `POST /api/resumes/{id}/sync`                                                | → `{written, failed}`                                                 |
| `POST /api/preview`, `/api/letter/preview`                                   | doc → `{pages, text, checks, warnings, markdown, …}`                  |
| `POST /api/pdf`, `/api/docx`, `/api/md` (and `/api/letter/…`)                | doc → file bytes (use `-o`)                                           |
| `POST /api/links`, `/api/letter/links`                                       | doc → link checks (slow; requests each URL)                           |
| `GET /api/templates`                                                         | template ids and features                                             |

## Resume JSON

```json
{
  "basics": {
    "name": "Maya Okafor",
    "headline": ["Transit data analyst", "Portland, OR"],
    "contacts": [{ "id": "c-1", "text": "maya@example.com", "url": "mailto:maya@example.com" }]
  },
  "sections": [
    {
      "id": "s-1",
      "kind": "text",
      "title": "Profile",
      "paragraphs": ["Planner who turns **ridership data** into better service."]
    },
    {
      "id": "s-2",
      "kind": "entries",
      "title": "Experience",
      "uppercaseTitles": true,
      "items": [
        {
          "id": "e-1",
          "type": "entry",
          "title": "Senior Service Planner",
          "date": "Mar 2023 – Present",
          "subtitle": "*Rose City Transit*",
          "location": "Portland, OR",
          "bullets": ["Redesigned 14 bus routes around a frequent grid"]
        },
        { "id": "l-1", "type": "label", "text": "Earlier:" }
      ]
    },
    {
      "id": "s-3",
      "kind": "columns",
      "title": "Skills",
      "variant": "table",
      "columns": [{ "id": "k-1", "title": "Data", "lines": ["Python, SQL"] }]
    }
  ],
  "style": {
    "template": "",
    "accent": "#7a1a4a",
    "font": "Helvetica",
    "fontSize": 10,
    "margin": 0.6,
    "leader": "dotted",
    "bullet": "diamonds",
    "paragraphMarker": "chevron"
  }
}
```

- `basics`, `sections` and `style` are required; the server rejects a document missing any of them.
- Section kinds: `text` (`paragraphs`), `entries` (`items` of entries and labels), `columns` (`variant` `table` = one
  heading over columns, `sections` = side-by-side sections; optional `width` 0–1).
- `hidden: true` on a section, entry, label or column keeps it in the file but off the page and out of exports.
- New ids: any string unique within the document; follow the existing pattern (`e-…`, `s-…`).
- `style.template`: `""` is Classic, `"classic-bike"` is Classic with a bike in the page background; local templates
  may add more (`GET /api/templates` lists them). Template-specific fields (`icons`, `legend`,
  `compact`, `brackets`) only matter in templates whose `features` (from `/api/templates`) list them — leave them
  alone unless asked.
- `style.plainLinks: true` prints `[label](url)` links as their plain label in the PDFs (the URL stays in the file and
  the Word/Markdown exports); contacts stay clickable.
- The full schema, with every optional field, is `web/src/types.ts` in the app's repository.

**Inline markup** — paragraphs, subtitles, bullets, labels, column lines (and letter paragraphs, bullets, header
lines): `**bold**`, `*italic*`, `***bold italic***`, `[label](https://…)`. Everything else is literal, so `#`, `$`
and `@` are safe. Names, dates, titles and locations are plain text.

**Dates**: the date checks expect entries newest first and read ranges like `Mar 2023 – Present`; keep the format the
resume already uses.

## Cover letters

The API sends and takes a letter as JSON:

```json
{
  "title": "Cover letter",
  "header": ["Portland, OR"],
  "greeting": "Dear Hiring Committee,",
  "blocks": [
    { "id": "b-1", "kind": "paragraph", "text": "I am writing to apply…" },
    { "id": "b-2", "kind": "heading", "text": "What I would bring" },
    { "id": "b-3", "kind": "bullets", "items": ["Community engagement in four languages"] }
  ],
  "closing": "Sincerely,",
  "style": { "font": "Libertinus Serif", "fontSize": 11 }
}
```

On disk, `cover-letters/<name>.md` holds the same letter as Markdown: everything but the blocks in YAML front matter,
then the blocks — paragraphs separated by blank lines, `## ` subheadings, `- ` bullets (block ids aren't saved):

```markdown
---
title: Cover letter
header:
  - Portland, OR
greeting: Dear Hiring Committee,
closing: Sincerely,
style:
  font: Libertinus Serif
  fontSize: 11
---

I am writing to apply…

## What I would bring

- Community engagement in four languages
```

A paragraph line that would read as Markdown structure (`#`, `- `, `1. `, `>`) starts with a `\`.

The name at the top, accent color and margin come from the resume; the letter template matches the resume's template.
Copying an existing letter (`from`) keeps the user's established header, greeting and style.

## Writing content

- Only use facts from the user's resume, their profile (`profile.json`, whose notes list projects and context beyond
  the resume), their references (`references.json`), or what they tell you. Tailoring means choosing, ordering,
  rewording and emphasizing — never inventing employers, titles, dates, numbers or skills. Ask when a posting wants
  something the resume doesn't show.
- Mirror the posting's terms where they truthfully describe the user's work; parsers and recruiters match on them.
- Show the user what changed (sections hidden, bullets reworded, letter draft) and the check results, so they can
  review in the editor before sending.

## Without the server

Edit `resume.json` (pretty-printed JSON, two-space indent) / `cover-letters/*.md` directly, keeping the shapes above
and write each file whole. You can't render or check this way; tell the user to open the resume in the
app to see the result, and use **Sync files** there for exports.
