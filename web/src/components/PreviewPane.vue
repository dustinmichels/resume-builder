<script setup lang="ts">
import markdownit from "markdown-it";
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from "vue";
import { describe, getAt, resolves } from "../fieldPath";
import type { Check, Column, FieldBox, PageDoc, Preview } from "../types";
import FieldEditor from "./FieldEditor.vue";

// Defaults keep rendering safe for v-html: raw HTML is escaped and
// javascript:/vbscript:/file:/data: links are dropped.
const md = markdownit();
const renderLinkOpen =
  md.renderer.rules.link_open ??
  ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options));
md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  // Open resume links in a new tab instead of navigating away from the editor.
  tokens[idx].attrSet("target", "_blank");
  tokens[idx].attrSet("rel", "noopener noreferrer");
  return renderLinkOpen(tokens, idx, options, env, self);
};

const { preview, pending, error, doc, label, a11yChecks, a11yError, linkChecks, linkError } =
  defineProps<{
    preview: Preview | null;
    pending: boolean;
    error: string | null;
    /** Edited in place by clicking values on the Page tab. */
    doc: PageDoc | null;
    /** What the document is, e.g. "Resume" or "Cover letter". */
    label: string;
    /** Screen-reader checks of the PDF's tags, null while the first answer is pending. */
    a11yChecks: Check[] | null;
    a11yError: string | null;
    /** Web link requests, null while the first answer is pending. */
    linkChecks: Check[] | null;
    linkError: string | null;
  }>();
const emit = defineEmits<{
  /** A value was opened for editing on the Page tab, by click, Tab or adding an item. */
  select: [path: string];
}>();

type Tab = "page" | "text" | "markdown" | "checks";
const tab = shallowRef<Tab>("page");
const textMode = shallowRef<"raw" | "layout">("raw");
const markdownMode = shallowRef<"rendered" | "source">("rendered");

const markdownHtml = computed(() => md.render(preview?.markdown ?? ""));

const checks = computed<Check[]>(() => {
  if (!preview) return [];
  const a11y: Check[] = a11yError
    ? [{ group: "Screen readers", level: "info", title: "Tags not checked", detail: a11yError }]
    : (a11yChecks ?? [{ group: "Screen readers", level: "info", title: "Checking tags…" }]);
  const web: Check[] = linkError
    ? [{ group: "Links", level: "info", title: "Web links not checked", detail: linkError }]
    : (linkChecks ?? [{ group: "Links", level: "info", title: "Checking web links…" }]);
  return [...preview.checks, ...a11y, ...web];
});

const issues = computed(() =>
  checks.value.filter((c) => c.level === "warn" || c.level === "error"),
);

const GROUPS: Record<Check["group"], string> = {
  Parsers: "What applicant tracking systems get from the text layer.",
  "Screen readers": "What assistive technology gets from the PDF’s tags.",
  Links: "Whether links open, from the PDF and on the web.",
  Dates: "Whether entries run newest first and their dates add up.",
};

// Grouped by audience, each group by severity.
const SEVERITY = { error: 0, warn: 1, info: 2, ok: 3 } as const;
const checkGroups = computed(() =>
  (Object.keys(GROUPS) as Check["group"][])
    .map((name) => ({
      name,
      about: GROUPS[name],
      checks: checks.value
        .filter((c) => c.group === name)
        .sort((a, b) => SEVERITY[a.level] - SEVERITY[b.level]),
    }))
    .filter((g) => g.checks.length > 0),
);

const textPages = computed(() => {
  const text = textMode.value === "raw" ? preview?.text : preview?.layoutText;
  return (text ?? "").split("\f").filter((p) => p.trim() !== "");
});

const ICONS = { ok: "✓", info: "i", warn: "!", error: "✕" } as const;

// ── Click-to-edit on the Page tab ───────────────────────────────────────────
// Each rendered value gets a transparent target over the page image; clicking
// one opens a FieldEditor card that writes straight into `doc`.

/** US Letter in points; field boxes are measured from the page's top-left. */
const PAGE_W = 612;
const PAGE_H = 792;
const CARD_GAP = 6;

