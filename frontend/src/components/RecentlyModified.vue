<script setup lang="ts">
import {computed,ref, onMounted} from "vue";
import {eventBus} from "../eventBus.js";
import Icon from "../ui/Icon.vue";
import LoadingIndicator from "./LoadingIndicator.vue";
import {SearchResult} from "../classes.js";
import api from "../api.js";
import {SearchResultModel} from "../types.js";

const props = defineProps<{ maxNotes?: number }>();

const notes = ref<SearchResult[] | null>(null);
const columns = ["Name", "Folder", "Tags", "Modified"] as const;
type Column = typeof columns[number];
const defaultSort = {column: "Modified", descending: true} as const;
const sort = ref<{column: Column, descending: boolean}>(defaultSort);

function toggleSort(column: Column): void {
  if (sort.value.column !== column || column === "Modified" && sort.value.descending) {
    sort.value = {column, descending: false};
  } else if (sort.value.descending) {
    sort.value = defaultSort;
  } else {
    sort.value = {column, descending: true};
  }
}

const sorted = computed(() => {
  const list = notes.value ?? [];
  if (sort.value.column === "Modified" && sort.value.descending) return list;
  const {column, descending} = sort.value;
  return [...list].sort((left, right) => {
    const a = descending ? right : left;
    const b = descending ? left : right;
    switch (column) {
    case "Name": return a.name.localeCompare(b.name);
    case "Folder": return a.folder.localeCompare(b.folder);
    case "Tags": return a.tags.join(" ").localeCompare(b.tags.join(" "));
    case "Modified": return (a.lastModified ?? 0) - (b.lastModified ?? 0);
    }
  });
});
const tags = ref<string[] | null>(null);
const loadingFailed = ref(false);
const loadingFailedMessage = ref("Failed to load notes");
const loadingFailedIcon = ref<string | null>(null);

function getNotes(): void {
  loadingFailed.value = false;
  api<SearchResultModel[]>("/api/search", {
    params: {
      term: "*",
      sort: "lastModified",
      order: "desc",
      limit: props.maxNotes,
    },
  })
    .then((response) => {
      notes.value = response.map(item => new SearchResult(item));
      if (notes.value.length === 0) {
        loadingFailedMessage.value = "Click the 'New note' button at the top of the page to add your first note";
        loadingFailedIcon.value = "pencil";
        loadingFailed.value = true;
      }
    })
    .catch((error) => {
      loadingFailed.value = true;
      eventBus.emit("unhandled-server-error", {error});
    });
}

const tagsFailed = ref(false);

async function getTags(): Promise<void> {
  try {
    tags.value = await api<string[]>("/api/tags");
  } catch (error) {
    tagsFailed.value = true;
    eventBus.emit("unhandled-server-error", {error});
  }
}

function openNote(href: string, event?: Event): void {
  eventBus.emit("navigate", {href, event});
}

function openTag(tag: string, event?: Event): void {
  eventBus.emit("navigate", {href: "/search?term=" + encodeURIComponent("#" + tag), event});
}

onMounted(() => {
  getNotes();
  getTags();
});
</script>

<template>
  <div class="justify-content-top">
    <!-- Loading -->
    <div v-if="notes === null || notes.length === 0" class="h-100 d-flex flex-column justify-content-center">
      <LoadingIndicator
        :failed="loadingFailed"
        :failed-message="loadingFailedMessage"
        :failed-icon="loadingFailedIcon ?? undefined"
        :show-loader="false"
      />
    </div>
    <template v-else>
      <div class="tools">
        <small>{{ sorted.length }} notes</small>
      </div>
      <div class="file head">
        <div v-for="column in columns" :key="column" class="heading">
          <button type="button" @click="toggleSort(column)">
            {{ column }}
            <template v-if="sort.column === column">
              <Icon :name="sort.descending ? 'arrow-down' : 'arrow-up'" />
              <span class="visually-hidden">{{ sort.descending ? "descending" : "ascending" }}</span>
            </template>
          </button>
          <details v-if="column === 'Tags' && !tagsFailed && tags?.length">
            <summary aria-label="Browse tags" title="Browse tags"><Icon name="chevron-down" /></summary>
            <div class="tags">
              <a v-for="tag in tags" :key="tag" class="tag" :href="'/search?term=' + encodeURIComponent('#' + tag)"
                @click.prevent="openTag(tag, $event)">#{{ tag }}</a>
            </div>
          </details>
        </div>
      </div>
      <a v-for="note in sorted" :key="note.title" class="file" :href="note.href" @click.prevent="openNote(note.href, $event)">
        <span>{{ note.name }}</span><span>/{{ note.folder }}</span>
        <span><span v-for="tag in note.tags" :key="tag" class="tag me-1">#{{ tag }}</span></span>
        <time>{{ note.lastModifiedAsString }}</time>
      </a>
    </template>
  </div>
</template>

<style scoped>
.tools { display:flex; align-items:center; gap:15px; font-size:13px; margin-bottom:8px; }
.heading { display:flex; align-items:center; gap:4px; }
.heading:last-child { justify-content:flex-end; }
details { position:relative; }
summary { list-style:none; cursor:pointer; padding:0 4px; }
summary::-webkit-details-marker { display:none; }
details[open] summary { transform:rotate(180deg); }
.tags {
  display:flex; flex-wrap:wrap; gap:5px; background:var(--colour-background-elevated);
  border:1px solid var(--colour-border); position:absolute; right:0; z-index:1; padding:10px;
  max-height:40vh; overflow:auto; width:min(340px,60vw); border-radius:6px;
}
.file {
  display:grid; grid-template-columns:minmax(0,1.3fr) minmax(0,1fr) 184px 132px; align-items:center;
  gap:10px; padding:4px 9px; min-height:34px; border-bottom:1px solid var(--colour-border);
  color:var(--colour-text-muted); text-decoration:none; font-size:13px;
}
.file > span { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
.file > :last-child { text-align:right; font-size:12px; }
.head { background:var(--colour-background-elevated); min-height:30px; border-radius:5px 5px 0 0; }
.head button { background:none; border:0; padding:0; color:inherit; text-align:left; white-space:nowrap; }
.head button:hover { color:var(--colour-text); }
a.file > :first-child { color:var(--colour-text); font-size:14px; font-weight:500; }
a.file:hover { background:var(--colour-background-highlight); }
@media(max-width:1000px){
  .file { grid-template-columns:1fr 1fr 132px; }
  .file > :nth-child(3) { display:none; }
}
@media(max-width:600px){
  .file { grid-template-columns:1fr 118px; }
  .file > :nth-child(2) { display:none; }
}
</style>
