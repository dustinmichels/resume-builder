<script setup lang="ts">
import { ref } from "vue";
import { sortSkills } from "../api";
import type { ContactInfo } from "../types";

const profile = defineModel<ContactInfo>({ required: true });

interface Field {
  key: Exclude<keyof ContactInfo, "skills">;
  label: string;
  type?: string;
  rows?: number;
  /** A fixed choice; '' is "not set". */
  options?: string[];
  /** Common wordings offered while typing; any answer is allowed, so it can match a form's own wording. */
  suggest?: string[];
}

const YES_NO = ["Yes", "No"];

const GROUPS: { title: string; hint?: string; skills?: true; fields: Field[] }[] = [
  {
    title: "Contact",
    fields: [
      { key: "firstName", label: "First name" },
      { key: "lastName", label: "Last name" },
      { key: "pronouns", label: "Pronouns" },
      { key: "email", label: "Email", type: "email" },
      { key: "phone", label: "Phone", type: "tel" },
      { key: "address", label: "Street address", rows: 2 },
      { key: "city", label: "City" },
      { key: "region", label: "State / region" },
      { key: "postalCode", label: "Postal code" },
      { key: "country", label: "Country" },
    ],
  },
  {
    title: "Work eligibility & availability",
    fields: [
      { key: "workAuthorized", label: "Authorized to work in the US", options: YES_NO },
      { key: "needsSponsorship", label: "Needs visa sponsorship", options: YES_NO },
      { key: "startDate", label: "Available to start", type: "date" },
      { key: "willingToRelocate", label: "Willing to relocate", options: YES_NO },
      { key: "willingToTravel", label: "Willing to travel", options: YES_NO },
      { key: "vaccinated", label: "Vaccinated", options: YES_NO },
      { key: "driversLicense", label: "Has a driver's license", options: YES_NO },
    ],
  },
  {
    title: "Voluntary self-identification",
    hint: "The equal-opportunity questions many US applications ask. Leave any blank to decide per form.",
    fields: [
      {
        key: "gender",
        label: "Gender",
        suggest: ["Male", "Female", "Non-binary", "I prefer not to answer"],
      },
      {
        key: "hispanicOrLatino",
        label: "Hispanic or Latino",
        options: [...YES_NO, "I prefer not to answer"],
      },
      {
        key: "race",
        label: "Race / ethnicity",
        suggest: [
          "American Indian or Alaska Native",
          "Asian",
          "Black or African American",
          "Native Hawaiian or Other Pacific Islander",
          "White",
          "Two or more races",
          "I prefer not to answer",
        ],
      },
      {
        key: "veteranStatus",
        label: "Veteran status",
        suggest: [
          "I am not a protected veteran",
          "I identify as one or more of the classifications of protected veteran",
          "I don't wish to answer",
        ],
      },
      {
        key: "disabilityStatus",
        label: "Disability status",
        suggest: [
          "No, I do not have a disability and have not had one in the past",
          "Yes, I have a disability (or previously had a disability)",
          "I do not want to answer",
        ],
      },
    ],
  },
  {
    title: "Skills",
    hint: "For the skills boxes on application forms. Press Enter or comma to add one; click one to edit it.",
    skills: true,
    fields: [],
  },
  {
    title: "Notes",
    fields: [{ key: "notes", label: "Other answers and reminders", rows: 4 }],
  },
];

const newSkill = ref("");

/** Sets skills to `base` plus the comma-separated `text`, skipping repeats regardless of case, sorted. */
function mergeSkills(base: string[], text: string) {
  const seen = new Set(base.map((s) => s.toLowerCase()));
  const added = text
    .split(",")
    .map((s) => s.trim())
    .filter((s) => s && !seen.has(s.toLowerCase()) && seen.add(s.toLowerCase()));
  if (added.length || base.length !== profile.value.skills.length)
    profile.value.skills = sortSkills([...base, ...added]);
  justAdded.value = added;
}

function addSkills() {
  mergeSkills(profile.value.skills, newSkill.value);
  newSkill.value = "";
}

/** The tag being edited in place. */
const editing = ref<{ i: number; text: string } | null>(null);