/** A length in points as a CSS percentage of the page's `size`. */
const pct = (points: number, size: number) => `${(points / size) * 100}%`;

function groupBy<T, K>(items: readonly T[], key: (item: T) => K): Map<K, T[]> {
  const groups = new Map<K, T[]>();
  for (const item of items) {
    const k = key(item);
    const group = groups.get(k);
    if (group) group.push(item);
    else groups.set(k, [item]);
  }
  return groups;
}

const fieldsByPage = computed(() => groupBy(preview?.fields ?? [], (f) => f.page));

/** Field paths in page order, for Tab and Shift+Tab. */
const fieldOrder = computed(() => [...new Set((preview?.fields ?? []).map((f) => f.path))]);

function boxStyle(f: FieldBox) {
  return {
    left: pct(f.x, PAGE_W),
    top: pct(f.y, PAGE_H),
    width: pct(f.w, PAGE_W),
    height: pct(f.h, PAGE_H),
  };
}

// ── Column dividers on the Page tab ─────────────────────────────────────────
// Between adjacent columns of a side-by-side section, a handle in the middle
// of the gap moves where the next column starts. Dropping it sets the left
// column's `width`, and the right one's unless it's last, so its right edge
// stays put. Double-clicking clears both, so the columns hug their content.

interface Divider {
  /** The cells on either side, in the same section and on page `page`. */
  left: FieldBox;
  right: FieldBox;
  page: number;
  /** Whether `right` is the section's last column, which always takes the rest. */
  rightIsLast: boolean;
  /** The section's line: left edge and width, in points. */
  lineX: number;
  lineW: number;
  /** Half the gap between the cells; the handle sits in its middle. */
  half: number;
  top: number;
  bottom: number;
}

/** The narrowest a column can be dragged, as a share of the line. */
const MIN_SHARE = 0.1;

const dividers = computed(() => {
  const bySection = groupBy(preview?.columns ?? [], (cell) =>
    cell.path.replace(/\.columns\.\d+$/, ""),
  );
  const out: Divider[] = [];
  // Cells come in document order, which is left to right.
  for (const cells of bySection.values()) {
    const first = cells[0]!;
    const last = cells.at(-1)!;
    if (cells.length < 2 || cells.some((c) => c.page !== first.page)) continue;
    const top = Math.min(...cells.map((c) => c.y));
    const bottom = Math.max(...cells.map((c) => c.y + c.h));
    for (let i = 0; i + 1 < cells.length; i++) {
      const left = cells[i]!;
      const right = cells[i + 1]!;
      out.push({
        left,
        right,
        page: first.page,
        rightIsLast: right === last,
        lineX: first.x,
        lineW: last.x + last.w - first.x,
        half: (right.x - left.x - left.w) / 2,
        top,
        bottom,
      });
    }
  }
  return out;
});

const dividersByPage = computed(() => groupBy(dividers.value, (d) => d.page));

/** A divider being dragged, or dropped and waiting for the render that moves it there. */
const held = shallowRef<{ path: string; x: number; from: number; dragging: boolean } | null>(null);
watch([() => preview, () => doc], () => {
  held.value = null;
});

/** The drag in progress on `d`, if any. */
function dragOf(d: Divider) {
  const h = held.value;
  return h?.dragging && h.path === d.left.path ? h : null;
}

function dividerX(d: Divider) {
  return held.value?.path === d.left.path ? held.value.x : d.left.x + d.left.w + d.half;
}

function clampDivider(d: Divider, x: number) {
  const min = d.left.x + MIN_SHARE * d.lineW + d.half;
  const max = d.right.x + d.right.w - MIN_SHARE * d.lineW - d.half;
  return min > max ? dividerX(d) : Math.min(max, Math.max(min, x));
}

function dividerStyle(d: Divider) {
  return {
    left: pct(dividerX(d), PAGE_W),
    top: pct(d.top, PAGE_H),
    height: pct(d.bottom - d.top, PAGE_H),
  };
}

