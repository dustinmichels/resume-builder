# Changelog

## 2026-12-23

- **Public releases** now package only Git-tracked sources, keeping personal templates and icons local.

- **Six new resume templates** in Style: Folio, Index, Studio, Signal, Ledger and Trail, ranging from compact serif
  layouts to a bold masthead and a career timeline.

- **Applied or open**: "Mark as applied" in the resume menu records the date in an `applied` file in the resume's
  folder; the menu lists starred resumes, then open ones, then applied ones (tagged), each newest first.

## 2026-12-22

- **Show in Finder after Download PDF** (Mac app): a toast offers to select the saved PDF in Finder.

## 2026-12-17

- **Star resumes** from the resume menu (☆ beside each one) to keep them at the top of the list; a star is an empty
  `starred` file in the resume's folder, kept on rename and not copied by Duplicate.
- **Profile is its own page**, opened from the toolbar and shared by every resume (`profile.json` in the data folder,
  started from the newest resume's `additional/contact.json`): fields in sections — Contact (now with
  pronouns), Work eligibility & availability, Voluntary self-identification (with the usual form wordings offered),
  Skills (sorted, clickable tags) — on the left, and on the right one Markdown field for additional information (a
  form's "anything else?" box) and notes.
- **Transcripts page**: add PDFs (button or drag and drop) to a `transcripts` folder in the data folder, shared by
  every resume, and preview them in the app; deleting moves them to `.trash`.
- **Links in text can be left out of the PDF**: a "Clickable in the PDF" box in the link dialog (and in Style) prints
  `[label](url)` links, such as a linked company name, as plain text while keeping the address in the file; contact
  links stay clickable. A link icon at the end of an entry's subtitle links the whole subtitle (e.g. to the company).
- **References page replaces the per-resume Supervisors tab**: one list shared by every resume (`references.json` in
  the data folder), each person with where and how you know them, contact details and a company website; cards
  collapse, and the list starts from the supervisors resumes kept before, merged one per name.
- **Links in Markdown fields open on click** (profile notes, cover letters), in a new tab or, in the Mac app, the
  default browser; ⌘/Ctrl-click opens a link while its address is shown for editing.
- **Keyboard shortcuts**: Ctrl+Tab / Ctrl+Shift+Tab cycle the sidebar tabs (in the Mac app; browsers keep these keys),
  and ⌘S / Ctrl+S saves now.
- **Search the Content tab**: a box at the top shows only the header, sections, entries and subheadings whose text
  contains the search, opened; a matching section heading shows everything in that section. Esc clears it.
- **Sync files writes Word and PDF copies into `out/` folders**: the resume's in `out/`, its letters' in
  `cover-letters/out/`, and the same inside each version; `resume.md` stays beside `resume.json`.
- **Personal templates can stay out of the repository**: a template registers itself from its own Go file, with its
  gallery presets and Word export, so it lives only in your local copy.

## 2026-12-15

- **Cover letter bodies are edited as Markdown** in one text editor (paragraphs, `## ` subheadings, `- ` bullets,
  bold, italic, links) instead of a list of paragraph, subheading and bullet cards. A toolbar sets the formatting, and
  the marks and link addresses stay hidden except around the cursor.
- **Classic Bike template**: the Classic layout with a faint vintage road bike in the page background, top right, as tall as the header.
- The Classic resume and cover letter widen word spaces narrower than 0.25em, so text in Source Sans 3 no longer reads
  as run-together words to parsers; in the letter this covers the name, header lines and headings too.
- **Edits made in another app show up in the editor**: the open resume, its letter, contact and supervisor files are
  checked every couple of seconds, so an agent or text editor changing them no longer gets overwritten by the next
  autosave. With unsaved edits to the same file, the editor asks which version to keep.
- Saves are flushed to disk before they replace the file, so a crash or power loss can't leave an empty `resume.json`,
  and a file keeps its permissions when saved.
- **The resume menu has a search box**: type to filter resumes; Enter opens the first match, or creates a resume
  with the typed name when none matches.
- `mise run install:testing` installs a checkout as "Resume Testing.app", which runs beside the installed app.
