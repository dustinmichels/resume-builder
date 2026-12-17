<script setup lang="ts">
import { onMounted, shallowRef, useTemplateRef } from "vue";
import { api } from "../api";
import type { DocSummary } from "../types";

const transcripts = shallowRef<DocSummary[]>([]);
const selected = shallowRef<string | null>(null);
const error = shallowRef<string | null>(null);
const adding = shallowRef(false);
const fileInput = useTemplateRef<HTMLInputElement>("fileInput");

async function run(action: () => Promise<void>) {
  error.value = null;
  try {
    await action();
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  }
}

async function refresh() {
  transcripts.value = await api.listTranscripts();
  if (!transcripts.value.some((t) => t.id === selected.value))
    selected.value = transcripts.value[0]?.id ?? null;
}

async function add(files: FileList | null) {
  if (!files?.length) return;
  adding.value = true;
  await run(async () => {
    let id = "";
    for (const f of files) id = await api.addTranscript(f);
    selected.value = id;
    await refresh();
  });
  adding.value = false;
  if (fileInput.value) fileInput.value.value = "";
}

const remove = (id: string) =>
  run(async () => {
    await api.deleteTranscript(id);
    await refresh();
  });

onMounted(() => run(refresh));
</script>

<template>
  <main
    class="transcripts"
    @dragover.prevent
    @drop.prevent="add($event.dataTransfer?.files ?? null)"
  >
    <div class="list">
      <p class="hint">
        Transcripts and other PDFs for applications, shared by every resume. Saved in the
        transcripts folder of your data folder.
      </p>
      <button class="btn btn-add" type="button" :disabled="adding" @click="fileInput?.click()">
        {{ adding ? "Adding…" : "+ Add PDF" }}
      </button>
      <input
        ref="fileInput"
        type="file"
        accept="application/pdf,.pdf"
        multiple
        hidden
        @change="add(($event.target as HTMLInputElement).files)"
      />
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <ul>
        <li v-for="t in transcripts" :key="t.id" :class="{ active: t.id === selected }">
          <button class="name" type="button" :title="t.id" @click="selected = t.id">
            {{ t.id }}
          </button>
          <button
            class="icon-btn danger"
            type="button"
            :title="`Delete ${t.id} (moved to .trash)`"
            :aria-label="`Delete ${t.id}`"
            @click="remove(t.id)"
          >
            ×
          </button>
        </li>
      </ul>
    </div>
    <iframe
      v-if="selected"
      :key="selected"
      class="viewer"
      :src="api.transcriptURL(selected)"
      :title="selected"
    />
    <p v-else class="empty">No transcripts yet. Add a PDF, or drop one here.</p>
  </main>
</template>

<style scoped>
.transcripts {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(260px, 340px) 1fr;
}

.list {
  overflow-y: auto;
  padding: 14px 20px 40px;
  border-right: 1px solid var(--rule);
}

.hint {
  margin: 0 0 14px;
  color: var(--muted);
  font-size: 12px;
}

ul {
  margin: 14px 0 0;
  padding: 0;
  list-style: none;
}

li {
  display: flex;
  align-items: center;
  border-radius: var(--radius);
}

li.active {
  background: var(--sunken);
}

.name {
  flex: 1;
  min-width: 0;
  padding: 6px 8px;
  border: 0;
  background: none;
  font: inherit;
  text-align: left;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

li.active .name {
  font-weight: 600;
}

.viewer {
  width: 100%;
  height: 100%;
  border: 0;
  background: var(--pasteboard);
}

.empty {
  margin: 0;
  padding: 40px 20px;
  color: var(--muted);
}
</style>
