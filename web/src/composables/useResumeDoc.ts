import { onScopeDispose, ref, shallowRef, watch, type Ref } from "vue";
import { api, ConflictError, type Loaded } from "../api";
import { jobLabel } from "../format";
import type { ContactInfo, CoverLetter, ResumeDoc, SupervisorsDoc } from "../types";

type SaveStatus = "loading" | "saved" | "unsaved" | "saving" | "error";

const AUTOSAVE_MS = 800;
/** How often the open files are checked for changes another app (an agent, a text editor) made. */
const DISK_CHECK_MS = 2000;

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** One file of the open resume: its document, how it is read and written, and its JSON and version as last read or saved. */
interface DocFile {
  name: string;
  doc: Ref<object | null>;
  read: (id: string) => Promise<Loaded<object>>;
  write: (id: string, json: string, etag: string | null) => Promise<string | null>;
  saved: string;
  etag: string | null;
}

/**
 * Asks whether to take a file's version that another app saved while there
 * are unsaved edits to it here (true), or keep the edits (false).
 */
export type ConfirmReload = (file: string) => Promise<boolean>;

/**
 * Loads the resume `id`, its supervisors and the shared profile
 * from the server and autosaves every change to them, and to the cover letter
 * opened with `setLetter`.
 * Changing `id` saves pending edits to the old resume before the new one loads.
 * Changes another app makes to the files show up within a few seconds; see `reconcile`.
 */
