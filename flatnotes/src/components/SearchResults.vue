<script setup lang="ts">
import {ref, computed, watch} from "vue";
import * as constants from "../constants";
import * as helpers from "../helpers";
import {eventBus} from "../eventBus";
import LoadingIndicator from "./LoadingIndicator.vue";
import SearchInput from "./SearchInput.vue";
import Icon from "../ui/Icon.vue";
import {vTooltip} from "../ui/tooltip";
import {SearchResult} from "../classes";
import api from "../api";
import type {SearchResultModel} from "../types";

const props = defineProps<{ searchTerm: string | null }>();

const searchFailed = ref(false);
const searchFailedMessage = ref("Failed to load Search Results");
const searchFailedIcon = ref<string | null>(null);
const searchResults = ref<SearchResult[] | null>(null);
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
  if (!searchResults.value) return [];
  switch (sortBy.value) {
    case constants.searchSortOptions.title:
      return resultsByTitle();
    case constants.searchSortOptions.lastModified:
      return resultsByLastModified();
    default:
      return resultsByScore();
  }
});

watch(sortBy, (value) => {
  helpers.setSearchParam(constants.params.sortBy, String(value));
});

watch(showHighlights, (value) => {
  helpers.setSearchParam(constants.params.showHighlights, String(value));
});

watch(
  () => props.searchTerm,
  async (term, _, onCleanup) => {
    let stale = false;
    onCleanup(() => { stale = true; });

    const sort = helpers.getSearchParam(constants.params.sortBy);
    sortBy.value = sortOptions.find(option => String(option) === sort) ?? constants.searchSortOptions.score;
    showHighlights.value = helpers.getSearchParamBool(constants.params.showHighlights) ?? true;
    searchResults.value = null;
    searchFailed.value = false;
    searchFailedIcon.value = null;
    searchFailedMessage.value = "Failed to load Search Results";

    try {
      const response = await api<SearchResultModel[]>("/api/search", { params: { term: term ?? "" } });
      if (stale) return;
      searchResults.value = response.map(item => new SearchResult(item));
      if (!response.length) {
        searchFailedIcon.value = "search";
        searchFailedMessage.value = "No Results";
        searchFailed.value = true;
      }
    } catch (error) {
      if (stale) return;
      searchFailed.value = true;
      eventBus.emit("unhandled-server-error", { error });
    }
  },
  { immediate: true },
);

function resultsByScore(): ResultGroup[] {
  return [
    {
      name: "_",
      searchResults: [...searchResults.value!].sort((i, j) => j.score - i.score),
    },
  ];
}

function resultsByLastModified(): ResultGroup[] {
  return [
    {
      name: "_",
      searchResults: [...searchResults.value!].sort(
        (a, b) => (b.lastModified ?? 0) - (a.lastModified ?? 0),
      ),
    },
  ];
}

function resultsByTitle(): ResultGroup[] {
  const notesGroupedDict: Record<string, SearchResult[]> = {};
  const specialCharGroupTitle = "#";
  [specialCharGroupTitle, ...constants.alphabet].forEach((group) => {
    notesGroupedDict[group] = [];
  });

  searchResults.value!.forEach((searchResult) => {
    const firstCharUpper = searchResult.title[0].toUpperCase();
    if (constants.alphabet.includes(firstCharUpper)) {
      notesGroupedDict[firstCharUpper].push(searchResult);
    } else {
      notesGroupedDict[specialCharGroupTitle].push(searchResult);
    }
  });

  const notesGroupedArray: ResultGroup[] = [];
  Object.entries(notesGroupedDict).forEach(([name, results]) => {
    if (results.length) {
      notesGroupedArray.push({
        name,
        searchResults: results.sort((a, b) => a.title.localeCompare(b.title)),
      });
    }
  });

  notesGroupedArray.sort((a, b) => a.name.localeCompare(b.name));
  return notesGroupedArray;
}

function openNote(href: string, event?: Event): void {
  eventBus.emit("navigate", { href, event });
}

</script>

<template>
  <div class="mb-4">
    <!-- Input -->
    <SearchInput :initial-value="searchTerm ?? undefined" class="mb-1" />

    <!-- Searching -->
    <div
      v-if="searchResults == null || searchResults.length === 0"
      class="h-100 d-flex flex-column justify-content-center"
    >
      <LoadingIndicator
        :failed="searchFailed"
        :failed-icon="searchFailedIcon ?? undefined"
        :failed-message="searchFailedMessage"
      />
    </div>
    <div v-else>
      <!-- Controls -->
      <div class="mb-3">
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
          :class="{ 'mb-3': searchResultsIncludeHighlights && showHighlights }"
        >
          <p>{{result.score.toFixed(5)}}</p>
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

.result p {
  margin: 0;
}

.result-title {
  color: var(--colour-text);
}

.last-modified {
  color: var(--colour-text);
  font-size: 12px;
}

.result-contents {
  color: var(--colour-text);
}
</style>

<style lang="scss">
@use "../colours";

.match {
  font-weight: bold;
  color: var(--colour-brand);
}

.tag {
  color: white;
  font-size: 14px;
  background-color: var(--colour-brand);
  padding: 2px 6px;
  border-radius: 4px;
}
</style>
