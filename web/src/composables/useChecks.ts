import { shallowRef, watch, type Ref } from "vue";
import { api, type CheckKind, type DocKind } from "../api";
import type { Check, PageDoc } from "../types";

/**
 * Runs the checks too slow for the preview (`what`) whenever the document
 * changes, `debounceMs` after the last edit. Results stay up until new ones
 * arrive, so edits elsewhere don't flash "Checking…"; they reset when another
 * document is opened.
 */
export function useChecks(
  kind: DocKind,
  what: CheckKind,
  debounceMs: number,
  doc: Readonly<Ref<PageDoc | null>>,
) {
  const checks = shallowRef<Check[] | null>(null);
  const error = shallowRef<string | null>(null);

  watch(doc, () => {
    checks.value = null;
    error.value = null;
  });

  watch(
    () => (doc.value ? JSON.stringify(doc.value) : null),
    (json, _old, onCleanup) => {
      if (!json) return;
      const controller = new AbortController();
      const timer = setTimeout(async () => {
        try {
          checks.value = await api.checks(kind, what, json, controller.signal);
          error.value = null;
        } catch (e) {
          if (controller.signal.aborted) return;
          error.value = e instanceof Error ? e.message : String(e);
        }
      }, debounceMs);
      onCleanup(() => {
        clearTimeout(timer);
        controller.abort();
      });
    },
    { immediate: true },
  );

  return { checks, error };
}
