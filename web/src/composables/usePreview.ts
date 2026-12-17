import { shallowRef, watch, type Ref } from "vue";
import { api, type DocKind } from "../api";
import type { PageDoc, Preview } from "../types";

export const DEBOUNCE_MS = 100;

/**
 * Re-renders the document (pages, text layer, checks) whenever it changes.
 * While `doc` is null the last result stays, so showing the document again
 * is instant until its fresh render arrives.
 */
export function usePreview(kind: DocKind, doc: Readonly<Ref<PageDoc | null>>) {
  const preview = shallowRef<Preview | null>(null);
  const pending = shallowRef(false);
  const error = shallowRef<string | null>(null);

  watch(
    () => (doc.value ? JSON.stringify(doc.value) : null),
    (json, _old, onCleanup) => {
      if (!json) {
        pending.value = false;
        return;
      }
      // Pending from the edit itself, not after the debounce, so the preview
      // reacts the moment something changes.
      pending.value = true;
      const controller = new AbortController();
      const timer = setTimeout(async () => {
        try {
          preview.value = await api.preview(kind, json, controller.signal);
          error.value = null;
        } catch (e) {
          if (controller.signal.aborted) return;
          error.value = e instanceof Error ? e.message : String(e);
        } finally {
          if (!controller.signal.aborted) pending.value = false;
        }
      }, DEBOUNCE_MS);
      onCleanup(() => {
        clearTimeout(timer);
        controller.abort();
      });
    },
    { immediate: true },
  );

  return { preview, pending, error };
}
