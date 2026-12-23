<script setup lang="ts">
import {
  computed,
  nextTick,
  onScopeDispose,
  shallowRef,
  useTemplateRef,
  watch,
  type Ref,
} from "vue";
import { api, download, inApp, type ExportFormat } from "./api";
import BasicsEditor from "./components/BasicsEditor.vue";
import CoverLetterBar from "./components/CoverLetterBar.vue";
import CoverLetterEditor from "./components/CoverLetterEditor.vue";
import DownloadMenu, { type DownloadItem } from "./components/DownloadMenu.vue";
import MarkdownEditor from "./components/MarkdownEditor.vue";
import PreviewPane from "./components/PreviewPane.vue";
import ProfileEditor from "./components/ProfileEditor.vue";
import PromptDialog, {
  type PromptRequest,
} from "./components/PromptDialog.vue";
import ResumeMenu from "./components/ResumeMenu.vue";
import SectionsEditor from "./components/SectionsEditor.vue";
import SetupScreen from "./components/SetupScreen.vue";
import StyleEditor from "./components/StyleEditor.vue";
import TemplateGallery from "./components/TemplateGallery.vue";
import ReferencesEditor from "./components/ReferencesEditor.vue";
import TranscriptsPage from "./components/TranscriptsPage.vue";
import VersionsPanel from "./components/VersionsPanel.vue";
import { useCoverLetters } from "./composables/useCoverLetters";
import { useLibrary } from "./composables/useLibrary";
import { useChecks } from "./composables/useChecks";
import {
  DEBOUNCE_MS as PREVIEW_DEBOUNCE_MS,
  usePreview,
} from "./composables/usePreview";
import { provideTemplate } from "./composables/useTemplates";
import { useUndoHistory } from "./composables/useUndoHistory";
import { jobLabel } from "./format";
import { provideReveal } from "./reveal";
import { matches, normalize, provideSearch } from "./search";
import type { LetterDoc } from "./types";

const library = useLibrary(
  (file) =>
    new Promise((resolve) => {
      prompt.value = {
        title: `${file} was changed in another app`,
        message:
          "You also have unsaved edits to it here. Use the file's version (Undo brings your edits back), or keep your edits and save them over it (the file's version is kept in Versions).",
        confirmLabel: "Use File's Version",
        cancelLabel: "Keep My Edits",
        run: () => resolve(true),
        cancel: () => resolve(false),
      };
    }),
);
const { settings, resumes, currentId, error: libraryError } = library;
const {
  doc,
  profile,
  references,
  letter,
  letterId,
  status,
  error: saveError,
  save,
} = library.resume;
const {
  letters,
  loaded: lettersLoaded,
  open: openLetter,
  create: createLetter,
  duplicate: duplicateLetter,
  rename: renameLetter,
  remove: removeLetter,
} = useCoverLetters(currentId, library.resume);

const PANELS = {
  content: "Content",
  style: "Style",
  letters: "Cover letters",
  versions: "Versions",
} as const;
const panel = shallowRef<keyof typeof PANELS>("content");
type SharedPage = "profile" | "references" | "transcripts";
/** A page shared by every resume, or the open resume's editor and preview. */
const page = shallowRef<"resume" | SharedPage>("resume");
const onProfile = computed(() => page.value === "profile");
const togglePage = (p: SharedPage) =>
  (page.value = page.value === p ? "resume" : p);
/** The open resume's jobs and studies, suggested for where a reference knows you from. */
const referencePlaces = computed(() =>
  (doc.value?.sections ?? []).flatMap((s) =>
    s.kind === "entries"
      ? s.items.flatMap((i) => (i.type === "entry" ? [jobLabel(i)] : []))
      : [],
  ),
);

/** The open letter with its resume's name and style, while the Cover letters tab shows it. */
const letterDoc = computed<LetterDoc | null>(() =>
  panel.value === "letters" && doc.value && letter.value
    ? { basics: doc.value.basics, style: doc.value.style, letter: letter.value }
    : null,
);
/** The page preview, downloads and undo follow the letter while it is shown, else the resume. */
const onLetter = computed(() => letterDoc.value !== null);
const pick = <T,>(forResume: Readonly<Ref<T>>, forLetter: Readonly<Ref<T>>) =>
  computed(() => (onLetter.value ? forLetter.value : forResume.value));