function columnOf(path: string): Column | undefined {
  return doc ? (getAt(doc, path) as Column | undefined) : undefined;
}

function dividerLabel(d: Divider) {
  const name = (path: string) => columnOf(path)?.title || "untitled column";
  return `Divider between ${name(d.left.path)} and ${name(d.right.path)}`;
}

/** Writes the widths that put the divider at `x`; a no-op when it didn't move. */
function moveDivider(d: Divider, x: number, from: number) {
  const left = columnOf(d.left.path);
  const right = columnOf(d.right.path);
  if (!left || !right || x === from) return;
  const share = (w: number) => Math.round((w / d.lineW) * 1000) / 1000;
  left.width = share(x - d.half - d.left.x);
  if (!d.rightIsLast) right.width = share(d.right.x + d.right.w - x - d.half);
}

function resetDivider(d: Divider) {
  held.value = null;
  const left = columnOf(d.left.path);
  const right = columnOf(d.right.path);
  if (left) delete left.width;
  if (right && !d.rightIsLast) delete right.width;
}

function dragStart(d: Divider, e: PointerEvent) {
  if (e.button !== 0) return;
  e.preventDefault(); // no text selection or native drag, which would cancel the pointer
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  const x = dividerX(d);
  held.value = { path: d.left.path, x, from: x, dragging: true };
}

function dragMove(d: Divider, e: PointerEvent) {
  const h = dragOf(d);
  if (!h) return;
  const page = (e.currentTarget as HTMLElement).parentElement!.getBoundingClientRect();
  held.value = { ...h, x: clampDivider(d, ((e.clientX - page.left) / page.width) * PAGE_W) };
}

function dragEnd(d: Divider) {
  const h = dragOf(d);
  if (!h) return;
  held.value = { ...h, dragging: false };
  moveDivider(d, h.x, h.from);
}

/** Arrow keys move the divider by 1% of the line, 5% with Shift. */
function nudge(d: Divider, e: KeyboardEvent) {
  if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
  e.preventDefault();
  const dir = e.key === "ArrowLeft" ? -1 : 1;
  const from = dividerX(d);
  const x = clampDivider(d, from + dir * (e.shiftKey ? 0.05 : 0.01) * d.lineW);
  held.value = { path: d.left.path, x, from, dragging: false };
  moveDivider(d, x, from);
}

const activePath = shallowRef<string | null>(null);
/** Bumped on every switch so the editor remounts and focuses the new value. */
const editorKey = shallowRef(0);
/** The active field's last known box, kept while a new empty item has none yet. */
const anchor = shallowRef<FieldBox | null>(null);
const cardPos = shallowRef<{ left: number; top: number; above: boolean } | null>(null);

const scrollEl = useTemplateRef<HTMLElement>("scrollEl");
const pagesEl = useTemplateRef<HTMLElement>("pagesEl");
const cardEl = useTemplateRef<HTMLElement>("cardEl");
const editor = useTemplateRef<InstanceType<typeof FieldEditor>>("editor");

/** The union of a path's boxes on the first page it appears on. */
function boxOf(path: string): FieldBox | null {
  const boxes = preview?.fields.filter((f) => f.path === path) ?? [];
  const page = boxes[0]?.page;
  if (page === undefined) return null;
  const same = boxes.filter((b) => b.page === page);
  const x = Math.min(...same.map((b) => b.x));
  const y = Math.min(...same.map((b) => b.y));
  const w = Math.max(...same.map((b) => b.x + b.w)) - x;
  const h = Math.max(...same.map((b) => b.y + b.h)) - y;
  return { path, page, x, y, w, h };
}

watch(
  () => activePath.value && boxOf(activePath.value),
  (box) => {
    if (box) anchor.value = box;
  },
);
watch(activePath, (path) => {
  if (path) emit("select", path);
});

function navigate(path: string) {
  activePath.value = path;
  editorKey.value++;
}

function open(path: string) {
  if (path === activePath.value) editor.value?.focus();
  else navigate(path);
}