/** Replaces the edited skill; emptying it removes it. Runs on Enter and on blur, once. */
function commitEdit() {
  if (!editing.value) return;
  const { i, text } = editing.value;
  editing.value = null;
  if (text.trim() === profile.value.skills[i]) return;
  mergeSkills(
    profile.value.skills.filter((_, j) => j !== i),
    text,
  );
}

const vSelect = { mounted: (el: HTMLInputElement) => el.select() };

/** Skills added last, highlighted as they appear. */
const justAdded = ref<string[]>([]);

const removeSkill = (i: number) => profile.value.skills.splice(i, 1);

function onSkillKey(e: KeyboardEvent) {
  if (e.key === "Enter" || e.key === ",") {
    e.preventDefault();
    addSkills();
  } else if (e.key === "Backspace" && !newSkill.value && profile.value.skills.length) {
    removeSkill(profile.value.skills.length - 1);
  }
}
</script>

<template>
  <section v-for="group in GROUPS" :key="group.title" class="group">
    <h2 class="group-title">{{ group.title }}</h2>
    <p v-if="group.hint" class="hint">{{ group.hint }}</p>
    <div v-if="group.skills">
      <input
        v-model="newSkill"
        class="input"
        placeholder="Add a skill"
        aria-label="Add a skill"
        @keydown="onSkillKey"
        @blur="addSkills"
      />
      <ul v-if="profile.skills.length" class="tags">
        <li
          v-for="(s, i) in profile.skills"
          :key="s"
          class="tag"
          :class="{ revealed: justAdded.includes(s) }"
        >
          <input
            v-if="editing?.i === i"
            v-model="editing.text"
            v-select
            class="tag-edit"
            :aria-label="`Edit ${s}`"
            @keydown.enter.prevent="commitEdit"
            @keydown.esc="editing = null"
            @blur="commitEdit"
          />
          <button
            v-else
            type="button"
            class="tag-text"
            :title="`Edit ${s}`"
            @click="editing = { i, text: s }"
          >
            {{ s }}
          </button>
          <button
            type="button"
            class="tag-remove"
            :aria-label="`Remove ${s}`"
            @click="removeSkill(i)"
          >
            ×
          </button>
        </li>
      </ul>
    </div>
    <div v-else class="fields">
      <label
        v-for="f in group.fields"
        :key="f.key"
        class="field"
        :class="{ wide: f.rows || f.suggest?.some((s) => s.length > 40) }"
      >
        <span class="field-label">{{ f.label }}</span>
        <select v-if="f.options" v-model="profile[f.key]" class="input">
          <option value="">—</option>
          <option v-for="o in f.options" :key="o">{{ o }}</option>
        </select>
        <textarea v-else-if="f.rows" v-model="profile[f.key]" class="input" :rows="f.rows" />
        <input
          v-else
          v-model="profile[f.key]"
          class="input"
          :type="f.type ?? 'text'"
          :list="f.suggest && `profile-${f.key}`"
        />
        <datalist v-if="f.suggest" :id="`profile-${f.key}`">
          <option v-for="s in f.suggest" :key="s" :value="s" />
        </datalist>
      </label>
    </div>
  </section>
</template>

<style scoped>
.group + .group {
  margin-top: 22px;
}

.group-title {
  margin: 0 0 8px;
  font-size: 13px;
  font-weight: 650;
  color: var(--muted);
}

.hint {
  margin: -4px 0 10px;
  color: var(--muted);
  font-size: 12px;
}

.fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.wide {
  grid-column: 1 / -1;
}

.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 4px 2px 8px;
  border: 1px solid var(--rule);
  border-radius: 999px;
  background: var(--sunken);
  font-size: 12px;
}

.tag-text,
.tag-edit {
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
}

.tag-text {
  cursor: text;
}

.tag-edit {
  field-sizing: content;
  min-width: 2ch;
  outline: none;
}

.tag-remove {
  padding: 0 3px;
  border: 0;
  border-radius: 999px;
  background: none;
  color: var(--muted);
  font: inherit;
  line-height: 1;
  cursor: pointer;
}

.tag-remove:hover {
  color: inherit;
  background: var(--rule);
}
</style>
