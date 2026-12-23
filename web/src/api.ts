import { shallowRef } from "vue";
import { newContactInfo, newReference } from "./factory";
import type {
  Check,
  ContactInfo,
  CoverLetter,
  DocSummary,
  Preview,
  ResumeDoc,
  SavedVersion,
  Settings,
  ReferencesDoc,
  SyncResult,
  TemplateInfo,
  Version,
} from "./types";

/** Sorts skills in place, alphabetically regardless of case; files written by other apps may be unsorted. */
export const sortSkills = (skills: string[]) =>
  skills.sort((a, b) => a.localeCompare(b, undefined, { sensitivity: "base" }));

/** Formats the server renders; each is also the file extension. */
export type ExportFormat = "pdf" | "docx" | "md";

/** What a rendering call gets: a ResumeDoc, or a LetterDoc (letter + its resume's basics and style). */
export type DocKind = "resume" | "letter";
const renderPath = (kind: DocKind, what: string) =>
  kind === "letter" ? `/api/letter/${what}` : `/api/${what}`;

/** Checks the server runs apart from the preview. */
export type CheckKind = "a11y" | "links";

/** A document as its file held it, with the file's version (ETag) to save against. */
export interface Loaded<T> {
  value: T;
  etag: string | null;
}

/** A save refused because another app changed the file since it was read. */
export class ConflictError extends Error {}

async function request(path: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(path, init);
  if (!res.ok) {
    let message = `${res.status} ${res.statusText}`;
    try {
      message = (await res.json()).error ?? message;
    } catch {
      // non-JSON error body; keep the status line
    }
    throw res.status === 409 ? new ConflictError(message) : new Error(message);
  }
  return res;
}

async function load<T>(path: string): Promise<Loaded<T>> {
  const res = await request(path);
  return { value: await res.json(), etag: res.headers.get("ETag") };
}

/** Saves json as the file at path unless it changed since version etag; returns its new version. */
async function store(
  path: string,
  json: string,
  etag: string | null,
): Promise<string | null> {
  const init = send("PUT", json);
  if (etag) init.headers = { ...init.headers, "If-Match": etag };
  return (await request(path, init)).headers.get("ETag");
}

async function fetchJSON(path: string, init?: RequestInit) {
  return (await request(path, init)).json();
}

const send = (
  method: string,
  body: string,
  signal?: AbortSignal,
): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body,
  signal,
});

const resumePath = (id: string) => `/api/resumes/${encodeURIComponent(id)}`;
const versionPath = (id: string, version: string) =>
  `${resumePath(id)}/versions/${encodeURIComponent(version)}`;
const letterPath = (id: string, letter: string) =>
  `${resumePath(id)}/letters/${encodeURIComponent(letter)}`;

