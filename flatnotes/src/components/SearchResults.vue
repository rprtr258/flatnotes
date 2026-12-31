<script setup lang="ts">
import {ref, computed, watch} from "vue";
import * as constants from "../constants.js";
import * as helpers from "../helpers.js";
import {eventBus} from "../eventBus.js";
import LoadingIndicator from "./LoadingIndicator.vue";
import Icon from "../ui/Icon.vue";
import {vTooltip} from "../ui/tooltip.js";
import {SearchResult} from "../classes.js";
import {useNoteSearch, useResultSelection} from "../composables/useNoteSearch.js";

const props = defineProps<{ searchTerm: string | null, modal?: boolean }>();

const {results: searchResults, failed} = useNoteSearch(() => props.searchTerm);
const searchResultsIncludeHighlights = computed(() => searchResults.value?.some(result => result.includesHighlights));
const sortBy = ref<constants.SearchSortOption>(constants.searchSortOptions.score);
const showHighlights = ref(true);
const sortOptions = Object.values(constants.searchSortOptions);
const sortLabels: Record<constants.SearchSortOption, string> = {
  [constants.searchSortOptions.score]: "Score",
  [constants.searchSortOptions.title]: "Title",
  [constants.searchSortOptions.lastModified]: "Last Modified",
};

type ResultGroup = {
  name: string,
  searchResults: SearchResult[],
};

const sortByIsGrouped = computed(() => sortBy.value === constants.searchSortOptions.title);

const resultsGrouped = computed<ResultGroup[]>(() => {
  if (searchResults.value === null) return [];
  switch (sortBy.value) {
  case constants.searchSortOptions.title:
    return resultsByTitle();
  case constants.searchSortOptions.lastModified:
    return resultsByLastModified();
  default:
    return resultsByScore();
  }
});

const orderedResults = computed(() => resultsGrouped.value.flatMap(group => group.searchResults));
const {selected, select, move, openSelected} = useResultSelection(
  orderedResults, result => openNote(result.href),
);

defineExpose({move, openSelected, count: computed(() => searchResults.value?.length)});

watch(sortBy, (value) => {
  if (!props.modal) helpers.setSearchParam(constants.params.sortBy, String(value));
});

watch(showHighlights, (value) => {
  if (!props.modal) helpers.setSearchParam(constants.params.showHighlights, String(value));
});

watch(
  () => props.searchTerm,
  () => {
    if (!props.modal) {
      const sort = helpers.getSearchParam(constants.params.sortBy);
      sortBy.value = sortOptions.find(option => String(option) === sort) ?? constants.searchSortOptions.score;
      showHighlights.value = helpers.getSearchParamBool(constants.params.showHighlights) ?? true;
    }
  },
  {immediate: true},
);

function resultsByScore(): ResultGroup[] {
  return [
    {
      name: "_",
      searchResults: [...(searchResults.value ?? [])].sort((i, j) => j.score - i.score),
    },
  ];
}

function resultsByLastModified(): ResultGroup[] {
  return [
    {
      name: "_",
      searchResults: [...(searchResults.value ?? [])].sort(
        (a, b) => (b.lastModified ?? 0) - (a.lastModified ?? 0),
      ),
    },
  ];
}

function resultsByTitle(): ResultGroup[] {
  const notesGroupedDict: Record<string, SearchResult[]> = {};
  const specialCharGroupTitle = "#";
  for (const group of [specialCharGroupTitle, ...constants.alphabet]) {
    notesGroupedDict[group] = [];
  }

  for (const searchResult of searchResults.value ?? []) {
    const firstCharUpper = searchResult.title[0].toUpperCase();
    if (constants.alphabet.includes(firstCharUpper)) {
      notesGroupedDict[firstCharUpper].push(searchResult);
    } else {
      notesGroupedDict[specialCharGroupTitle].push(searchResult);
    }
  }

  const notesGroupedArray: ResultGroup[] = [];
  for (const [name, results] of Object.entries(notesGroupedDict)) {
    if (results.length > 0) {
      notesGroupedArray.push({
        name,
        searchResults: results.sort((a, b) => a.title.localeCompare(b.title)),
      });
    }
  }

  notesGroupedArray.sort((a, b) => a.name.localeCompare(b.name));
  return notesGroupedArray;
}

function openNote(href: string, event?: Event): void {
  eventBus.emit("navigate", {href, event});
}

</script>

<template>
  <div ref="container" :class="{finder: modal}">
    <!-- Searching -->
    <div
      v-if="searchResults === null || searchResults.length === 0"
      class="h-100 d-flex flex-column justify-content-center"
    >
      <LoadingIndicator
        :failed="searchResults !== null"
        :failed-icon="failed ? undefined : 'search'"
        :failed-message="failed ? 'Failed to load Search Results' : 'No Results'"
      />
    </div>
    <div v-else>
      <!-- Controls -->
      <div v-if="!modal" class="mb-2">
        <select v-model="sortBy" class="bttn sort-select">
          <option v-for="option in sortOptions" :key="option" :value="option" class="p-0">
            Order: {{ sortLabels[option] }}
          </option>
        </select>

        <button
          v-if="searchResultsIncludeHighlights"
          type="button"
          class="bttn"
          @click="showHighlights = !showHighlights"
        >
          <Icon :name="showHighlights ? 'eye-slash' : 'eye'" />
          {{ showHighlights ? "Hide" : "Show" }} Highlights
        </button>
      </div>

      <!-- Results -->
      <div
        v-for="group in resultsGrouped"
        :key="group.name"
        :class="{ 'mb-5': sortByIsGrouped }"
      >
        <p v-if="sortByIsGrouped" class="group-name">{{ group.name }}</p>
        <div
          v-for="result in group.searchResults"
          :key="result.title"
          class="bttn result"
          :class="{ selected: result === selected }"
          @mousemove="select(result)"
        >
          <a :href="result.href" @click.prevent="openNote(result.href, $event)">
            <div class="d-flex justify-content-between">
              <p v-if="showHighlights && result.titleHighlights" class="result-title" v-html="result.titleHighlights" />
              <p v-else class="result-title">{{ result.title }}</p>
              <span class="last-modified d-none d-md-block" v-tooltip="'Last Modified'">
                {{ result.lastModifiedAsString }}
              </span>
            </div>
            <p
              v-show="showHighlights"
              class="result-contents"
              v-html="result.contentHighlights"
            />
            <div v-show="showHighlights">
              <span v-for="tag in result.tagMatches" :key="tag" class="tag me-2"
                >#{{ tag }}</span
              >
            </div>
          </a>
        </div>
      </div>
    </div>
  </div>
</template>

<style lang="scss" scoped>
@use "../colours";

.sort-select {
  padding-inline: 6px;
}

.group-name {
  padding-left: 8px;
  font-weight: bold;
  font-size: 32px;
  color: var(--colour-text-very-muted);
  margin-bottom: 8px;
}

.finder { max-height:51vh; overflow:auto; padding:6px 8px; }
.result {
  padding:0;
  border-bottom:1px solid var(--colour-border);
  border-radius:0;
  a { display:block; padding:10px 12px; text-decoration:none; overflow-wrap:anywhere; }
  p { margin:0; }
  &.selected { background-color:var(--colour-background-highlight); }
}
.finder .result { border:0; border-radius:5px; }
.result-title { font-weight:600; }
.last-modified { color:var(--colour-text-muted); font-size:12px; flex:none; margin-left:8px; }
.result-contents { color:var(--colour-text-muted); }
:deep(.match) { font-weight:600; color:var(--colour-brand); background:var(--colour-background-highlight); }
</style>