function close() {
  activePath.value = null;
  anchor.value = null;
  cardPos.value = null;
}

function step(direction: 1 | -1) {
  const order = fieldOrder.value;
  if (!order.length) return;
  let next = order.indexOf(activePath.value ?? "");
  if (next >= 0) {
    next += direction;
  } else {
    // A new empty item has no box yet; it sits right after the anchor's field.
    next = anchor.value ? order.indexOf(anchor.value.path) : -1;
    if (direction > 0) next++;
  }
  navigate(order[(next + order.length) % order.length]!);
}

// Another resume, another tab, or a sidebar change that removed the value.
watch([() => doc, tab], close);
watch(
  () => activePath.value !== null && !(doc && resolves(doc, activePath.value)),
  (stale) => {
    if (stale) close();
  },
);

/**
 * Positions the card just below the anchor box, or above it when it would
 * run past the bottom of the scroll viewport. `reposition` (a new field)
 * also scrolls the field into view and re-decides above/below; otherwise the
 * card keeps its side so it doesn't jump while the page re-renders.
 */
function place(reposition: boolean) {
  const pages = pagesEl.value;
  const scroller = scrollEl.value;
  const box = anchor.value;
  if (!pages || !scroller || !box) return;
  const page = pages.querySelectorAll<HTMLElement>(":scope > .page")[box.page - 1];
  if (!page) return;
  const scaleY = page.offsetHeight / PAGE_H;
  const left = page.offsetLeft + box.x * (page.offsetWidth / PAGE_W);
  const top = page.offsetTop + box.y * scaleY;
  const height = box.h * scaleY;
  const card = cardEl.value;
  let above = cardPos.value?.above ?? false;
  if (reposition) {
    const view = scroller.getBoundingClientRect();
    let viewTop = pages.getBoundingClientRect().top + top;
    if (viewTop < view.top || viewTop + height > view.bottom) {
      scroller.scrollTop += viewTop - view.top - view.height / 3;
      viewTop = pages.getBoundingClientRect().top + top;
    }
    const cardHeight = card?.offsetHeight || 160;
    above =
      viewTop + height + CARD_GAP + cardHeight > view.bottom &&
      viewTop - CARD_GAP - cardHeight >= view.top;
  }
  const maxLeft = pages.clientWidth - (card?.offsetWidth || 380);
  cardPos.value = {
    left: Math.max(0, Math.min(left, maxLeft)),
    top: above ? top - CARD_GAP : top + height + CARD_GAP,
    above,
  };
}

watch([anchor, editorKey], ([, key], [, oldKey]) => place(key !== oldKey), { flush: "post" });

watch(pagesEl, (el, _old, onCleanup) => {
  if (!el) return;
  const observer = new ResizeObserver(() => place(false));
  observer.observe(el);
  onCleanup(() => observer.disconnect());
});

const cardStyle = computed(() => {
  const pos = cardPos.value;
  if (!pos) return undefined;
  return {
    left: `${pos.left}px`,
    top: `${pos.top}px`,
    transform: pos.above ? "translateY(-100%)" : undefined,
  };
});

function onPointerDown(e: PointerEvent) {
  if (!activePath.value) return;
  const target = e.target as Element;
  if (cardEl.value?.contains(target) || target.closest?.(".hit")) return;
  close();
}
onMounted(() => document.addEventListener("pointerdown", onPointerDown, true));
onBeforeUnmount(() => document.removeEventListener("pointerdown", onPointerDown, true));
</script>

