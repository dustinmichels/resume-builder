# Resume Builder

Resume and cover letter editor: Go server (`server/`), Vue editor (`web/`), Typst templates (`template/`), Wails 3 for
the Mac app. Resumes are plain JSON files in the user's data folder.

Code layout: `docs/developers/architecture.md`. File format: `docs/developers/content-format.md`.

- Use mise tasks: `mise run dev`, `test`, `check`, `fmt`.
- The inline markup pattern lives in `server/rich.go`, `web/src/rich.ts` and every `template/*.typ` (`rich-pattern`);
  change all of them. `TestRichPatternCopiesMatch` fails when they differ.
- Other apps (agents, editors) may change the data files while the editor has them open. Saves carry the file's ETag
  (`If-Match`) and the server refuses stale ones with 409; don't add a save path that skips this.
- Don't write trivial tests. Only add tests that are highly meaningful.

## Changelog

- Document important changes from the day in CHANGELOG.md.
- Keep it a compact, high-level summary: about 10 one-sentence items, rewritten as needed.
