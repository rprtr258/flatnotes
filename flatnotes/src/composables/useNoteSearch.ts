import {computed, nextTick, useTemplateRef, ref, watch, type Ref} from "vue";
import api from "../api";
import {SearchResult} from "../classes";
import {eventBus} from "../eventBus";
import type {SearchResultModel} from "../types";

export function useNoteSearch(term: () => string | null, limit?: number) {
  const results = ref<SearchResult[] | null>(null);
  const failed = ref(false);

  watch(term, async (value, _, onCleanup) => {
    let stale = false;
    onCleanup(() => { stale = true; });
    results.value = null;
    failed.value = false;
    try {
      const response = await api<SearchResultModel[]>("/api/search", { params: { term: value || "*" } });
      if (stale) return;
      const matches = limit === undefined ? response : response.slice(0, limit);
      results.value = matches.map(item => new SearchResult(item));
    } catch (error) {
      if (stale) return;
      failed.value = true;
      results.value = [];
      eventBus.emit("unhandled-server-error", { error });
    }
  }, { immediate: true });

  return { results, failed };
}

export function useResultSelection<T>(items: Ref<readonly T[] | null>, open: (item: T) => void) {
  const container = useTemplateRef<HTMLElement>("container");
  const index = ref(0);
  const selected = computed(() => items.value?.[index.value]);

  watch(items, () => { index.value = 0; });

  function select(item: T) {
    if (item === selected.value) return;
    const position = items.value?.indexOf(item) ?? -1;
    if (position >= 0) index.value = position;
  }

  function move(delta: number) {
    const count = items.value?.length;
    if (!count) return;
    index.value = (index.value + delta + count) % count;
    nextTick(() => container.value?.querySelector(".selected")?.scrollIntoView({ block: "nearest" }));
  }

  function openSelected() {
    if (selected.value !== undefined) open(selected.value);
  }

  return { selected, select, move, openSelected };
}
