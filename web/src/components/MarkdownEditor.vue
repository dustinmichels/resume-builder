<script setup lang="ts">
import { Bold, Heading2, Italic, Link, List } from "@lucide/vue";
import { defaultKeymap } from "@codemirror/commands";
import { markdown, markdownKeymap } from "@codemirror/lang-markdown";
import {
  EditorSelection,
  StateEffect,
  StateField,
  type EditorState,
  type Line,
  type Range,
} from "@codemirror/state";
import {
  Decoration,
  EditorView,
  keymap,
  placeholder as placeholderText,
  ViewPlugin,
  WidgetType,
  type Command,
  type DecorationSet,
  type ViewUpdate,
} from "@codemirror/view";
import { onBeforeUnmount, onMounted, reactive, shallowRef, useTemplateRef, watch } from "vue";
import { openExternal } from "../desktop";
import { BULLET, HEADING } from "../letterMarkdown";
import { richSpans } from "../rich";
import PromptDialog, { type PromptRequest } from "./PromptDialog.vue";

// A Markdown editor (CodeMirror) that reads like the letter: marks and link
// addresses are hidden, except around the cursor, and a toolbar sets them.
// Links open on click while their address is hidden, and on Mod-click always.
// Undo is left to the app's document history (App.vue onUndoKey).
const text = defineModel<string>({ required: true });
const props = defineProps<{ placeholder?: string }>();

const host = useTemplateRef<HTMLElement>("host");
const prompt = shallowRef<PromptRequest | null>(null);
let view: EditorView | null = null;

const MOD = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl+";

/** A line's heading or bullet prefix, and where its text starts. */
function prefixOf(text: string): { kind: "heading" | "bullet" | null; body: number } {
  if (HEADING.test(text)) return { kind: "heading", body: /^#+[\t ]*/.exec(text)![0].length };
  if (BULLET.test(text)) return { kind: "bullet", body: /^[-+*][\t ]+/.exec(text)![0].length };
  return { kind: null, body: 0 };
}

const spansOf = (line: Line) => {
  const body = prefixOf(line.text).body;
  return richSpans(line.text.slice(body), line.from + body);
};

class BulletWidget extends WidgetType {
  override eq() {
    return true;
  }
  toDOM() {
    const s = document.createElement("span");
    s.className = "md-bullet";
    s.textContent = "•";
    return s;
  }
}

const hidden = Decoration.replace({});
const bullet = Decoration.replace({ widget: new BulletWidget() });
const faint = Decoration.mark({ class: "md-mark" });
const heading = Decoration.line({ class: "md-h" });
const styled = {
  bold: Decoration.mark({ class: "md-b" }),
  italic: Decoration.mark({ class: "md-i" }),
  boldItalic: Decoration.mark({ class: "md-b md-i" }),
  link: Decoration.mark({ class: "md-link" }),
};
const openableLink = (url: string) =>
  Decoration.mark({ class: "md-link md-open", attributes: { title: url } });

// Spans the cursor touches show their marks (faint), as does the cursor's
// line its prefix; the rest are hidden. Letters are short: the whole text is
// decorated on each change.
function decorate(v: EditorView): DecorationSet {
  const { state } = v;
  const sel = v.hasFocus ? state.selection.ranges : [];
  const touched = (from: number, to: number) => sel.some((r) => r.from <= to && r.to >= from);
  const out: Range<Decoration>[] = [];
  for (let n = 1; n <= state.doc.lines; n++) {
    const line = state.doc.line(n);
    const { kind, body } = prefixOf(line.text);
    if (kind === "heading") out.push(heading.range(line.from));
    if (kind && body) {
      const shown = touched(line.from, line.to);
      out.push(
        (shown ? faint : kind === "heading" ? hidden : bullet).range(line.from, line.from + body),
      );
    }
    for (const s of richSpans(line.text.slice(body), line.from + body)) {
      const shown = touched(s.from, s.to);
      const deco = s.kind === "link" && !shown ? openableLink(s.url!) : styled[s.kind];
      out.push(deco.range(s.textFrom, s.textTo));
      const mark = shown ? faint : hidden;
      out.push(mark.range(s.from, s.textFrom), mark.range(s.textTo, s.to));
    }
  }
  return Decoration.set(out, true);
}

const livePreview = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet;
    constructor(v: EditorView) {
      this.decorations = decorate(v);
    }
    update(u: ViewUpdate) {
      if (u.docChanged || u.selectionSet || u.focusChanged) this.decorations = decorate(u.view);
    }
  },
  { decorations: (p) => p.decorations },
);

const openLinks = EditorView.domEventHandlers({
  mousedown(e, v) {
    if (e.button !== 0 || e.shiftKey) return false;
    const mod = e.metaKey || e.ctrlKey;
    if (!mod && !(e.target instanceof Element && e.target.closest(".md-open"))) return false;
    const pos = v.posAtCoords({ x: e.clientX, y: e.clientY });
    if (pos === null) return false;
    const link = spansOf(v.state.doc.lineAt(pos)).find(
      (s) => s.kind === "link" && s.textFrom <= pos && pos <= s.textTo,
    );
    if (!link) return false;
    e.preventDefault();
    openExternal(link.url!);
    return true;
  },
});