const resumePreview = usePreview("resume", doc);
const letterPreview = usePreview("letter", letterDoc);
const preview = pick(resumePreview.preview, letterPreview.preview);
const pending = pick(resumePreview.pending, letterPreview.pending);
const renderError = pick(resumePreview.error, letterPreview.error);
// Tags: pdfinfo takes about a second, so they come apart from the pages.
const resumeA11y = useChecks("resume", "a11y", PREVIEW_DEBOUNCE_MS, doc);
const letterA11y = useChecks("letter", "a11y", PREVIEW_DEBOUNCE_MS, letterDoc);
const a11yChecks = pick(resumeA11y.checks, letterA11y.checks);
const a11yError = pick(resumeA11y.error, letterA11y.error);
// Web links: requests reach other sites, so wait for a pause in typing.
const resumeLinks = useChecks("resume", "links", 1000, doc);
const letterLinks = useChecks("letter", "links", 1000, letterDoc);
const linkChecks = pick(resumeLinks.checks, letterLinks.checks);
const linkError = pick(resumeLinks.error, letterLinks.error);
const resumeHistory = useUndoHistory(doc);
const letterHistory = useUndoHistory(letter);
const profileHistory = useUndoHistory(profile);
const referencesHistory = useUndoHistory(references);
// Transcripts have nothing to undo; the hidden resume mustn't change behind them.
const history = computed(() =>
  page.value === "transcripts"
    ? null
    : onProfile.value
      ? profileHistory
      : page.value === "references"
        ? referencesHistory
        : onLetter.value
          ? letterHistory
          : resumeHistory,
);
const canUndo = computed(() => !!history.value?.canUndo.value);
const canRedo = computed(() => !!history.value?.canRedo.value);
const undo = () => history.value?.undo();
const redo = () => history.value?.redo();

const exportError = shallowRef<string | null>(null);
const exporting = shallowRef<ExportFormat | null>(null);
/** What was just saved through the app's Save dialog, shown on its button for a moment. */
const saved = shallowRef<ExportFormat | "other" | null>(null);
let savedTimer: ReturnType<typeof setTimeout> | undefined;
/** Offers to show a PDF just saved through the app's Save dialog in Finder. */
const savedToast = shallowRef(false);
let toastTimer: ReturnType<typeof setTimeout> | undefined;
const actionError = shallowRef<string | null>(null);
const prompt = shallowRef<PromptRequest | null>(null);
const sidebar = useTemplateRef<HTMLElement>("sidebar");
const importInput = useTemplateRef<HTMLInputElement>("importInput");
const revealing = provideReveal();
/** Filters the Content panel's cards. */
const search = provideSearch();
provideTemplate(() => doc.value?.style);
const syncing = shallowRef(false);
/** What the last sync did; cleared once the saved resume changes. */
const synced = shallowRef<string | null>(null);
/** Why the resume just imported doesn't look like its file; it goes once another resume opens. */
const importWarning = shallowRef<{ id: string; text: string } | null>(null);
watch(currentId, (id) => {
  synced.value = null;
  if (importWarning.value?.id !== id) importWarning.value = null;
});
watch(status, (s) => {
  if (s !== "saved") synced.value = null;
});

const STATUS_LABELS = {
  loading: "Loading…",
  saved: "Saved",
  unsaved: "Unsaved changes",
  saving: "Saving…",
  error: "Not saved",
} as const;

const fileBase = computed(() => {
  const name = doc.value?.basics.name || "Resume";
  return onLetter.value
    ? `${name} - Cover Letter - ${letterId.value}`
    : `${name} - Resume`;
});

