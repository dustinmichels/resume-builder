# Changelog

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
