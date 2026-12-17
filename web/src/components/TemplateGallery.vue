<script setup lang="ts">
import { computed, onUnmounted, reactive, watch } from "vue";
import { api } from "../api";
import type { ResumeDoc, Style } from "../types";

/** A named look: a template and every style setting, applied all at once. */
interface Preset {
  name: string;
  description: string;
  style: Style;
}

const PRESETS: Preset[] = [
  {
    name: "Classic",
    description: "Helvetica Neue, plum accent, dotted leaders and diamond bullets.",
    style: {
      accent: "#7a1a4a",
      font: "Helvetica Neue",
      fontSize: 9.5,
      margin: 0.6,
      leader: "dotted",
      bullet: "diamond",
      paragraphMarker: "chevron",
    },
  },
  {
    name: "Classic Source",
    description:
      "Classic in Source Sans 3: a warmer, more readable sans, slightly larger to match.",
    style: {
      accent: "#7a1a4a",
      font: "Source Sans 3",
      fontSize: 10,
      margin: 0.6,
      leader: "dotted",
      bullet: "diamond",
      paragraphMarker: "chevron",
    },
  },
  {
    name: "Classic Bike",
    description: "Classic with a faint vintage road bike behind the top-right corner.",
    style: {
      template: "classic-bike",
      accent: "#7a1a4a",
      font: "Helvetica Neue",
      fontSize: 9.5,
      margin: 0.6,
      leader: "dotted",
      bullet: "diamond",
      paragraphMarker: "chevron",
    },
  },
  {
    name: "Classic Source Bike",
    description: "Classic Source with a faint vintage road bike behind the top-right corner.",
    style: {
      template: "classic-bike",
      accent: "#7a1a4a",
      font: "Source Sans 3",
      fontSize: 10,
      margin: 0.6,
      leader: "dotted",
      bullet: "diamond",
      paragraphMarker: "chevron",
    },
  },
  {
    name: "Julia",
    description: "Quicksand with Source Sans headings, gray accent, entry icons and legends.",
    style: {
      template: "julia",
      accent: "#9c9a9b",
      font: "Quicksand",
      fontSize: 8.8,
      margin: 0.4,
      leader: "none",
      bullet: "none",
      paragraphMarker: "none",
    },
  },
  {
    name: "Navy Serif",
    description: "Georgia, navy accent, roomy margins and disc bullets.",
    style: {
      accent: "#1f3a5f",
      font: "Georgia",
      fontSize: 10,
      margin: 0.75,
      leader: "dotted",
      bullet: "disc",
      paragraphMarker: "none",
    },
  },
  {
    name: "Modern",
    description: "Avenir Next, teal accent, solid leaders and square bullets.",
    style: {
      accent: "#0f6b63",
      font: "Avenir Next",
      fontSize: 9.5,
      margin: 0.6,
      leader: "solid",
      bullet: "square",
      paragraphMarker: "none",
    },
  },
  {
    name: "Minimal",
    description: "Helvetica in charcoal, no leaders, plain disc bullets.",
    style: {
      accent: "#333333",
      font: "Helvetica",
      fontSize: 9.5,
      margin: 0.7,
      leader: "none",
      bullet: "disc",
      paragraphMarker: "none",
    },
  },
  {
    name: "Elegant",
    description: "Palatino, claret accent, dashed leaders and four-diamond bullets.",
    style: {
      accent: "#7b2234",
      font: "Palatino",
      fontSize: 10,
      margin: 0.7,
      leader: "dashed",
      bullet: "diamonds",
      paragraphMarker: "chevron",
    },
  },
  {
    name: "Julia Blue",
    description: "The Julia layout in Source Sans 3 with a slate-blue accent.",
    style: {
      template: "julia",
      accent: "#2f5d7c",
      font: "Source Sans 3",
      fontSize: 9,
      margin: 0.45,
      leader: "none",
      bullet: "none",
      paragraphMarker: "none",
    },
  },
];

const style = defineModel<Style>({ required: true });
const props = defineProps<{ doc: ResumeDoc }>();

const KEYS = [
  "template",
  "accent",
  "font",
  "fontSize",
  "margin",
  "leader",
  "bullet",
  "paragraphMarker",
] as const;
const active = computed(() =>
  PRESETS.find((p) => KEYS.every((k) => (p.style[k] ?? "") === (style.value[k] ?? ""))),
);

function apply(p: Preset) {
  // Classic is stored as no `template` key.
  style.value = { ...p.style, template: p.style.template || undefined };
}

// Thumbnails: the resume's first page in each preset, redrawn when its content changes.
const thumbs = reactive<Record<string, string>>({});
let abort: AbortController | undefined;
let timer: ReturnType<typeof setTimeout> | undefined;

function draw() {
  abort?.abort();
  const ctrl = (abort = new AbortController());
  for (const p of PRESETS) {
    api.thumbnail(JSON.stringify({ ...props.doc, style: p.style }), ctrl.signal).then(
      (svg) => {
        if (ctrl.signal.aborted) return;
        if (thumbs[p.name]) URL.revokeObjectURL(thumbs[p.name]);
        thumbs[p.name] = URL.createObjectURL(new Blob([svg], { type: "image/svg+xml" }));
      },
      (e) => ctrl.signal.aborted || console.error(`Drawing the ${p.name} thumbnail failed.`, e),
    );
  }
}

// The content without its style: style edits don't change the thumbnails.
watch(
  () => {
    const { style: _, ...content } = props.doc;
    return JSON.stringify(content);
  },
  (_, old) => {
    clearTimeout(timer);
    if (old === undefined) draw();
    else timer = setTimeout(draw, 800);
  },
  { immediate: true },
);

onUnmounted(() => {
  clearTimeout(timer);
  abort?.abort();
  for (const url of Object.values(thumbs)) URL.revokeObjectURL(url);
});
</script>

<template>
  <div class="gallery">
    <button
      v-for="p in PRESETS"
      :key="p.name"
      type="button"
      class="card"
      :class="{ active: active === p }"
      :title="p.description"
      :aria-pressed="active === p"
      @click="apply(p)"
    >
      <span class="thumb">
        <img v-if="thumbs[p.name]" :src="thumbs[p.name]" alt="" />
        <span v-else class="loading" />
      </span>
      <span class="name">{{ p.name }}</span>
    </button>
  </div>
</template>

<style scoped>
.gallery {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
  gap: 10px;
}

.card {
  display: grid;
  gap: 5px;
  padding: 6px;
  border: 1px solid transparent;
  border-radius: var(--radius);
  background: transparent;
  cursor: pointer;
  font-size: 12px;
}

.card:hover {
  background: color-mix(in srgb, var(--accent) 6%, transparent);
}

.card.active {
  border-color: var(--accent);
  background: color-mix(in srgb, var(--accent) 10%, transparent);
}

.thumb {
  display: block;
  aspect-ratio: 8.5 / 11;
  overflow: hidden;
  border-radius: 3px;
  background: white;
  box-shadow: 0 1px 4px rgb(0 0 0 / 0.18);
}

.thumb img {
  display: block;
  width: 100%;
  height: auto;
}

.loading {
  display: block;
  height: 100%;
  background: linear-gradient(90deg, #fff, #eef0f3, #fff);
  background-size: 200% 100%;
  animation: shimmer 1.2s infinite linear;
}

@keyframes shimmer {
  to {
    background-position: -200% 0;
  }
}

.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