const IS_MAC = /Mac|iPhone|iPad/.test(navigator.platform);
const UNDO_KEYS = IS_MAC ? "⌘Z" : "Ctrl+Z";
const REDO_KEYS = IS_MAC ? "⇧⌘Z" : "Ctrl+Y";
const SAVE_KEYS = IS_MAC ? "⌘S" : "Ctrl+S";
const REVEAL_LABEL = IS_MAC ? "Open in Finder" : "Open folder";
const SHOW_SAVED_LABEL = IS_MAC ? "Show in Finder" : "Show in folder";

/**
 * Undo/redo keys act on the shown document (the resume, the letter on the
 * Cover letters tab, or the profile), also inside its text fields. Fields outside the
 * document editors ([data-resume-undo]) and dialogs keep the browser's own undo.
 */
function onUndoKey(e: KeyboardEvent) {
  if (e.isComposing || e.altKey || !(IS_MAC ? e.metaKey : e.ctrlKey)) return;
  const key = e.key.toLowerCase();
  const isRedo =
    (key === "z" && e.shiftKey) || (key === "y" && !IS_MAC && !e.shiftKey);
  if (key !== "z" && !isRedo) return;
  const target = e.target instanceof Element ? e.target : null;
  if (target?.closest("dialog")) return;
  if (
    target?.closest("input, textarea, select, [contenteditable]") &&
    !target.closest("[data-resume-undo]")
  )
    return;
  e.preventDefault();
  if (isRedo) redo();
  else undo();
}
window.addEventListener("keydown", onUndoKey);
onScopeDispose(() => window.removeEventListener("keydown", onUndoKey));

const PANEL_KEYS = Object.keys(PANELS) as (keyof typeof PANELS)[];

/** Ctrl+Tab / Ctrl+Shift+Tab cycle the sidebar tabs; ⌘S / Ctrl+S saves now. Not inside dialogs. */
function onAppKey(e: KeyboardEvent) {
  if (e.isComposing || e.altKey) return;
  if (e.target instanceof Element && e.target.closest("dialog")) return;
  if (e.key === "Tab" && e.ctrlKey && !e.metaKey) {
    e.preventDefault();
    const n = PANEL_KEYS.length;
    panel.value =
      PANEL_KEYS[
        (PANEL_KEYS.indexOf(panel.value) + (e.shiftKey ? n - 1 : 1)) % n
      ]!;
  } else if (
    e.key.toLowerCase() === "s" &&
    !e.shiftKey &&
    (IS_MAC ? e.metaKey : e.ctrlKey)
  ) {
    e.preventDefault();
    save();
  }
}
window.addEventListener("keydown", onAppKey);
onScopeDispose(() => window.removeEventListener("keydown", onAppKey));

const EXPORT_LABELS = { pdf: "PDF", docx: "Word", md: "Markdown" } as const;

/** Downloads, or saves through the app's Save dialog; failures show in the toolbar under `label`. */
async function saveFile(
  what: ExportFormat | "other",
  label: string,
  data: () => Blob | Promise<Blob>,
  filename: string,
) {
  exportError.value = null;
  saved.value = null;
  try {
    if ((await download(await data(), filename)) && inApp.value) {
      saved.value = what;
      clearTimeout(savedTimer);
      savedTimer = setTimeout(() => (saved.value = null), 2000);
      if (what === "pdf") {
        savedToast.value = true;
        clearTimeout(toastTimer);
        toastTimer = setTimeout(() => (savedToast.value = false), 6000);
      }
    }
  } catch (e) {
    exportError.value = `${label} failed: ${e instanceof Error ? e.message : e}`;
  }
}

async function downloadExport(format: ExportFormat) {
  const shown = letterDoc.value ?? doc.value;
  if (!shown) return;
  exporting.value = format;
  try {
    const kind = onLetter.value ? "letter" : "resume";
    await saveFile(
      format,
      `${EXPORT_LABELS[format]} export`,
      () => api.exportAs(kind, format, JSON.stringify(shown)),
      `${fileBase.value}.${format}`,
    );
  } finally {
    exporting.value = null;
  }
}

function downloadText() {
  const text = preview.value?.text;
  if (text !== undefined)
    saveFile(
      "other",
      "Saving the text",
      () => new Blob([text], { type: "text/plain" }),
      `${fileBase.value}.txt`,
    );
}