<template>
  <div class="pane">
    <div class="bar">
      <div class="tabs" role="tablist">
        <button role="tab" :aria-selected="tab === 'page'" class="tab" @click="tab = 'page'">
          Page
        </button>
        <button role="tab" :aria-selected="tab === 'text'" class="tab" @click="tab = 'text'">
          What machines read
        </button>
        <button
          role="tab"
          :aria-selected="tab === 'markdown'"
          class="tab"
          @click="tab = 'markdown'"
        >
          Markdown
        </button>
        <button role="tab" :aria-selected="tab === 'checks'" class="tab" @click="tab = 'checks'">
          Checks
          <span v-if="preview" class="badge" :class="issues.length ? 'bad' : 'good'">
            {{ issues.length || "✓" }}
          </span>
        </button>
      </div>
      <span class="status" role="status">
        <template v-if="pending">Rendering…</template>
        <template v-else-if="preview"
          >{{ preview.pages.length }} {{ preview.pages.length === 1 ? "page" : "pages" }}</template
        >
      </span>
    </div>

    <div v-if="error" class="render-error" role="alert">
      <strong>The {{ label.toLowerCase() }} didn’t render.</strong> The preview shows the last good
      version.
      <pre>{{ error }}</pre>
    </div>
    <div v-if="preview?.warnings.length" class="render-warnings">
      <strong>Typst warnings</strong>
      <pre>{{ preview.warnings.join("\n") }}</pre>
    </div>

    <div class="stage">
      <div v-if="pending" class="spinner" aria-hidden="true"></div>
      <div ref="scrollEl" class="scroll" :class="{ dim: pending }">
        <div v-if="!preview && !error" class="empty">Rendering the first preview…</div>

        <div v-else-if="tab === 'page'" ref="pagesEl" class="pages">
          <div v-for="(url, i) in preview?.pages" :key="i" class="page">
            <img :src="url" class="page-img" :alt="`${label} page ${i + 1}`" />
            <template v-if="doc">
              <div
                v-for="(field, j) in fieldsByPage.get(i + 1)"
                :key="j"
                class="hit"
                :class="{ active: field.path === activePath }"
                :style="boxStyle(field)"
                :title="describe(doc, field.path)"
                @mousedown.prevent
                @click="open(field.path)"
              />
              <div
                v-for="d in dividersByPage.get(i + 1)"
                :key="d.left.path"
                class="divider"
                :class="{ dragging: dragOf(d) }"
                :style="dividerStyle(d)"
                role="separator"
                aria-orientation="vertical"
                tabindex="0"
                :aria-label="dividerLabel(d)"
                :aria-valuenow="Math.round(((dividerX(d) - d.lineX) / d.lineW) * 100)"
                aria-valuemin="0"
                aria-valuemax="100"
                title="Drag to move the divider; double-click to fit the columns to their content"
                @pointerdown="dragStart(d, $event)"
                @pointermove="dragMove(d, $event)"
                @pointerup="dragEnd(d)"
                @pointercancel="held = null"
                @dblclick="resetDivider(d)"
                @keydown="nudge(d, $event)"
              />
            </template>
          </div>
          <div
            v-if="doc && activePath"
            ref="cardEl"
            class="card"
            :class="{ placed: cardPos }"
            :style="cardStyle"
          >
            <FieldEditor
              ref="editor"
              :key="editorKey"
              :doc="doc"
              :path="activePath"
              @close="close"
              @navigate="navigate"
              @tab="step"
            />
          </div>
        </div>

        <div v-else-if="tab === 'text'" class="text-view">
          <div class="text-head">
            <p class="explain">
              The PDF’s text layer, extracted with <code>pdftotext</code>. This is what applicant
              tracking systems and other parsers start from.
            </p>
            <div class="seg" role="radiogroup" aria-label="Extraction mode">
              <button role="radio" :aria-checked="textMode === 'raw'" @click="textMode = 'raw'">
                Reading order
              </button>
              <button
                role="radio"
                :aria-checked="textMode === 'layout'"
                @click="textMode = 'layout'"
              >
                Layout
              </button>
            </div>
          </div>
          <template v-for="(page, i) in textPages" :key="i">
            <div class="page-break">Page {{ i + 1 }}</div>
            <pre class="text" :class="textMode">{{ page }}</pre>
          </template>
        </div>

        <div v-else-if="tab === 'markdown'" class="text-view">
          <div class="text-head">
            <p class="explain">The Markdown download, as a Markdown viewer shows it.</p>
            <div class="seg" role="radiogroup" aria-label="Markdown view">
              <button
                role="radio"
                :aria-checked="markdownMode === 'rendered'"
                @click="markdownMode = 'rendered'"
              >
                Rendered
              </button>
              <button
                role="radio"
                :aria-checked="markdownMode === 'source'"
                @click="markdownMode = 'source'"
              >
                Source
              </button>
            </div>
          </div>
          <article v-if="markdownMode === 'rendered'" class="markdown" v-html="markdownHtml" />
          <pre v-else class="text raw">{{ preview?.markdown }}</pre>
        </div>

        <div v-else class="checks">
          <section v-for="group in checkGroups" :key="group.name" class="check-group">
            <h3 class="group-title">{{ group.name }}</h3>
            <p class="explain">{{ group.about }}</p>
            <ul class="check-list">
              <li
                v-for="check in group.checks"
                :key="check.title"
                class="check"
                :class="check.level"
              >
                <span class="check-icon" aria-hidden="true">{{ ICONS[check.level] }}</span>
                <div>
                  <div class="check-title">{{ check.title }}</div>
                  <pre v-if="check.detail" class="check-detail">{{ check.detail }}</pre>
                </div>
              </li>
            </ul>
          </section>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.pane {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--pasteboard);
}

.bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 16px;
  border-bottom: 1px solid #c9cfd7;
  background: #e9ecef;
}

.tabs {
  display: flex;
  gap: 2px;
}

.tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 12px;
  border: 0;
  border-radius: var(--radius);
  background: transparent;
  color: var(--muted);
  cursor: pointer;
}

.tab:hover {
  color: var(--ink);
}

.tab[aria-selected="true"] {
  background: var(--panel);
  color: var(--ink);
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.08);
}

.badge {
  min-width: 18px;
  padding: 0 5px;
  border-radius: 9px;
  font-size: 11px;
  font-weight: 700;
  line-height: 18px;
  text-align: center;
  color: #fff;
}

.badge.good {
  background: var(--ok);
}

.badge.bad {
  background: var(--warn);
}

.status {
  font-size: 12px;
  color: var(--muted);
}

.render-error,
.render-warnings {
  margin: 12px 16px 0;
  padding: 10px 12px;
  border-radius: var(--radius);
  font-size: 13px;
}

.render-error {
  border: 1px solid color-mix(in srgb, var(--error) 40%, transparent);
  background: #fdf1f0;
  color: var(--error);
}

.render-warnings {
  border: 1px solid color-mix(in srgb, var(--warn) 35%, transparent);
  background: #fdf6ea;
  color: var(--warn);
}

.render-error pre,
.render-warnings pre {
  margin: 6px 0 0;
  white-space: pre-wrap;
  font-size: 12px;
}

.stage {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 24px;
}

/* Grey the content out while rendering, but never the field editor. */
.scroll :is(.empty, .page-img, .text-view, .checks) {
  transition:
    opacity 0.15s,
    filter 0.15s;
}

.scroll.dim :is(.empty, .page-img, .text-view, .checks) {
  opacity: 0.6;
  filter: grayscale(0.6);
}