export const api = {
  async getSettings(): Promise<Settings> {
    return fetchJSON("/api/settings");
  },
  /** Creates the folder if needed and seeds it with a resume when it has none. */
  async setDataDir(dataDir: string): Promise<Settings> {
    return fetchJSON("/api/settings", send("PUT", JSON.stringify({ dataDir })));
  },
  /** Asks for a folder in a native dialog (app only); '' if cancelled. */
  async chooseFolder(): Promise<string> {
    return (await fetchJSON("/api/choose-folder", { method: "POST" })).path;
  },
  /** Shows the file last saved through download() in Finder (app only). */
  async revealSaved(): Promise<void> {
    await request("/api/reveal-saved", { method: "POST" });
  },
  /** Opens a web, mail or phone link in its default app (app only). */
  async openLink(url: string): Promise<void> {
    await request("/api/open", send("POST", JSON.stringify({ url })));
  },

  /** Classic first. */
  async getTemplates(): Promise<TemplateInfo[]> {
    return fetchJSON("/api/templates");
  },

  /** Starred, then open, then applied; most recently modified first within each. */
  async listResumes(): Promise<DocSummary[]> {
    return fetchJSON("/api/resumes");
  },
  /**
   * Creates a resume: blank, a copy of `from`, or a copy of one of its
   * versions. The server makes the name unique; the returned id is final.
   */
  async createResume(
    name: string,
    from?: { resume: string; version?: string },
  ): Promise<string> {
    const body = { name, from: from?.resume, version: from?.version };
    return (await fetchJSON("/api/resumes", send("POST", JSON.stringify(body))))
      .id;
  },
  /** Creates a resume from an imported document; style settings it lacks are the starter's. */
  async importResume(
    name: string,
    doc: unknown,
  ): Promise<{ id: string; unknownTemplate?: string }> {
    return fetchJSON(
      "/api/resumes",
      send("POST", JSON.stringify({ name, doc })),
    );
  },
  async getResume(id: string): Promise<Loaded<ResumeDoc>> {
    return load(resumePath(id));
  },
  async saveResume(
    id: string,
    json: string,
    etag: string | null,
  ): Promise<string | null> {
    return store(resumePath(id), json, etag);
  },
  /** Returns the new id. */
  async renameResume(id: string, name: string): Promise<string> {
    return (
      await fetchJSON(resumePath(id), send("PATCH", JSON.stringify({ name })))
    ).id;
  },
  async setStarred(id: string, starred: boolean): Promise<void> {
    await request(`${resumePath(id)}/star`, {
      method: starred ? "PUT" : "DELETE",
    });
  },
  /** Marks the resume applied today, or open again. */
  async setApplied(id: string, applied: boolean): Promise<void> {
    await request(`${resumePath(id)}/applied`, {
      method: applied ? "PUT" : "DELETE",
    });
  },
  /** Moves the resume folder into the data folder's .trash. */
  async deleteResume(id: string): Promise<void> {
    await request(resumePath(id), { method: "DELETE" });
  },

  /** Files the resume never saved read as defaults. */
  async getProfile(): Promise<Loaded<ContactInfo>> {
    const { value, etag } = await load<Partial<ContactInfo>>("/api/profile");
    // Older files kept skills as one comma-separated string.
    const skills: unknown = value.skills;
    if (typeof skills === "string")
      value.skills = skills
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);
    if (value.skills) sortSkills(value.skills);
    // Older files kept the "anything else?" text apart from the notes.
    const { additionalInfo, ...rest } = value as Partial<ContactInfo> & {
      additionalInfo?: string;
    };
    if (additionalInfo)
      rest.notes = [additionalInfo, rest.notes].filter(Boolean).join("\n\n");
    return { value: { ...newContactInfo(), ...rest }, etag };
  },
  async saveProfile(json: string, etag: string | null): Promise<string | null> {
    return store("/api/profile", json, etag);
  },
  /** Newest first. */
  async listTranscripts(): Promise<DocSummary[]> {
    return fetchJSON("/api/transcripts");
  },
  /** Adds a PDF; the server makes the name unique and returns the final id. */
  async addTranscript(file: File): Promise<string> {
    const path = `/api/transcripts?name=${encodeURIComponent(file.name)}`;
    return (await fetchJSON(path, { method: "POST", body: file })).id;
  },
  transcriptURL: (id: string) => `/api/transcripts/${encodeURIComponent(id)}`,
  /** Moves the transcript into the data folder's .trash. */
  async deleteTranscript(id: string): Promise<void> {
    await request(api.transcriptURL(id), { method: "DELETE" });
  },
  async getReferences(): Promise<Loaded<ReferencesDoc>> {
    const { value, etag } =
      await load<Partial<ReferencesDoc>>("/api/references");
    const { references = [], ...rest } = value;
    return {
      value: {
        ...rest,
        references: references.map((r) => ({ ...newReference(), ...r })),
      },
      etag,
    };
  },
  async saveReferences(
    json: string,
    etag: string | null,
  ): Promise<string | null> {
    return store("/api/references", json, etag);
  },

  /** Newest first. */
  async listVersions(id: string): Promise<Version[]> {
    return fetchJSON(`${resumePath(id)}/versions`);
  },
  /** Snapshots the resume and its cover letters as last saved, with their copies; save pending edits first. */
  async saveVersion(id: string, label: string): Promise<SavedVersion> {
    return fetchJSON(
      `${resumePath(id)}/versions`,
      send("POST", JSON.stringify({ label })),
    );
  },
  /** Snapshots the current resume, then replaces it with the version. Returns the restored document. */
  async restoreVersion(id: string, version: string): Promise<ResumeDoc> {
    return fetchJSON(`${versionPath(id, version)}/restore`, { method: "POST" });
  },
  async deleteVersion(id: string, version: string): Promise<void> {
    await request(versionPath(id, version), { method: "DELETE" });
  },
  /** Writes a Markdown, Word and PDF copy beside resume.json, each saved version and each cover letter, skipping up-to-date ones. */
  async syncFiles(id: string): Promise<SyncResult> {
    return fetchJSON(`${resumePath(id)}/sync`, { method: "POST" });
  },
  /** Opens the resume's folder in Finder (or the system file manager). */
  async revealResume(id: string): Promise<void> {
    await request(`${resumePath(id)}/reveal`, { method: "POST" });
  },

  /** The resume's cover letters, most recently modified first. */
  async listLetters(id: string): Promise<DocSummary[]> {
    return fetchJSON(`${resumePath(id)}/letters`);
  },
  /** Saves a new letter, or a copy of letter `from`. The server makes the name unique; the returned id is final. */
  async createLetter(
    id: string,
    name: string,
    source: { letter: CoverLetter } | { from: string },
  ): Promise<string> {
    return (
      await fetchJSON(
        `${resumePath(id)}/letters`,
        send("POST", JSON.stringify({ name, ...source })),
      )
    ).id;
  },
  async getLetter(id: string, letter: string): Promise<Loaded<CoverLetter>> {
    return load(letterPath(id, letter));
  },
  async saveLetter(
    id: string,
    letter: string,
    json: string,
    etag: string | null,
  ): Promise<string | null> {
    return store(letterPath(id, letter), json, etag);
  },
  /** Returns the new id. */
  async renameLetter(
    id: string,
    letter: string,
    name: string,
  ): Promise<string> {
    return (
      await fetchJSON(
        letterPath(id, letter),
        send("PATCH", JSON.stringify({ name })),
      )
    ).id;
  },
  /** Moves the letter into the data folder's .trash. */
  async deleteLetter(id: string, letter: string): Promise<void> {
    await request(letterPath(id, letter), { method: "DELETE" });
  },

  async preview(
    kind: DocKind,
    json: string,
    signal: AbortSignal,
  ): Promise<Preview> {
    return fetchJSON(renderPath(kind, "preview"), send("POST", json, signal));
  },
  /** The resume's first page as SVG, for the Style tab's template gallery. */
  async thumbnail(json: string, signal: AbortSignal): Promise<string> {
    return (await request("/api/thumbnail", send("POST", json, signal))).text();
  },
  /**
   * Checks too slow for the preview: the PDF's tags (`a11y`), or the document's
   * web links (`links`, whose answers the server remembers for a few minutes).
   */
  async checks(
    kind: DocKind,
    what: CheckKind,
    json: string,
    signal: AbortSignal,
  ): Promise<Check[]> {
    return fetchJSON(renderPath(kind, what), send("POST", json, signal));
  },
  async exportAs(
    kind: DocKind,
    format: ExportFormat,
    json: string,
  ): Promise<Blob> {
    return (await request(renderPath(kind, format), send("POST", json))).blob();
  },
};

/** Set from GET /api/settings when the editor runs in the desktop app's web view rather than a browser. */
export const inApp = shallowRef(false);

/**
 * Saves data as filename: a browser download, or in the app (whose web view
 * doesn't download) a native Save dialog. Resolves false if that was cancelled.
 */
export async function download(data: Blob, filename: string): Promise<boolean> {
  if (inApp.value) {
    return (
      (
        await fetchJSON(`/api/save?name=${encodeURIComponent(filename)}`, {
          method: "POST",
          body: data,
        })
      ).path !== ""
    );
  }
  const url = URL.createObjectURL(data);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
  return true;
}