function downloadJson() {
  if (!doc.value) return;
  // The whole resume, style included, so Import JSON… brings back its template; a letter's content only.
  const { style: _, ...letterContent } = letterDoc.value?.letter ?? {};
  const content = letterDoc.value
    ? { name: doc.value.basics.name, ...letterContent }
    : doc.value;
  saveFile(
    "other",
    "Saving the JSON",
    () =>
      new Blob([JSON.stringify(content, null, 2)], {
        type: "application/json",
      }),
    `${fileBase.value}.json`,
  );
}

const downloadItems = computed<DownloadItem[]>(() => [
  {
    label: "Plain text (.txt)",
    disabled: !preview.value,
    action: downloadText,
  },
  { label: "JSON (.json)", disabled: !doc.value, action: downloadJson },
  {
    label: "Markdown (.md)",
    disabled: !doc.value || !!exporting.value,
    action: () => downloadExport("md"),
  },
  {
    label: "Word (.docx)",
    disabled: !doc.value || !!exporting.value,
    action: () => downloadExport("docx"),
  },
]);
const downloadMenuLabel = computed(() => {
  if (exporting.value && exporting.value !== "pdf") return "Exporting…";
  if (saved.value && saved.value !== "pdf") return "Saved";
  return null;
});

/**
 * Shows a value opened on the page in its panel (Content, or Cover letters for
 * letter values): expands the cards around it, scrolls the panel to it unless
 * it's already in view, and flashes it. Only the panel scrolls, never the
 * window, so the stacked narrow layout stays on the preview.
 */
async function revealInSidebar(path: string) {
  page.value = "resume";
  panel.value = path.startsWith("letter.") ? "letters" : "content";
  search.value = ""; // the revealed value may be filtered out
  revealing.value = path;
  await nextTick();
  revealing.value = null;
  const field = sidebar.value?.querySelector<HTMLElement>(
    `[data-path="${path}"]`,
  );
  const scroller = field?.closest<HTMLElement>(".editor-scroll");
  if (!field || !scroller) return;
  const view = scroller.getBoundingClientRect();
  const box = field.getBoundingClientRect();
  if (box.top < view.top || box.bottom > view.bottom) {
    const margin = Math.max(0, (view.height - box.height) / 2);
    scroller.scrollTo({
      top: scroller.scrollTop + box.top - view.top - margin,
      behavior: "smooth",
    });
  }
  field.classList.remove("revealed");
  void field.offsetWidth; // restart the animation
  field.classList.add("revealed");
  field.addEventListener(
    "animationend",
    () => field.classList.remove("revealed"),
    { once: true },
  );
}

async function switchResume(id: string) {
  page.value = "resume";
  actionError.value = null;
  try {
    await library.switchTo(id);
  } catch (e) {
    actionError.value = e instanceof Error ? e.message : String(e);
  }
}

async function starResume(id: string, starred: boolean) {
  actionError.value = null;
  try {
    await library.setStarred(id, starred);
  } catch (e) {
    actionError.value = `Could not ${starred ? "star" : "unstar"} ${id}: ${e instanceof Error ? e.message : e}`;
  }
}

async function markApplied(id: string, applied: boolean) {
  actionError.value = null;
  try {
    await library.setApplied(id, applied);
  } catch (e) {
    actionError.value = `Could not mark ${id} as ${applied ? "applied" : "open"}: ${e instanceof Error ? e.message : e}`;
  }
}

async function showSaved() {
  savedToast.value = false;
  actionError.value = null;
  try {
    await api.revealSaved();
  } catch (e) {
    actionError.value = `${SHOW_SAVED_LABEL} failed: ${e instanceof Error ? e.message : e}`;
  }
}

async function revealResume() {
  if (!currentId.value) return;
  actionError.value = null;
  try {
    await api.revealResume(currentId.value);
  } catch (e) {
    actionError.value = `${REVEAL_LABEL} failed: ${e instanceof Error ? e.message : e}`;
  }
}

