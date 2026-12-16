# Changelog

## 2026-12-15

- **Edits made in another app show up in the editor**: the open resume, its letter, contact and supervisor files are
  checked every couple of seconds, so an agent or text editor changing them no longer gets overwritten by the next
  autosave. With unsaved edits to the same file, the editor asks which version to keep.
- Saves are flushed to disk before they replace the file, so a crash or power loss can't leave an empty `resume.json`,
  and a file keeps its permissions when saved.