// The line of a value opened on the page preview, flashed like the sidebar's
// fields (.revealed); null clears it.
const flash = StateEffect.define<number | null>();
const flashField = StateField.define({
  create: () => Decoration.none,
  update(deco, tr) {
    for (const e of tr.effects)
      if (e.is(flash))
        return e.value === null
          ? Decoration.none
          : Decoration.set(Decoration.line({ class: "revealed" }).range(e.value));
    return deco.map(tr.changes);
  },
  provide: (f) => EditorView.decorations.from(f),
});

/**
 * Toggles bold (2) or italic (1) stars around each selection. A run of 3 stars
 * on both sides is bold and italic, so either can be taken off.
 */
const toggleStars =
  (n: 1 | 2): Command =>
  (v) => {
    const doc = v.state.doc;
    v.dispatch(
      v.state.changeByRange((r) => {
        let k = 0;
        while (
          k < 3 &&
          r.from - k > 0 &&
          r.to + k < doc.length &&
          doc.sliceString(r.from - k - 1, r.from - k) === "*" &&
          doc.sliceString(r.to + k, r.to + k + 1) === "*"
        )
          k++;
        if (k === 3 || k === n) {
          return {
            changes: [
              { from: r.from - n, to: r.from },
              { from: r.to, to: r.to + n },
            ],
            range: EditorSelection.range(r.from - n, r.to - n),
          };
        }
        const stars = "*".repeat(n);
        return {
          changes: [
            { from: r.from, insert: stars },
            { from: r.to, insert: stars },
          ],
          range: EditorSelection.range(r.from + n, r.to + n),
        };
      }),
    );
    return true;
  };

/**
 * Makes the selected lines subheadings or bullets, or plain text when all of
 * them already are. Blank lines in a selection of several are left alone.
 */
const toggleLines =
  (kind: "heading" | "bullet"): Command =>
  (v) => {
    const { state } = v;
    const lines = new Map<number, Line>();
    for (const r of state.selection.ranges)
      for (let n = state.doc.lineAt(r.from).number; n <= state.doc.lineAt(r.to).number; n++)
        lines.set(n, state.doc.line(n));
    let targets = [...lines.values()];
    if (targets.length > 1) targets = targets.filter((l) => l.text.trim());
    const off = targets.every((l) => prefixOf(l.text).kind === kind);
    const changes = state.changes(
      targets.map((l) => ({
        from: l.from,
        to: l.from + prefixOf(l.text).body,
        insert: off ? "" : kind === "heading" ? "## " : "- ",
      })),
    );
    v.dispatch({ changes, selection: state.selection.map(changes, 1) });
    return true;
  };

/** Adds a link to the selection, or edits or removes the one at the cursor. */
const editLink: Command = (v) => {
  const { state } = v;
  const r = state.selection.main;
  const line = state.doc.lineAt(r.from);
  const link = spansOf(line).find((s) => s.kind === "link" && s.from <= r.from && r.to <= s.to);
  prompt.value = {
    title: link ? "Edit link" : "Add link",
    message: link ? "Leave the address empty to remove the link." : undefined,
    value: link?.url ?? "",
    placeholder: "https://…",
    optional: true,
    confirmLabel: link ? "Save" : "Add link",
    run: (input) => {
      if (v.state.doc !== state.doc) throw new Error("The letter changed meanwhile; try again.");
      // The markup's link address can't hold spaces or ")".
      const url = input.replace(/\s/g, "%20").replace(/\)/g, "%29");
      const [from, to] = link ? [link.from, link.to] : [r.from, r.to];
      const label = link
        ? state.sliceDoc(link.textFrom, link.textTo)
        : state.sliceDoc(r.from, r.to) || url;
      if (!url && !link) return;
      if (/[\]\n]/.test(label)) throw new Error("Link text can't contain ] or a line break.");
      const insert = url ? `[${label}](${url})` : label;
      v.dispatch({ changes: { from, to, insert }, selection: { anchor: from + insert.length } });
      // Once the dialog has closed: the page behind a modal dialog is inert.
      setTimeout(() => v.focus());
    },
  };
  return true;
};

const active = reactive({ bold: false, italic: false, link: false, heading: false, bullet: false });

function updateActive(state: EditorState) {
  const head = state.selection.main.head;
  const line = state.doc.lineAt(head);
  const at = spansOf(line).filter((s) => s.textFrom <= head && head <= s.textTo);
  active.bold = at.some((s) => s.kind === "bold" || s.kind === "boldItalic");
  active.italic = at.some((s) => s.kind === "italic" || s.kind === "boldItalic");
  active.link = at.some((s) => s.kind === "link");
  const { kind } = prefixOf(line.text);
  active.heading = kind === "heading";
  active.bullet = kind === "bullet";
}