/** Brings resume.md, out/resume.docx and out/resume.pdf (and each version's and letter's copies) up to date with the saved resume. */
async function syncFiles() {
  const id = currentId.value;
  if (!id) return;
  syncing.value = true;
  synced.value = null;
  actionError.value = null;
  try {
    const { written, failed } = await library.syncFiles();
    if (id !== currentId.value) return;
    if (failed.length) {
      actionError.value = `Could not sync ${failed.map((f) => `${f.file} (${f.error})`).join("; ")}`;
    } else {
      synced.value = written.length
        ? `Updated ${written.join(", ")}.`
        : "All files up to date.";
    }
  } catch (e) {
    actionError.value = `Sync failed: ${e instanceof Error ? e.message : e}`;
  } finally {
    syncing.value = false;
  }
}

async function createResume(name: string) {
  actionError.value = null;
  try {
    await library.create(name);
  } catch (e) {
    actionError.value = `Could not create ${name}: ${e instanceof Error ? e.message : e}`;
  }
}

function promptCreate() {
  prompt.value = {
    title: "New resume",
    value: "New resume",
    placeholder: "Name",
    confirmLabel: "Create",
    run: library.create,
  };
}

/** Asks for the name of the resume in the picked JSON file, named after the file (less the download's " - Resume"). */
async function onImportPicked() {
  const input = importInput.value;
  const file = input?.files?.[0];
  if (!input || !file) return;
  input.value = ""; // picking the same file again still fires change
  actionError.value = null;
  let text: string;
  try {
    text = await file.text();
  } catch (e) {
    actionError.value = `Could not read ${file.name}: ${e instanceof Error ? e.message : e}`;
    return;
  }
  prompt.value = {
    title: "Import resume",
    message: `Creates a resume from ${file.name}. Style settings the file lacks come from the Classic template, as does a template this version doesn't have.`,
    value: file.name.replace(/\.json$/i, "").replace(/ - Resume$/, ""),
    placeholder: "Name",
    confirmLabel: "Import",
    run: async (name) => {
      const unknown = await library.importJson(name, text);
      if (unknown && currentId.value) {
        importWarning.value = {
          id: currentId.value,
          text: `This version has no “${unknown}” template, so the imported resume uses Classic.`,
        };
      }
    },
  };
}

function promptDuplicate() {
  prompt.value = {
    title: `Duplicate “${currentId.value}”`,
    value: `${currentId.value} copy`,
    placeholder: "Name",
    confirmLabel: "Duplicate",
    run: library.duplicate,
  };
}

function promptRename() {
  prompt.value = {
    title: `Rename “${currentId.value}”`,
    value: currentId.value ?? "",
    placeholder: "Name",
    confirmLabel: "Rename",
    run: library.rename,
  };
}

function promptDelete() {
  prompt.value = {
    title: `Delete “${currentId.value}”?`,
    message: `The resume and its versions are moved to the .trash folder inside your data folder (${settings.value?.dataDir}/.trash), where you can recover them.`,
    confirmLabel: "Delete",
    danger: true,
    run: library.remove,
  };
}

function promptSettings() {
  prompt.value = {
    title: "Data folder",
    message: `Resumes and their versions are saved in:\n${settings.value?.dataDir}\n\nTo use another folder, ${inApp.value ? "choose it or " : ""}enter its path. It is created if needed; existing files are not moved.`,
    value: settings.value?.dataDir ?? "",
    placeholder: settings.value?.defaultDataDir,
    browse: inApp.value ? api.chooseFolder : undefined,
    confirmLabel: "Switch folder",
    run: library.setDataDir,
  };
}
</script>

