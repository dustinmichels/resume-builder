<script setup lang="ts">
import { shallowRef } from "vue";
import { VueDraggable } from "vue-draggable-plus";
import { cloneEntry, newEntry, newLabel } from "../factory";
import type { EntryItem } from "../types";
import { matches, useQuery } from "../search";
import EntryCard from "./EntryCard.vue";
import PromptDialog, { type PromptRequest } from "./PromptDialog.vue";
import RichText from "./RichText.vue";
import VisibilityToggle from "./VisibilityToggle.vue";

const items = defineModel<EntryItem[]>({ required: true });
const { path } = defineProps<{ /** Field path of the items array. */ path: string }>();
const prompt = shallowRef<PromptRequest | null>(null);
const query = useQuery();

function remove(item: EntryItem) {
  const name = item.type === "entry" ? item.title : item.text;
  const run = () => {
    const i = items.value.indexOf(item);
    if (i >= 0) items.value.splice(i, 1);
  };
  if (!name) return run();
  prompt.value = { title: `Delete “${name}”?`, confirmLabel: "Delete", danger: true, run };
}
</script>

<template>
  <div class="entries">
    <VueDraggable v-model="items" handle=".h-item" :animation="150" class="list">
      <template v-for="(item, i) in items" :key="item.id">
        <!-- EntryCard edits fields in place; it never replaces the entry object. -->
        <EntryCard
          v-if="item.type === 'entry'"
          :model-value="item"
          :path="`${path}.${i}`"
          @remove="remove(item)"
          @duplicate="items.splice(i + 1, 0, cloneEntry(item))"
        />
        <div
          v-else
          v-show="matches(item, query)"
          class="label-row"
          :class="{ 'is-hidden': item.hidden }"
        >
          <span class="handle h-item" title="Drag to reorder" aria-hidden="true">⠿</span>
          <RichText
            v-model="item.text"
            :data-path="`${path}.${i}.text`"
            placeholder="Subheading, e.g. Non-degree education:"
            aria-label="Subheading"
          />
          <VisibilityToggle v-model="item.hidden" name="subheading" />
          <button
            class="icon-btn danger"
            type="button"
            title="Delete subheading"
            @click="remove(item)"
          >
            ×
          </button>
        </div>
      </template>
    </VueDraggable>
    <div class="adds">
      <button class="btn btn-add" type="button" @click="items.push(newEntry())">+ Entry</button>
      <button class="btn btn-add" type="button" @click="items.push(newLabel())">
        + Subheading
      </button>
    </div>
    <PromptDialog v-model="prompt" />
  </div>
</template>

<style scoped>
.list {
  display: grid;
  /* Long entry titles ellipsize instead of widening the sidebar. */
  grid-template-columns: minmax(0, 1fr);
  gap: 6px;
}

.label-row {
  display: flex;
  align-items: center;
  gap: 4px;
  padding-left: 8px;
}

.is-hidden > .rich-text {
  opacity: 0.45;
}

.adds {
  display: flex;
  gap: 6px;
  margin-top: 8px;
}
</style>
