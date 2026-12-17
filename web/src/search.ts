// Filtering the Content panel: App provides the search text, and each card
// hides itself unless some text inside it contains the search.
import {
  computed,
  inject,
  provide,
  shallowRef,
  watch,
  type InjectionKey,
  type Ref,
} from "vue";

const KEY: InjectionKey<Readonly<Ref<string>>> = Symbol("search");

/** Provides the search text, as typed. */
export function provideSearch(): Ref<string> {
  const text = shallowRef("");
  provide(KEY, text);
  return text;
}

/** The search text, trimmed and lowercased; '' when nothing is searched. */
export function useQuery() {
  const text = inject(KEY, shallowRef(""));
  return computed(() => normalize(text.value));
}

export const normalize = (text: string) => text.trim().toLowerCase();

/** Whether any text in `value` contains `query` (normalized); ids don't count. An empty query matches all. */
export function matches(value: unknown, query: string): boolean {
  if (!query) return true;
  if (typeof value === "string") return value.toLowerCase().includes(query);
  if (Array.isArray(value)) return value.some((v) => matches(v, query));
  if (value && typeof value === "object")
    return Object.entries(value).some(([k, v]) => k !== "id" && matches(v, query));
  return false;
}

/**
 * For a collapsible card: whether `value` matches the search. A matching card
 * opens; when its `heading` matches, the cards inside it see no search and all show.
 */
export function useSearchCard(value: () => unknown, heading: () => string, open: Ref<boolean>) {
  const query = useQuery();
  provide(
    KEY,
    computed(() => (heading().toLowerCase().includes(query.value) ? "" : query.value)),
  );
  const shown = computed(() => matches(value(), query.value));
  watch(
    () => !!query.value && shown.value,
    (hit) => {
      if (hit) open.value = true;
    },
  );
  return shown;
}
