<script setup lang="ts">
import { computed, nextTick, shallowRef, useTemplateRef, watch } from "vue";
import { useMenu } from "../composables/useMenu";
import { formatRelative } from "../format";
import type { DocSummary } from "../types";

const props = defineProps<{
  resumes: DocSummary[];
  current: string | null;
}>();

const emit = defineEmits<{
  /** The menu opened; refresh the list. */
  open: [];
  select: [id: string];
  /** With a name: create it now. Without: ask for one. */
  create: [name?: string];
  import: [];
  duplicate: [];
  rename: [];
  star: [id: string, starred: boolean];
  applied: [id: string, applied: boolean];
  remove: [];
}>();

const root = useTemplateRef<HTMLElement>("root");
const open = useMenu(root);
const filterInput = useTemplateRef<HTMLInputElement>("filter");
const query = shallowRef("");

const name = computed(() => query.value.trim());
const currentApplied = computed(() => props.resumes.find((r) => r.id === props.current)?.applied);
const matches = computed(() => {
  const q = name.value.toLowerCase();
  return q ? props.resumes.filter((r) => r.id.toLowerCase().includes(q)) : props.resumes;
});
const canCreate = computed(
  () =>
    name.value !== "" &&
    !props.resumes.some((r) => r.id.toLowerCase() === name.value.toLowerCase()),
);

watch(open, async (isOpen) => {
  if (!isOpen) return;
  query.value = "";
  emit("open");
  await nextTick();
  filterInput.value?.focus();
});

/** Enter opens the first match, else creates a resume with the typed name. */
function onEnter() {
  const first = matches.value[0];
  if (first) choose(() => emit("select", first.id));
  else if (canCreate.value) choose(() => emit("create", name.value));
}

function choose(action: () => void) {
  open.value = false;
  action();
}
</script>

<template>
  <div ref="root" class="resume-menu">
    <button
      class="switcher"
      type="button"
      aria-haspopup="menu"
      :aria-expanded="open"
      @click="open = !open"
    >
      <span class="name">{{ current ?? "Resume" }}</span>
      <svg class="caret" viewBox="0 0 10 10" aria-hidden="true">
        <path d="M2 3.5 5 6.5 8 3.5" />
      </svg>
    </button>

    <div v-if="open" class="menu" role="menu">
      <input
        ref="filter"
        v-model="query"
        class="filter"
        type="text"
        placeholder="Find or create a resume…"
        aria-label="Find or create a resume"
        spellcheck="false"
        autocomplete="off"
        @keydown.enter.prevent="onEnter"
      />
      <div class="list">
        <div v-for="r in matches" :key="r.id" class="row">
          <button
            class="item resume"
            type="button"
            role="menuitemradio"
            :aria-checked="r.id === current"
            @click="choose(() => emit('select', r.id))"
          >
            <span class="check" aria-hidden="true">{{ r.id === current ? "✓" : "" }}</span>
            <span class="resume-name">{{ r.id }}</span>
            <span v-if="r.applied" class="applied" :title="`Applied ${r.applied}`">Applied</span>
            <span class="modified" :title="new Date(r.modified).toLocaleString()">{{
              formatRelative(r.modified)
            }}</span>
          </button>
          <button
            class="star"
            type="button"
            :aria-pressed="!!r.starred"
            :aria-label="`Star ${r.id}`"
            :title="r.starred ? 'Unstar' : 'Star: keep at the top'"
            @click="emit('star', r.id, !r.starred)"
          >
            {{ r.starred ? "★" : "☆" }}
          </button>
        </div>
        <button
          v-if="canCreate"
          class="item"
          type="button"
          role="menuitem"
          @click="choose(() => emit('create', name))"
        >
          <span class="check" aria-hidden="true">+</span>
          <span class="resume-name">Create “{{ name }}”</span>
        </button>
      </div>
      <hr class="rule" />
      <button class="item" type="button" role="menuitem" @click="choose(() => emit('create'))">
        New resume…
      </button>
      <button class="item" type="button" role="menuitem" @click="choose(() => emit('import'))">
        Import JSON…
      </button>
      <template v-if="current">
        <button class="item" type="button" role="menuitem" @click="choose(() => emit('duplicate'))">
          Duplicate…
        </button>
        <button class="item" type="button" role="menuitem" @click="choose(() => emit('rename'))">
          Rename…
        </button>
        <button
          class="item"
          type="button"
          role="menuitem"
          :title="currentApplied ? `Applied ${currentApplied}` : undefined"
          @click="choose(() => emit('applied', current!, !currentApplied))"
        >
          {{ currentApplied ? "Mark as open" : "Mark as applied" }}
        </button>
        <button
          class="item danger"
          type="button"
          role="menuitem"
          @click="choose(() => emit('remove'))"
        >
          Delete…
        </button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.resume-menu {
  position: relative;
  min-width: 0;
}

.switcher {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 280px;
  padding: 3px 8px;
  margin-left: -8px;
  border: 0;
  border-radius: var(--radius);
  background: none;
  cursor: pointer;
}

.switcher:hover,
.switcher[aria-expanded="true"] {
  background: var(--sunken);
}

.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 15px;
  font-weight: 700;
  color: var(--accent);
}

.caret {
  flex: none;
  width: 10px;
  height: 10px;
  fill: none;
  stroke: var(--faint);
  stroke-width: 1.6;
}

.menu {
  position: absolute;
  top: calc(100% + 4px);
  left: -8px;
  z-index: 20;
  width: min(440px, calc(100vw - 16px));
  padding: 4px;
  border: 1px solid var(--rule);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: 0 8px 28px rgb(0 0 0 / 0.14);
}

.filter {
  width: 100%;
  margin-bottom: 4px;
  padding: 6px 8px;
  border: 1px solid var(--rule);
  border-radius: 4px;
  background: var(--panel);
  font: inherit;
}

.list {
  max-height: 50vh;
  overflow-y: auto;
}

.item {
  display: flex;
  align-items: baseline;
  gap: 8px;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: 4px;
  background: none;
  text-align: left;
  cursor: pointer;
}

.item:hover {
  background: var(--sunken);
}

.row {
  display: flex;
  align-items: center;
}

.row .item {
  flex: 1;
  min-width: 0;
}

.star {
  flex: none;
  /* clear of the list's overlay scrollbar, which takes the clicks */
  margin-right: 10px;
  padding: 2px 6px;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--faint);
  font-size: 14px;
  line-height: 1;
  cursor: pointer;
}

.star:hover {
  background: var(--sunken);
}

.star[aria-pressed="true"] {
  color: var(--accent);
}

.item.danger {
  color: var(--error);
}

.check {
  flex: none;
  width: 12px;
  color: var(--accent);
}

.resume-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resume[aria-checked="true"] .resume-name {
  font-weight: 600;
}

.applied {
  flex: none;
  padding: 0 5px;
  border-radius: 3px;
  background: var(--sunken);
  color: var(--faint);
  font-size: 11px;
}

.modified {
  flex: none;
  color: var(--faint);
  font-size: 12px;
}

.rule {
  margin: 4px 0;
  border: 0;
  border-top: 1px solid var(--rule);
}
</style>