<template>
  <p v-if="libraryError" class="fatal" role="alert">{{ libraryError }}</p>
  <p v-else-if="!settings" class="fatal">Loading…</p>
  <SetupScreen
    v-else-if="!settings.dataDir"
    :default-data-dir="settings.defaultDataDir"
    :choose="library.setDataDir"
  />
  <div v-else class="app">
    <header class="toolbar">
      <ResumeMenu
        :class="{ dimmed: page !== 'resume' }"
        :resumes="resumes"
        :current="currentId"
        @open="library.refresh().catch(() => {})"
        @select="switchResume"
        @create="
          (name?: string) => (name ? createResume(name) : promptCreate())
        "
        @import="importInput?.click()"
        @duplicate="promptDuplicate"
        @rename="promptRename"
        @star="starResume"
        @applied="markApplied"
        @remove="promptDelete"
      />
      <button
        class="page-link"
        type="button"
        :aria-pressed="onProfile"
        title="Your details and standard application answers, shared by every resume"
        @click="togglePage('profile')"
      >
        Profile
      </button>
      <button
        class="page-link"
        type="button"
        :aria-pressed="page === 'references'"
        title="People who can vouch for you, shared by every resume"
        @click="togglePage('references')"
      >
        References
      </button>
      <button
        class="page-link"
        type="button"
        :aria-pressed="page === 'transcripts'"
        title="Your transcripts and other PDFs for applications, shared by every resume"
        @click="togglePage('transcripts')"
      >
        Transcripts
      </button>
      <button
        class="icon-btn"
        type="button"
        :title="`${REVEAL_LABEL}: this resume's folder`"
        :aria-label="REVEAL_LABEL"
        :disabled="!currentId"
        @click="revealResume"
      >
        <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
          <path
            d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4l2 2.5h9A1.5 1.5 0 0 1 21 9v8.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5z"
          />
        </svg>
      </button>
      <button
        class="save-status"
        :class="status"
        type="button"
        :title="
          saveError ??
          `Changes save automatically. Click to save now (${SAVE_KEYS}).`
        "
        @click="save"
      >
        {{ STATUS_LABELS[status] }}
      </button>
      <div class="history">
        <button
          class="icon-btn"
          type="button"
          :title="`Undo (${UNDO_KEYS})`"
          aria-label="Undo"
          :disabled="!canUndo"
          @click="undo"
        >
          <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M9 14 4 9l5-5" />
            <path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11" />
          </svg>
        </button>
        <button
          class="icon-btn"
          type="button"
          :title="`Redo (${REDO_KEYS})`"
          aria-label="Redo"
          :disabled="!canRedo"
          @click="redo"
        >
          <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
            <path d="m15 14 5-5-5-5" />
            <path d="M20 9H9.5a5.5 5.5 0 0 0 0 11H13" />
          </svg>
        </button>
      </div>
      <span
        v-if="actionError || saveError || exportError"
        class="toolbar-error"
        role="alert"
      >
        {{ actionError ?? exportError ?? saveError }}
      </span>
      <span
        v-else-if="importWarning && importWarning.id === currentId"
        class="toolbar-error warning"
        role="status"
        :title="importWarning.text"
      >
        {{ importWarning.text }}
      </span>
      <div class="actions">
        <button
          class="btn btn-quiet sync-files"
          :class="{ synced }"
          type="button"
          :title="
            synced ??
            'Save, then write Markdown and PDF copies beside resume.json, each version and each cover letter.'
          "
          :disabled="!currentId || syncing"
          @click="syncFiles"
        >
          {{ syncing ? "Syncing…" : synced ? "Files synced" : "Sync files" }}
        </button>
        <DownloadMenu :items="downloadItems" :busy-label="downloadMenuLabel" />
        <button
          class="btn btn-primary"
          type="button"
          :disabled="!doc || !!exporting"
          @click="downloadExport('pdf')"
        >
          {{
            exporting === "pdf"
              ? "Exporting…"
              : saved === "pdf"
                ? "Saved"
                : "Download PDF"
          }}
        </button>
      </div>
      <button
        class="icon-btn"
        type="button"
        title="Data folder settings"
        aria-label="Settings"
        @click="promptSettings"
      >
        <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="12" cy="12" r="3" />
          <path
            d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"
          />
        </svg>
      </button>
    </header>

    <main v-if="onProfile" class="workspace profile-page" data-resume-undo>
      <div v-if="!profile" class="editor-empty">
        {{ saveError ?? "Loading profile…" }}
      </div>
      <template v-else>
        <div class="editor-scroll">
          <p class="hint">
            Your details and standard answers for filling in applications,
            shared by every resume. Saved as profile.json in your data folder;
            not printed or exported.
          </p>
          <ProfileEditor v-model="profile" />
        </div>
        <section class="editor-scroll profile-notes">
          <h2 class="group-title">Additional information & notes</h2>
          <p class="hint">
            For the "anything else?" box on application forms: projects and
            context that don't fit on the resume. Also other answers and
            reminders.
          </p>
          <MarkdownEditor
            v-model="profile.notes"
            placeholder="Anything else you want at hand"
          />
        </section>
      </template>
    </main>

    <main
      v-else-if="page === 'references'"
      class="workspace references-page"
      data-resume-undo
    >
      <div v-if="!references" class="editor-empty">
        {{ saveError ?? "Loading references…" }}
      </div>
      <div v-else class="editor-scroll">
        <p class="hint">
          Supervisors, professors and others who can vouch for you, shared by
          every resume. Saved as references.json in your data folder; not
          printed or exported.
        </p>
        <ReferencesEditor v-model="references" :suggestions="referencePlaces" />
      </div>
    </main>

    <TranscriptsPage v-else-if="page === 'transcripts'" />

    <main v-else class="workspace">
      <aside ref="sidebar" class="editor">
        <div
          class="editor-tabs"
          role="tablist"
          title="Ctrl+Tab / Ctrl+Shift+Tab switch tabs"
        >
          <button
            v-for="(label, key) in PANELS"
            :key="key"
            role="tab"
            :aria-selected="panel === key"
            @click="panel = key"
          >
            {{ label }}
          </button>
        </div>

        <div v-if="!doc || !currentId" class="editor-empty">
          {{ saveError ?? "Loading resume…" }}
        </div>

        <template v-else-if="panel === 'content'">
          <div class="editor-search">
            <input
              v-model="search"
              type="search"
              class="input"
              placeholder="Search content"
              aria-label="Search content"
              @keydown.esc="search = ''"
            />
          </div>
          <div class="editor-scroll" data-resume-undo>
            <p v-if="!search" class="hint">
              Select text and press ⌘B, ⌘I or ⌘K to format. Click anything on
              the page preview to edit it there.
            </p>
            <section
              v-show="matches(doc.basics, normalize(search))"
              class="group"
            >
              <h2 class="group-title">Header</h2>
              <BasicsEditor v-model="doc.basics" />
            </section>
            <section class="group">
              <h2 class="group-title">Sections</h2>
              <SectionsEditor v-model="doc.sections" />
            </section>
          </div>
        </template>

        <div
          v-else-if="panel === 'style'"
          class="editor-scroll"
          data-resume-undo
        >
          <section class="group">
            <h2 class="group-title">Templates</h2>
            <TemplateGallery v-model="doc.style" :doc="doc" />
          </section>
          <section class="group">
            <h2 class="group-title">Page style</h2>
            <StyleEditor v-model="doc.style" />
          </section>
        </div>

        <div
          v-else-if="panel === 'letters'"
          class="editor-scroll"
          data-resume-undo
        >
          <CoverLetterBar
            :resume-id="currentId"
            :letters="letters"
            :loaded="lettersLoaded"
            :current="letterId"
            :open="openLetter"
            :create="createLetter"
            :duplicate="duplicateLetter"
            :rename="renameLetter"
            :remove="removeLetter"
          />
          <CoverLetterEditor v-if="letter" v-model="letter" />
        </div>

        <div v-else class="editor-scroll">
          <section class="group">
            <h2 class="group-title">Versions of “{{ currentId }}”</h2>
            <VersionsPanel
              :resume-id="currentId"
              :save-version="library.saveVersion"
              :restore-version="library.restoreVersion"
              :copy-version="library.copyVersion"
            />
          </section>
        </div>
      </aside>

      <PreviewPane
        class="preview"
        data-resume-undo
        :doc="letterDoc ?? doc"
        :label="onLetter ? 'Cover letter' : 'Resume'"
        :preview="preview"
        :pending="pending"
        :error="renderError"
        :a11y-checks="a11yChecks"
        :a11y-error="a11yError"
        :link-checks="linkChecks"
        :link-error="linkError"
        @select="revealInSidebar"
      />
    </main>

    <PromptDialog v-model="prompt" />
    <div v-if="savedToast" class="toast" role="status">
      PDF saved
      <button class="btn btn-primary" type="button" @click="showSaved">
        {{ SHOW_SAVED_LABEL }}
      </button>
    </div>
    <input
      ref="importInput"
      type="file"
      accept=".json,application/json"
      hidden
      @change="onImportPicked"
    />
  </div>