/* Stays centered over the visible area however far the preview is scrolled. */
.spinner {
  position: absolute;
  top: 50%;
  left: 50%;
  z-index: 2;
  width: 36px;
  height: 36px;
  margin: -18px 0 0 -18px;
  border: 4px solid var(--rule);
  border-top-color: var(--accent);
  border-radius: 50%;
  background: var(--panel);
  /* A panel-colored halo keeps the ring readable over page text. */
  box-shadow:
    0 0 0 8px var(--panel),
    0 2px 14px 8px rgb(0 0 0 / 0.12);
  pointer-events: none;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.empty {
  color: var(--muted);
  text-align: center;
  padding-top: 80px;
}

.pages {
  position: relative;
  display: grid;
  justify-items: center;
  gap: 24px;
}

.page {
  position: relative;
  width: min(100%, 816px);
  aspect-ratio: 8.5 / 11;
  background: #fff;
  box-shadow:
    0 1px 2px rgb(0 0 0 / 0.12),
    0 8px 24px rgb(0 0 0 / 0.1);
}

.page-img {
  display: block;
  width: 100%;
  height: 100%;
}

/* Click-to-edit targets over each rendered value. */
.hit {
  position: absolute;
  border-radius: 2px;
  cursor: text;
}

.hit:hover {
  outline: 1px solid color-mix(in srgb, var(--accent) 55%, transparent);
  outline-offset: 2px;
  background: color-mix(in srgb, var(--accent) 5%, transparent);
}

.hit.active {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

/* Draggable divider between side-by-side columns: a wide grab area around a thin line. */
.divider {
  position: absolute;
  z-index: 1;
  width: 12px;
  transform: translateX(-50%);
  cursor: col-resize;
  touch-action: none;
}

.divider::before {
  content: "";
  position: absolute;
  inset: 0 auto 0 50%;
  border-left: 1px dashed color-mix(in srgb, var(--accent) 35%, transparent);
}

.divider:hover::before,
.divider:focus-visible::before,
.divider.dragging::before {
  border-left: 2px solid var(--accent);
  margin-left: -1px;
}

.divider:focus-visible {
  outline: none;
}

.card {
  position: absolute;
  z-index: 2;
  width: min(380px, 100%);
}

.card:not(.placed) {
  opacity: 0;
}

.text-view {
  max-width: 816px;
  margin: 0 auto;
}

.text-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 12px;
}

.explain {
  margin: 0;
  color: var(--muted);
  font-size: 13px;
}

.seg {
  display: flex;
  flex: none;
  padding: 2px;
  border-radius: var(--radius);
  background: #cfd5dc;
}

.seg button {
  padding: 3px 10px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  font-size: 12px;
  cursor: pointer;
}

.seg button[aria-checked="true"] {
  background: var(--panel);
}

.page-break {
  margin: 16px 0 6px;
  color: var(--muted);
  font-size: 12px;
}

.text {
  margin: 0;
  padding: 16px 20px;
  overflow-x: auto;
  border-radius: var(--radius);
  background: var(--panel);
  font:
    12px/1.55 ui-monospace,
    "SF Mono",
    Menlo,
    monospace;
  white-space: pre;
}

.text.raw {
  white-space: pre-wrap;
}

.markdown {
  padding: 28px 36px;
  border-radius: var(--radius);
  background: var(--panel);
  line-height: 1.55;
}

.markdown :deep(:is(h1, h2, h3)) {
  margin: 1.4em 0 0.5em;
  line-height: 1.25;
}

.markdown :deep(h1) {
  margin-top: 0;
  font-size: 26px;
}

.markdown :deep(h2) {
  padding-bottom: 4px;
  border-bottom: 1px solid var(--rule);
  font-size: 19px;
}

.markdown :deep(h3) {
  font-size: 15px;
}

.markdown :deep(:is(p, ul)) {
  margin: 0 0 0.8em;
}

.markdown :deep(ul) {
  padding-left: 1.4em;
}

.markdown :deep(a) {
  color: var(--accent);
}

.checks {
  max-width: 720px;
  margin: 0 auto;
  display: grid;
  gap: 24px;
}

.group-title {
  margin: 0 0 2px;
  font-size: 14px;
}

.check-group .explain {
  margin-bottom: 10px;
}

.check-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  gap: 8px;
}

.check {
  display: flex;
  gap: 12px;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--panel);
}

.check-icon {
  flex: none;
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  font-size: 12px;
  font-weight: 700;
  color: #fff;
}

.check.ok .check-icon {
  background: var(--ok);
}

.check.info .check-icon {
  background: var(--faint);
}

.check.warn .check-icon {
  background: var(--warn);
}

.check.error .check-icon {
  background: var(--error);
}

.check-title {
  font-weight: 600;
  padding-top: 1px;
}

.check-detail {
  margin: 6px 0 0;
  color: var(--muted);
  font:
    12px/1.5 ui-monospace,
    "SF Mono",
    Menlo,
    monospace;
  white-space: pre-wrap;
}
</style>
