<script setup lang="ts">
import { defaultKeymap } from "@codemirror/commands";
import { markdown, markdownKeymap } from "@codemirror/lang-markdown";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { EditorSelection, StateEffect, StateField } from "@codemirror/state";
import {
  Decoration,
  EditorView,
  keymap,
  placeholder as placeholderText,
  type Command,
} from "@codemirror/view";
import { tags as t } from "@lezer/highlight";
import { onBeforeUnmount, onMounted, useTemplateRef, watch } from "vue";

// A plain Markdown editor (CodeMirror): the marks stay visible, styled lightly.
// Undo is left to the app's document history (App.vue onUndoKey).
const text = defineModel<string>({ required: true });
const props = defineProps<{ placeholder?: string }>();

const host = useTemplateRef<HTMLElement>("host");
let view: EditorView | null = null;

const style = HighlightStyle.define([
  { tag: t.heading, fontWeight: "700", fontSize: "1.08em" },
  { tag: t.strong, fontWeight: "700" },
  { tag: t.emphasis, fontStyle: "italic" },
  { tag: t.link, color: "var(--accent)", textDecoration: "underline" },
  { tag: t.url, color: "var(--faint)" },
  { tag: [t.processingInstruction, t.meta, t.contentSeparator], color: "var(--faint)" },
]);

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

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    doc: text.value,
    extensions: [
      markdown(),
      flashField,
      syntaxHighlighting(style),
      EditorView.lineWrapping,
      placeholderText(props.placeholder ?? ""),
      keymap.of([
        { key: "Mod-b", run: toggleStars(2) },
        { key: "Mod-i", run: toggleStars(1) },
        ...markdownKeymap,
        ...defaultKeymap,
      ]),
      EditorView.contentAttributes.of({ spellcheck: "true", autocapitalize: "sentences" }),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) text.value = u.state.doc.toString();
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
  <div ref="host" class="md-editor" />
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
</style>
