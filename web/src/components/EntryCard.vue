<script setup lang="ts">
import { Link, LinkOff } from "@lucide/vue";
import { computed, shallowRef } from "vue";
import { hasFeature, useStyle, useTemplate } from "../composables/useTemplates";
import { setEntryIcon } from "../lineIcons";
import { useOpenOnReveal } from "../reveal";
import { richToText } from "../rich";
import { useSearchCard } from "../search";
import type { Entry } from "../types";
import LineIconButton from "./LineIconButton.vue";
import PromptDialog, { type PromptRequest } from "./PromptDialog.vue";
import RichText from "./RichText.vue";
import StringList from "./StringList.vue";
import VisibilityToggle from "./VisibilityToggle.vue";

const entry = defineModel<Entry>({ required: true });
const { path } = defineProps<{
  /** Field path of the entry, e.g. "sections.1.items.3". */ path: string;
}>();
const emit = defineEmits<{ remove: []; duplicate: [] }>();

// New (blank) entries open ready for typing; existing ones start collapsed.
const open = shallowRef(!entry.value.title && !entry.value.subtitle);
useOpenOnReveal(() => path, open);
// An entry without a title (an organization line only) goes by its subtitle.
const heading = computed(
  () =>
    entry.value.title || richToText(entry.value.subtitle) || "Untitled entry",
);
const shown = useSearchCard(() => entry.value, () => heading.value, open);
const template = useTemplate();
/** Index of the slot that adds an icon. */
const iconCount = computed(() => entry.value.icons?.length ?? 0);

const style = useStyle();
const prompt = shallowRef<PromptRequest | null>(null);
/** The address when the whole subtitle is one link. */
const subtitleUrl = computed(
  () => /^\[[^\]]+\]\(([^)\s]+)\)$/.exec(entry.value.subtitle.trim())?.[1],
);

/** Links in text print as plain text in the PDF (style.plainLinks). */
const plainLinks = computed(() => !!style()?.plainLinks);

/** Links the whole subtitle, or edits or removes its link. */
function editSubtitleLink() {
  const st = style();
  const url = subtitleUrl.value;
  prompt.value = {
    title: url ? "Edit link" : "Link the subtitle",
    message: url
      ? "Leave the address empty to remove the link."
      : "The whole subtitle becomes the link.",
    value: url ?? "",
    placeholder: "https://…",
    optional: true,
    confirmLabel: url ? "Save" : "Add link",
    // style.plainLinks is resume-wide; offered here, where links are made.
    check: st && {
      label:
        "Clickable in the PDF (applies to every link in this resume’s text)",
      value: !st.plainLinks,
    },
    run: (next, clickable) => {
      const text = richToText(entry.value.subtitle).trim();
      if (next && !text) throw new Error("Write the subtitle first.");
      if (/[\]\n]/.test(text))
        throw new Error("A linked subtitle can't contain ] or a line break.");
      if (st) st.plainLinks = clickable ? undefined : true;
      // The markup's link address can't hold spaces or ")".
      entry.value.subtitle = next
        ? `[${text}](${next.replace(/\s/g, encodeURIComponent).replace(/\)/g, "%29")})`
        : text;
    },
  };
}
</script>

<template>
  <div v-show="shown" class="entry" :class="{ open, 'is-hidden': entry.hidden }">
    <div class="entry-head">
      <span class="handle h-item" title="Drag to reorder" aria-hidden="true"
        >⠿</span
      >
      <button
        class="toggle"
        type="button"
        :aria-expanded="open"
        @click="open = !open"
      >
        <span class="title">{{ heading }}</span>
        <span class="date">{{ entry.date }}</span>
      </button>
      <VisibilityToggle v-model="entry.hidden" name="entry" />
      <button
        class="icon-btn"
        type="button"
        title="Duplicate entry"
        @click="emit('duplicate')"
      >
        ⧉
      </button>
      <button
        class="icon-btn danger"
        type="button"
        title="Delete entry"
        @click="emit('remove')"
      >
        ×
      </button>
    </div>
    <div v-if="open" class="entry-body">
      <label class="field">
        <span class="field-label">Title</span>
        <input
          v-model="entry.title"
          :data-path="`${path}.title`"
          class="input"
          placeholder="Job title or school"
        />
      </label>
      <label class="field">
        <span class="field-label">Dates</span>
        <input
          v-model="entry.date"
          :data-path="`${path}.date`"
          class="input"
          placeholder="JAN 2021 – PRESENT"
        />
      </label>
      <div v-if="hasFeature(template, 'entryIcons')" class="field wide">
        <span class="field-label">Icons beside the title</span>
        <div class="icons">
          <LineIconButton
            v-for="(icon, k) in entry.icons"
            :key="k"
            :icon="icon"
            :data-path="`${path}.icons.${k}`"
            @pick="(next) => setEntryIcon(entry, k, next)"
          />
          <LineIconButton
            :data-path="`${path}.icons.${iconCount}`"
            @pick="(next) => setEntryIcon(entry, iconCount, next)"
          />
        </div>
      </div>
      <div class="field">
        <span class="field-label">Subtitle</span>
        <div class="subtitle-box">
          <RichText
            v-model="entry.subtitle"
            :data-path="`${path}.subtitle`"
            placeholder="Organization or degree"
            aria-label="Subtitle"
          />
          <button
            type="button"
            class="link-btn"
            :aria-pressed="!!subtitleUrl"
            :aria-label="
              subtitleUrl ? 'Edit subtitle link' : 'Link the subtitle'
            "
            :title="
              subtitleUrl
                ? `Linked to ${subtitleUrl}${plainLinks ? ' (not clickable in the PDF)' : ''}`
                : 'Link the subtitle'
            "
            @click="editSubtitleLink"
          >
            <LinkOff v-if="subtitleUrl && plainLinks" :size="14" />
            <Link v-else :size="14" />
          </button>
        </div>
        <PromptDialog v-model="prompt" />
      </div>
      <label class="field">
        <span class="field-label">Location</span>
        <input
          v-model="entry.location"
          :data-path="`${path}.location`"
          class="input"
          placeholder="City, ST"
        />
      </label>
      <div class="field wide">
        <span class="field-label">Bullets</span>
        <StringList
          v-model="entry.bullets"
          :path="`${path}.bullets`"
          add-label="Bullet"
          rich
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.entry {
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--panel);
}

.entry.open {
  border-color: #bcc3cd;
}

.entry-head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 3px 4px 3px 8px;
}

.toggle {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 4px 2px;
  border: 0;
  background: none;
  text-align: left;
  cursor: pointer;
}

.title {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.date {
  margin-left: auto;
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
}

.is-hidden .toggle {
  opacity: 0.45;
}

.subtitle-box {
  position: relative;
  display: flex;
}

.subtitle-box :deep(.rt-editable) {
  padding-right: 30px;
}

.link-btn {
  position: absolute;
  top: 50%;
  right: 4px;
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: var(--radius);
  background: transparent;
  color: var(--faint);
  cursor: pointer;
  transform: translateY(-50%);
}

.link-btn:hover {
  background: var(--sunken);
  color: var(--ink);
}

.link-btn[aria-pressed="true"] {
  color: var(--accent);
}

.entry-body {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 10px;
  padding: 4px 12px 12px 30px;
}

.wide {
  grid-column: 1 / -1;
}

.icons {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
}
</style>
