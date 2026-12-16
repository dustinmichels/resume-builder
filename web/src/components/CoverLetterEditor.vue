<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from "vue";
import { fontOptions as optionsFor } from "../fonts";
import { blocksToMarkdown, markdownToBlocks } from "../letterMarkdown";
import { onReveal } from "../reveal";
import type { CoverLetter } from "../types";
import MarkdownEditor from "./MarkdownEditor.vue";
import StringList from "./StringList.vue";

// Edits the open letter in place. Inputs carry data-path (see fieldPath.ts) so
// a value clicked on the page preview can be revealed here; the body's blocks
// are edited as one Markdown text.
const letter = defineModel<CoverLetter>({ required: true });

const fontOptions = computed(() => optionsFor(letter.value.style.font));

const body = ref(blocksToMarkdown(letter.value.blocks));
function editBody(md: string) {
  body.value = md;
  letter.value.blocks = markdownToBlocks(md, letter.value.blocks).blocks;
}
// Blocks changed elsewhere (undo, the page preview, another letter opened):
// show them, unless the text already says the same, e.g. while typing a blank line.
watch(
  () => blocksToMarkdown(letter.value.blocks),
  (md) => {
    if (md !== blocksToMarkdown(markdownToBlocks(body.value).blocks)) body.value = md;
  },
);

const editor = useTemplateRef("editor");
onReveal((path) => {
  const m = /^letter\.blocks\.(\d+)\./.exec(path);
  const at = m && markdownToBlocks(body.value).starts[Number(m[1])];
  if (at != null) editor.value?.reveal(at);
});
</script>

<template>
  <div class="letter-editor">
    <section class="group">
      <h2 class="group-title">Header</h2>
      <p class="hint">The name, accent color and heading font come from the resume.</p>
      <div class="field">
        <span class="field-label">Lines under the name</span>
        <StringList
          v-model="letter.header"
          path="letter.header"
          add-label="Line"
          rich
          placeholder="e.g. Somerville, MA"
        />
      </div>
      <label class="field">
        <span class="field-label">Heading</span>
        <input
          v-model="letter.title"
          data-path="letter.title"
          class="input"
          placeholder="Cover letter"
        />
      </label>
    </section>

    <section class="group">
      <h2 class="group-title">Letter</h2>
      <label class="field">
        <span class="field-label">Greeting</span>
        <input
          v-model="letter.greeting"
          data-path="letter.greeting"
          class="input"
          placeholder="Dear Hiring Manager,"
        />
      </label>

      <div class="field">
        <span class="field-label">Body</span>
        <MarkdownEditor
          ref="editor"
          :model-value="body"
          placeholder="Write the letter. A blank line starts a new paragraph."
          @update:model-value="editBody"
        />
        <p class="hint md-hint">
          Markdown: blank line between paragraphs, <code>## </code> subheading,
          <code>- </code> bullet, <code>**bold**</code>, <code>*italic*</code>,
          <code>[link](https://…)</code>.
        </p>
      </div>

      <label class="field">
        <span class="field-label">Closing (your name goes below it; leave empty for none)</span>
        <input
          v-model="letter.closing"
          data-path="letter.closing"
          class="input"
          placeholder="Sincerely,"
        />
      </label>
    </section>

    <section class="group">
      <h2 class="group-title">Body text</h2>
      <div class="style-grid">
        <label class="field">
          <span class="field-label">Font</span>
          <select v-model="letter.style.font" class="input">
            <option v-for="f in fontOptions" :key="f" :value="f">{{ f }}</option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">Text size (pt)</span>
          <input
            v-model.number="letter.style.fontSize"
            class="input"
            type="number"
            min="8"
            max="16"
            step="0.5"
          />
        </label>
      </div>
    </section>
  </div>
</template>

<style scoped>
.group + .group {
  margin-top: 26px;
}

.group-title {
  margin: 0 0 10px;
  font-size: 13px;
  font-weight: 650;
  color: var(--muted);
}

.group > .field + .field {
  margin-top: 12px;
}

.hint {
  margin: -4px 0 10px;
  color: var(--muted);
  font-size: 12px;
}

.md-hint {
  margin: 6px 0 0;
}

.md-hint code {
  font-size: 11px;
  color: var(--ink);
}
</style>
