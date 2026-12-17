<script setup lang="ts">
import { reactive } from "vue";
import { newReference } from "../factory";
import type { Reference, ReferencesDoc } from "../types";

/** Jobs and studies offered as suggestions for where you know someone from. */
const { suggestions } = defineProps<{ suggestions: string[] }>();
const doc = defineModel<ReferencesDoc>({ required: true });

const FIELDS: {
  key: Exclude<keyof Reference, "canContact">;
  label: string;
  type?: string;
  rows?: number;
  list?: boolean;
}[] = [
  { key: "name", label: "Name" },
  { key: "position", label: "Position" },
  { key: "organization", label: "Where: job, school or project", list: true },
  { key: "relationship", label: "How you know them", rows: 3 },
  { key: "companyWebsite", label: "Organization website", type: "url" },
  { key: "email", label: "Email", type: "email" },
  { key: "phone", label: "Phone", type: "tel" },
  { key: "address", label: "Street address", rows: 2 },
  { key: "city", label: "City" },
  { key: "region", label: "State / region" },
  { key: "postalCode", label: "Postal code" },
  { key: "country", label: "Country" },
];

// References start collapsed; holds the open ones.
const open = reactive(new Set<Reference>());

function toggle(r: Reference) {
  if (!open.delete(r)) open.add(r);
}

function add() {
  const r = newReference();
  doc.value.references.push(r);
  open.add(r);
}

function remove(r: Reference) {
  doc.value.references.splice(doc.value.references.indexOf(r), 1);
}
</script>

<template>
  <datalist id="reference-places">
    <option v-for="s in suggestions" :key="s" :value="s" />
  </datalist>
  <ul v-if="doc.references.length" class="people">
    <li v-for="(r, i) in doc.references" :key="i" class="person">
      <div class="person-head">
        <button
          class="toggle"
          type="button"
          :aria-expanded="open.has(r)"
          @click="toggle(r)"
        >
          <span class="caret" aria-hidden="true">›</span>
          <span class="info">
            <span class="title">{{
              r.name || r.organization || "New reference"
            }}</span>
            <span
              v-if="r.name && (r.organization || r.position)"
              class="detail"
            >
              {{ [r.position, r.organization].filter(Boolean).join(" · ") }}
            </span>
          </span>
          <span v-if="!r.name && r.organization" class="no-person"
            >Add a person</span
          >
        </button>
        <button
          class="icon-btn danger"
          type="button"
          title="Remove reference"
          @click="remove(r)"
        >
          ×
        </button>
      </div>
      <div v-if="open.has(r)" class="fields">
        <label
          v-for="f in FIELDS"
          :key="f.key"
          class="field"
          :class="{ wide: f.rows || f.list }"
        >
          <span class="field-label">{{ f.label }}</span>
          <textarea
            v-if="f.rows"
            v-model="r[f.key]"
            class="input"
            :rows="f.rows"
          />
          <input
            v-else
            v-model="r[f.key]"
            class="input"
            :type="f.type ?? 'text'"
            :list="f.list ? 'reference-places' : undefined"
          />
        </label>
        <label class="check">
          <input v-model="r.canContact" type="checkbox" />
          Can contact
        </label>
      </div>
    </li>
  </ul>
  <button class="btn btn-add" type="button" @click="add">+ Reference</button>
</template>

<style scoped>
.people {
  display: grid;
  margin: 0 0 10px;
  padding: 0;
  list-style: none;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
}

.person {
  padding: 6px 6px 6px 12px;
}

.person + .person {
  border-top: 1px solid var(--rule);
}

.person-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.toggle {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 2px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.caret {
  color: var(--muted);
  transition: transform 0.15s;
}

.toggle[aria-expanded="true"] .caret {
  transform: rotate(90deg);
}

.info {
  flex: 1;
  min-width: 0;
  display: grid;
}

.title {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.detail {
  color: var(--muted);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.no-person {
  flex: none;
  padding: 1px 7px;
  border: 1px dashed var(--rule);
  border-radius: 9px;
  color: var(--muted);
  font-size: 11px;
}

.btn-add {
  font-size: 13px;
  padding: 3px 9px;
}

.fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 10px;
  padding: 6px 6px 8px 0;
}

.wide,
.check {
  grid-column: 1 / -1;
}

.check {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}
</style>