</template>

<style scoped>
.toast {
  position: fixed;
  right: 16px;
  bottom: 16px;
  z-index: 50;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 8px 8px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--panel);
  box-shadow: 0 4px 16px rgb(0 0 0 / 15%);
}

.app {
  display: flex;
  flex-direction: column;
  height: 100vh;
}

.toolbar {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 8px 16px;
  border-bottom: 1px solid var(--rule);
}

.fatal {
  margin: 0;
  padding: 40px 24px;
  color: var(--muted);
  text-align: center;
}

.fatal[role="alert"] {
  color: var(--error);
}

.icon {
  width: 17px;
  height: 17px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.7;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.history {
  display: flex;
  gap: 2px;
}

.history .icon-btn:disabled {
  background: transparent;
  color: var(--faint);
  opacity: 0.4;
  cursor: default;
}

.save-status {
  padding: 2px 8px;
  border: 0;
  border-radius: 10px;
  background: var(--sunken);
  color: var(--muted);
  font-size: 12px;
  cursor: pointer;
}

.save-status.saved,
.sync-files.synced {
  color: var(--ok);
}

.save-status.error {
  background: #fdf1f0;
  color: var(--error);
}

.toolbar-error {
  color: var(--error);
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.toolbar-error.warning {
  color: var(--warn);
}

.actions {
  display: flex;
  gap: 6px;
  margin-left: auto;
}

.actions .btn:disabled {
  opacity: 0.5;
  cursor: default;
}

.workspace {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(420px, 540px) 1fr;
}

.profile-page > .editor-scroll:first-child {
  border-right: 1px solid var(--rule);
}

.profile-notes {
  background: var(--sunken);
}

.references-page {
  grid-template-columns: minmax(420px, 720px);
}

/* The profile is shared; picking a resume still works and goes back to it. */
.dimmed:not(:has([aria-expanded="true"])) {
  opacity: 0.45;
}

.page-link {
  padding: 4px 10px;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: none;
  color: var(--muted);
  font: inherit;
  cursor: pointer;
}

.page-link[aria-pressed="true"] {
  border-color: var(--accent);
  color: var(--ink);
  font-weight: 600;
}

.editor {
  display: flex;
  flex-direction: column;
  min-height: 0;
  border-right: 1px solid var(--rule);
}

.editor-tabs {
  display: flex;
  gap: 18px;
  padding: 0 20px;
  border-bottom: 1px solid var(--rule);
}

.editor-tabs button {
  padding: 10px 0 8px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: none;
  color: var(--muted);
  cursor: pointer;
}

.editor-tabs button[aria-selected="true"] {
  border-bottom-color: var(--accent);
  color: var(--ink);
  font-weight: 600;
}

.editor-search {
  padding: 10px 20px 0;
}

.editor-search .input {
  width: 100%;
}

.editor-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px 20px 40px;
}

.editor-empty {
  padding: 40px 20px;
  color: var(--muted);
}

.hint {
  margin: 0 0 14px;
  color: var(--muted);
  font-size: 12px;
}

.group + .group {
  margin-top: 26px;
}

.group-title {
  margin: 0 0 10px;
  font-size: 13px;
  font-weight: 650;
  color: var(--muted);
}

.preview {
  min-width: 0;
}

@media (max-width: 900px) {
  .app {
    height: auto;
  }

  .workspace {
    grid-template-columns: 1fr;
  }

  .editor-scroll {
    overflow: visible;
  }
}
</style>
