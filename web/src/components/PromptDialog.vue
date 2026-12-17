<script lang="ts">
/** A confirmation, or a question with one text answer when `value` is set. */
export interface PromptRequest {
  title: string;
  /** Line breaks are kept. */
  message?: string;
  /** Initial answer; omit for a plain confirmation. */
  value?: string;
  placeholder?: string;
  /** The answer may be empty. */
  optional?: boolean;
  /** Shows a "Choose…" button that fills in the answer from what this resolves ('' to keep it). */
  browse?: () => Promise<string>;
  confirmLabel: string;
  /** Defaults to "Cancel". */
  cancelLabel?: string;
  danger?: boolean;
  /** A checkbox under the answer; its state is passed to `run`. */
  check?: { label: string; value: boolean };
  /** Runs on confirm; the dialog stays open showing the error if it throws. */
  run: (value: string, checked: boolean) => unknown;
  /** Runs when the dialog closes without confirming (Cancel, Escape, or another request replacing it). */
  cancel?: () => void;
}
</script>

<script setup lang="ts">
import { nextTick, shallowRef, useTemplateRef, watch } from "vue";

const request = defineModel<PromptRequest | null>({ required: true });

const dialog = useTemplateRef<HTMLDialogElement>("dialog");
const input = useTemplateRef<HTMLInputElement>("input");
const value = shallowRef("");
const checked = shallowRef(false);
const busy = shallowRef(false);
const error = shallowRef<string | null>(null);

// Set once a request's run succeeds, so closing it doesn't count as cancelling.
let confirmed: PromptRequest | null = null;

watch(request, async (next, previous) => {
  if (previous && previous !== confirmed) previous.cancel?.();
  error.value = null;
  if (!next) {
    dialog.value?.close();
    return;
  }
  value.value = next.value ?? "";
  checked.value = next.check?.value ?? false;
  await nextTick();
  if (!dialog.value?.open) dialog.value?.showModal();
  input.value?.select();
});

async function submit() {
  const current = request.value;
  if (!current || busy.value) return;
  busy.value = true;
  error.value = null;
  try {
    await current.run(value.value.trim(), checked.value);
    confirmed = current;
    if (request.value === current) request.value = null;
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  } finally {
    busy.value = false;
  }
}

function onCancel(event: Event) {
  if (busy.value) event.preventDefault();
}

async function browse() {
  const current = request.value;
  if (!current?.browse) return;
  error.value = null;
  try {
    const chosen = await current.browse();
    if (chosen && request.value === current) value.value = chosen;
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  }
}
</script>

<template>
  <!-- Keys stay inside: the dialog may sit in an editor that handles Escape and Tab itself (FieldEditor). -->
  <dialog ref="dialog" class="prompt" @cancel="onCancel" @close="request = null" @keydown.stop>
    <form v-if="request" @submit.prevent="submit">
      <h2 class="title">{{ request.title }}</h2>
      <p v-if="request.message" class="message">{{ request.message }}</p>
      <div v-if="request.value !== undefined" class="answer">
        <input
          ref="input"
          v-model="value"
          class="input"
          :placeholder="request.placeholder"
          :required="!request.optional"
          :aria-label="request.title"
        />
        <button v-if="request.browse" class="btn" type="button" :disabled="busy" @click="browse">
          Choose…
        </button>
      </div>
      <label v-if="request.check" class="check">
        <input v-model="checked" type="checkbox" />
        {{ request.check.label }}
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="buttons">
        <button class="btn btn-quiet" type="button" :disabled="busy" @click="request = null">
          {{ request.cancelLabel ?? "Cancel" }}
        </button>
        <button
          class="btn"
          :class="request.danger ? 'btn-danger' : 'btn-primary'"
          type="submit"
          :disabled="busy"
        >
          {{ busy ? "Working…" : request.confirmLabel }}
        </button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.prompt {
  width: min(440px, calc(100vw - 32px));
  padding: 18px 20px 16px;
  border: 1px solid var(--rule);
  border-radius: 10px;
  background: var(--panel);
  color: var(--ink);
  box-shadow: 0 12px 40px rgb(0 0 0 / 0.18);
}

.prompt::backdrop {
  background: rgb(29 36 48 / 0.28);
}

form {
  display: grid;
  gap: 12px;
}

.title {
  margin: 0;
  font-size: 15px;
  font-weight: 650;
}

.message {
  margin: 0;
  color: var(--muted);
  white-space: pre-line;
  overflow-wrap: anywhere;
}

.answer {
  display: flex;
  gap: 6px;
}

.answer .input {
  flex: 1 1 auto;
  min-width: 0;
}

.check {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 13px;
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

.btn:disabled {
  opacity: 0.6;
  cursor: default;
}

.btn-danger {
  border-color: var(--error);
  background: var(--error);
  color: #fff;
}

.btn-danger:hover {
  background: color-mix(in srgb, var(--error) 85%, black);
}
</style>