function run(command: Command) {
  if (!view) return;
  command(view);
  view.focus();
}

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    doc: text.value,
    extensions: [
      markdown(),
      flashField,
      livePreview,
      openLinks,
      EditorView.lineWrapping,
      placeholderText(props.placeholder ?? ""),
      keymap.of([
        { key: "Mod-b", run: toggleStars(2) },
        { key: "Mod-i", run: toggleStars(1) },
        { key: "Mod-k", run: editLink },
        ...markdownKeymap,
        ...defaultKeymap,
      ]),
      EditorView.contentAttributes.of({ spellcheck: "true", autocapitalize: "sentences" }),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) text.value = u.state.doc.toString();
        if (u.docChanged || u.selectionSet) updateActive(u.state);
      }),
    ],
  });
});

onBeforeUnmount(() => view?.destroy());

// Outside changes (undo, edits on the page preview) replace only the text that
// differs, so the cursor stays where it was.
watch(text, (next) => {
  if (!view) return;
  const cur = view.state.doc.toString();
  if (next === cur) return;
  let from = 0;
  while (from < cur.length && from < next.length && cur[from] === next[from]) from++;
  let end = 0;
  while (
    end < cur.length - from &&
    end < next.length - from &&
    cur[cur.length - 1 - end] === next[next.length - 1 - end]
  )
    end++;
  view.dispatch({
    changes: { from, to: cur.length - end, insert: next.slice(from, next.length - end) },
  });
});

defineExpose({
  /** Scrolls the line at `pos` into view and flashes it. Focus stays put, as for the sidebar's fields. */
  reveal(pos: number) {
    if (!view) return;
    view.dispatch({ effects: [flash.of(pos), EditorView.scrollIntoView(pos, { y: "center" })] });
    setTimeout(() => view?.dispatch({ effects: flash.of(null) }), 1400);
  },
});
</script>

<template>
  <div class="md-editor">
    <div class="md-toolbar" @mousedown.prevent>
      <button
        type="button"
        class="md-btn"
        :aria-pressed="active.bold"
        :title="`Bold (${MOD}B)`"
        @click="run(toggleStars(2))"
      >
        <Bold :size="15" />
      </button>
      <button
        type="button"
        class="md-btn"
        :aria-pressed="active.italic"
        :title="`Italic (${MOD}I)`"
        @click="run(toggleStars(1))"
      >
        <Italic :size="15" />
      </button>
      <button
        type="button"
        class="md-btn"
        :aria-pressed="active.link"
        :title="`Link (${MOD}K)`"
        @click="run(editLink)"
      >
        <Link :size="15" />
      </button>
      <span class="md-sep" />
      <button
        type="button"
        class="md-btn"
        :aria-pressed="active.heading"
        title="Subheading"
        @click="run(toggleLines('heading'))"
      >
        <Heading2 :size="15" />
      </button>
      <button
        type="button"
        class="md-btn"
        :aria-pressed="active.bullet"
        title="Bullets"
        @click="run(toggleLines('bullet'))"
      >
        <List :size="15" />
      </button>
    </div>
    <div ref="host" />
    <PromptDialog v-model="prompt" />
  </div>
</template>

<style scoped>
.md-editor {
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--panel);
}

.md-editor:hover {
  border-color: #bcc3cd;
}

.md-editor:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--accent) 18%, transparent);
}

.md-toolbar {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 4px;
  border-bottom: 1px solid var(--rule);
}

.md-sep {
  width: 1px;
  height: 16px;
  margin: 0 4px;
  background: var(--rule);
}

.md-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 26px;
  border: 1px solid transparent;
  border-radius: var(--radius);
  background: transparent;
  color: var(--muted);
  cursor: pointer;
}

.md-btn:hover {
  background: var(--sunken);
  color: var(--ink);
}

.md-btn[aria-pressed="true"] {
  border-color: var(--rule);
  background: var(--sunken);
  color: var(--ink);
}

.md-editor :deep(.cm-editor) {
  min-height: 320px;
  outline: none;
}

.md-editor :deep(.cm-scroller) {
  font-family: Charter, "Iowan Old Style", Georgia, serif;
  font-size: 15px;
  line-height: 1.6;
}

.md-editor :deep(.cm-content) {
  padding: 10px 4px;
  caret-color: var(--accent);
}

.md-editor :deep(.cm-placeholder) {
  color: var(--faint);
}

.md-editor :deep(.md-b) {
  font-weight: 700;
}

.md-editor :deep(.md-i) {
  font-style: italic;
}

.md-editor :deep(.md-link) {
  color: var(--accent);
  text-decoration: underline;
}

.md-editor :deep(.md-open) {
  cursor: pointer;
}

.md-editor :deep(.md-h) {
  font-weight: 700;
  font-size: 1.08em;
}

.md-editor :deep(.md-mark),
.md-editor :deep(.md-bullet) {
  color: var(--faint);
}

.md-editor :deep(.md-bullet) {
  padding-right: 0.5em;
}
</style>