export function useResumeDoc(id: Readonly<Ref<string | null>>, confirmReload: ConfirmReload) {
  const doc = ref<ResumeDoc | null>(null);
  const profile = ref<ContactInfo | null>(null);
  const supervisors = ref<SupervisorsDoc | null>(null);
  const letter = ref<CoverLetter | null>(null);
  /** The open letter's name (its file name, without .json). */
  const letterId = shallowRef<string | null>(null);
  const status = shallowRef<SaveStatus>("loading");
  const error = shallowRef<string | null>(null);

  // The resume the documents were loaded from; every save goes there.
  let docId: string | null = null;
  // The resume loaded or being loaded; guards against stale loads.
  let target: string | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  // Saves (and the operations run through `withSaved`) go one at a time, each
  // sending the latest documents, so an older request can never land after a
  // newer one or interleave with a rename, restore or delete.
  let queue: Promise<unknown> = Promise.resolve();

  const file = (
    name: string,
    doc: Ref<object | null>,
    read: DocFile["read"],
    write: DocFile["write"],
  ): DocFile => ({
    name,
    doc,
    read,
    write,
    saved: "",
    etag: null,
  });
  const files: DocFile[] = [
    file("resume.json", doc, api.getResume, api.saveResume),
    // Not the resume's own file, but it saves and reloads the same way.
    file("profile.json", profile, api.getProfile, (_, json, etag) => api.saveProfile(json, etag)),
    file("supervisors.json", supervisors, api.getSupervisors, api.saveSupervisors),
    // Letters are switched inside the queue (see setLetter), so the id is the one the content was loaded from.
    file(
      "the cover letter",
      letter,
      (id) => api.getLetter(id, letterId.value!),
      (id, json, etag) => api.saveLetter(id, letterId.value!, json, etag),
    ),
  ];
  const letterFile = files[3]!;
  const isUnsaved = (f: DocFile) => f.doc.value !== null && JSON.stringify(f.doc.value) !== f.saved;
  const unsaved = () => files.filter(isUnsaved);

  function scheduleSave() {
    status.value = "unsaved";
    clearTimeout(timer);
    timer = setTimeout(save, AUTOSAVE_MS);
  }

  /** Resolves true when the server has the current documents. */
  async function writeLatest(): Promise<boolean> {
    if (!docId) return true;
    const pending = unsaved();
    if (!pending.length) return true;
    const to = docId;
    status.value = "saving";
    try {
      for (const f of pending) {
        let json = JSON.stringify(f.doc.value);
        let etag: string | null;
        try {
          etag = await f.write(to, json, f.etag);
        } catch (e) {
          if (!(e instanceof ConflictError) || to !== docId) throw e;
          await reconcile(to, f, await f.read(to));
          if (to !== docId || !isUnsaved(f)) continue;
          json = JSON.stringify(f.doc.value);
          etag = await f.write(to, json, f.etag);
        }
        if (to === docId) {
          f.saved = json;
          f.etag = etag;
        }
      }
      error.value = null;
      // Edits made (or undone) while saving may not have scheduled a save of their own.
      if (unsaved().length) scheduleSave();
      else status.value = "saved";
      return true;
    } catch (e) {
      error.value = message(e);
      status.value = "error";
      return false;
    }
  }

  /**
   * Brings file f of resume `id` in step with `disk`, the file as it is now,
   * which another app may have changed. With no unsaved edits here the file's
   * version replaces the document; with some, the user picks. Keeping the edits
   * saves a version of the resume first, so the other app's change stays in
   * Versions. Taking the file's version updates the document in place, so Undo
   * brings the edits back.
   */
  async function reconcile(id: string, f: DocFile, disk: Loaded<object>) {
    const json = JSON.stringify(disk.value);
    if (json !== f.saved) {
      const take = !isUnsaved(f) || (await confirmReload(f.name));
      if (id !== docId) return;
      if (take) {
        const target = f.doc.value as Record<string, unknown> | null;
        if (target) {
          for (const key of Object.keys(target)) if (!(key in disk.value)) delete target[key];
          Object.assign(target, disk.value);
        } else f.doc.value = disk.value;
        f.saved = json;
      } else await api.saveVersion(id, `Before saving over ${f.name} changed in another app`);
    }
    f.etag = disk.etag;
  }

  /** Looks for changes another app made to the open files since they were read or saved. */
  async function checkDisk() {
    const id = docId;
    if (!id) return;
    for (const f of files) {
      if (!f.doc.value || id !== docId) continue;
      let disk: Loaded<object>;
      try {
        disk = await f.read(id);
      } catch {
        continue; // gone or unreadable: the next save reports it
      }
      if (disk.etag !== f.etag && id === docId) await reconcile(id, f, disk);
    }
  }

  function enqueue<T>(task: () => Promise<T>): Promise<T> {
    const result = queue.then(task);
    queue = result.catch(() => {});
    return result;
  }

  /** Saves pending edits now; resolves true when nothing is left unsaved. */
  function save() {
    clearTimeout(timer);
    return enqueue(writeLatest);
  }

  /**
   * Saves pending edits, then runs `task` on the open resume before any later
   * save. Rejects without running `task` if the edits could not be saved.
   */
  function withSaved<T>(task: (id: string) => Promise<T>): Promise<T> {
    clearTimeout(timer);
    return enqueue(async () => {
      if (!(await writeLatest())) throw new Error(`Could not save your changes: ${error.value}`);
      if (!docId) throw new Error("No resume is open.");
      return task(docId);
    });
  }

  /** Shows a resume the server already has (e.g. a restored version) without saving it. */
  function replace(next: ResumeDoc) {
    clearTimeout(timer);
    files[0]!.saved = JSON.stringify(next);
    doc.value = next;
    error.value = null;
    status.value = "saved";
  }

  /** The open resume was renamed: keep the documents, save to `next` from now on. */
  function retarget(next: string) {
    docId = next;
    target = next;
  }

  /**
   * Opens the letter `next` of the open resume, with its content as the
   * server has it, or closes the open letter (null). Run it inside `withSaved`,
   * so the edits to the letter it replaces are saved first.
   */
  function setLetter(next: string | null, content: Loaded<CoverLetter> | null) {
    letterId.value = next;
    letterFile.saved = content ? JSON.stringify(content.value) : "";
    letterFile.etag = content?.etag ?? null;
    letter.value = content?.value ?? null;
  }

  /** The open letter was renamed: keep it, save to `next` from now on. */
  function retargetLetter(next: string) {
    letterId.value = next;
  }

  /** Closes the documents without saving (their resume was deleted or the data folder changed). */
  function unload() {
    clearTimeout(timer);
    doc.value = profile.value = supervisors.value = letter.value = null;
    letterId.value = null;
    for (const f of files) {
      f.saved = "";
      f.etag = null;
    }
    docId = null;
    target = null;
    error.value = null;
    status.value = "loading";
  }

  function open(next: string | null) {
    target = next;
    clearTimeout(timer);
    const loaded = enqueue(async () => {
      await writeLatest();
      if (target !== next) return null;
      unload();
      target = next;
      return next
        ? Promise.all([api.getResume(next), api.getProfile(), api.getSupervisors(next)])
        : null;
    });
    loaded
      .then((values) => {
        if (!values || target !== next) return;
        docId = next;
        values.forEach((loaded, i) => {
          const f = files[i]!;
          f.doc.value = loaded.value;
          f.saved = JSON.stringify(loaded.value);
          f.etag = loaded.etag;
        });
        status.value = "saved";
      })
      .catch((e) => {
        if (target !== next) return;
        error.value = `Could not load the resume: ${message(e)}`;
        status.value = "error";
      });
  }

  /** Opens `id` if it is not the resume already open (e.g. after `unload`). */
  function sync() {
    if (id.value !== target) open(id.value);
  }

  watch(id, sync, { immediate: true });

  watch(
    [doc, profile, supervisors, letter],
    () => {
      if (!docId || status.value === "loading") return;
      if (unsaved().length) scheduleSave();
      else if (status.value === "unsaved") {
        // The edits were reverted (e.g. undone): nothing is left to save.
        clearTimeout(timer);
        status.value = "saved";
      }
    },
    { deep: true },
  );

  // Keep each supervisor's job label (see Supervisor.job) in step with its entry.
  watch(
    [doc, supervisors],
    () => {
      if (!doc.value || !supervisors.value) return;
      const labels = new Map<string, string>();
      for (const section of doc.value.sections) {
        if (section.kind !== "entries") continue;
        for (const item of section.items)
          if (item.type === "entry") labels.set(item.id, jobLabel(item));
      }
      for (const s of supervisors.value.supervisors) {
        const label = labels.get(s.entryId);
        if (label !== undefined && label !== s.job) s.job = label;
      }
    },
    { deep: true },
  );

  const warnUnsaved = (event: BeforeUnloadEvent) => {
    if (status.value === "unsaved" || status.value === "saving") event.preventDefault();
  };
  window.addEventListener("beforeunload", warnUnsaved);

  // One check at a time: a check waiting on the user's answer mustn't pile more up behind it.
  let checking = false;
  const queueDiskCheck = () => {
    if (checking || !docId || document.visibilityState !== "visible") return;
    checking = true;
    enqueue(checkDisk).finally(() => (checking = false));
  };
  const diskTimer = setInterval(queueDiskCheck, DISK_CHECK_MS);
  window.addEventListener("focus", queueDiskCheck);
  onScopeDispose(() => {
    clearTimeout(timer);
    clearInterval(diskTimer);
    window.removeEventListener("beforeunload", warnUnsaved);
    window.removeEventListener("focus", queueDiskCheck);
  });

  return {
    doc,
    profile,
    supervisors,
    letter,
    letterId,
    status,
    error,
    save,
    withSaved,
    replace,
    retarget,
    setLetter,
    retargetLetter,
    unload,
    sync,
  };
}
