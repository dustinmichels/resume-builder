# Your files & versions

Everything lives in plain files in your data folder, so you can back it up, sync it with Dropbox or iCloud, or put it in
git like any other folder. The folder button in the toolbar opens the current resume's folder.

```
~/resume-builder/
  profile.json                                Profile page, shared by every resume
  transcripts/
    Carleton Transcript.pdf                   Transcripts page, shared by every resume
  Resume/
    resume.json                               the resume, autosaved as you edit
    resume.md                                 Markdown copy, written by Sync files
    starred                                   empty file: the resume is starred, listed first
    out/
      resume.docx, .pdf                       Word and PDF copies, written by Sync files
    additional/                               details for applications, never printed
      supervisors.json                        Supervisors tab
    cover-letters/
      Metro Network Planner.md                a cover letter, in Markdown
      out/Metro Network Planner.docx, .pdf    its Word and PDF copies, written by Sync files
    versions/
      20261106-153000 Sent to Acme/           a saved version: timestamp, then its label
        resume.json, additional/, cover-letters/
        resume.md, out/
  Designer CV/
    resume.json
  .trash/
    Old draft 20261101-090000/                deleted resumes, moved here rather than erased
```

Each folder holding a `resume.json` is a resume, and its folder name is the name shown in the editor. Renaming a resume
renames its folder.

You can edit these files in another app (a text editor, or an AI agent) while the resume is open: the editor picks up
the change within a few seconds. If you also have unsaved edits to that file, it asks which version to keep. Using the
file's version keeps your edits a step back in Undo; keeping your edits saves the file's version in **Versions** first.

## Versions

A version is a named snapshot, for example "Sent to Acme". The **Versions** tab saves one from the resume, its cover
letters and its supervisor details as last saved, and writes Markdown, Word and PDF copies of the resume
and each letter inside it. Six months later you can open exactly what you sent.

| Action                  | What happens                                                                                       |
| ----------------------- | -------------------------------------------------------------------------------------------------- |
| **Restore**             | Replaces the resume with the version. The current state is saved first as `Before restoring …`, so a restore can always be undone |
| **Copy to new resume**  | Starts a new resume from the version, letters and details included                                 |
| ×                       | Deletes the version and its copies                                                                 |

Restoring replaces only the resume itself; your letters and supervisor details stay as they are.

## Profile and supervisors

The **Profile** page (the Profile button in the toolbar) and the **Supervisors** tab hold details job applications ask
for that don't belong on the page. The profile is one for all your resumes, saved as `profile.json` in the data folder.
On the left it has your contact details and mailing address, work eligibility and availability (work authorization,
sponsorship, start date, relocation, travel, vaccination, driver's license), the voluntary self-identification questions
(gender, Hispanic or Latino, race, veteran and disability status) and skills (a list of tags, sorted alphabetically); on
the right, one Markdown field for additional information (for a form's "anything else?" box) and notes. Until you first edit it, it
shows the newest `additional/contact.json` of your resumes, where older versions kept it. Supervisors has, for each job,
the company's website and a supervisor's name, position, contact details and whether they may be contacted. Both
autosave and are never rendered or exported.

Supervisors are matched to entries; an entry can have more than one. If you delete an entry, its supervisor is listed under **No longer in the resume**
until you remove it.

## Transcripts

The **Transcripts** page (the Transcripts button in the toolbar) keeps PDFs applications ask for, such as transcripts
and course descriptions, in the data folder's `transcripts` folder. Add PDFs with **+ Add PDF** or by dropping them on
the page; click one to preview it. A PDF with the same name as one already there gets a number added.

## Deleting

Deleting a resume moves its folder, versions included, into `.trash`. Deleting a cover letter or a transcript moves the
file alone.
Empty `.trash` by hand when you no longer need what's in it.
