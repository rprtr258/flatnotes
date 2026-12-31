<script setup lang="ts">
import {computed, ref} from "vue";
import Modal from "../ui/Modal.vue";
import SearchIcon from "../ui/SearchIcon.vue";
import SearchKeys from "./SearchKeys.vue";
import SearchInput from "./SearchInput.vue";
import {useNoteSearch, useResultSelection} from "../composables/useNoteSearch.js";
import {Note} from "../classes.js";
import {systemNotes} from "../systemNotes.js";
import {eventBus} from "../eventBus.js";

const props = defineProps<{ modelValue: boolean }>();

const emit = defineEmits<{
  "update:modelValue": [value: boolean],
}>();

const term = ref("");
const {results: matches, failed} = useNoteSearch(() => "*");
const results = computed(() => {
  const filter = term.value.toLowerCase().trim().replace(/\.md$/, "");
  const shortcuts = systemNotes.filter(note => note.title.toLowerCase().includes(filter));
  const ordinary = (matches.value ?? []).filter(match =>
    match.title.toLowerCase().includes(filter) && !shortcuts.some(s => s.title === match.title),
  ).slice(0, 50);
  if (matches.value === null && shortcuts.length === 0) return null;
  return filter !== "" ? [...shortcuts, ...ordinary] : [...ordinary, ...shortcuts];
});
const {selected, select, move, openSelected} = useResultSelection(results, openNote);

function openNote(note: Note) {
  eventBus.emit("navigate", {href: note.href});
  emit("update:modelValue", false);
}
</script>

<template>
  <Modal finder="file"
    :model-value="props.modelValue"
    :hide-header="true"
    :hide-footer="true"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div ref="container" class="open-modal">
      <div class="finder-input">
        <SearchIcon file />
        <SearchInput
          compact
          placeholder="Open file by name or path…"
          :initial-value="term"
          @search="term = $event"
          @move="move"
          @open="openSelected"
        />
      </div>
      <ul v-if="results?.length" class="open-modal-list">
        <li
          v-for="result in results"
          :key="result.title"
          :class="{ selected: result === selected }"
          @click="openNote(result)"
          @mousemove="select(result)"
        >
          <span>{{ result.name }}</span>
          <small>{{ result.folder }}</small>
          <time v-if="result.lastModified !== null">{{ result.lastModifiedAsString }}</time>
        </li>
      </ul>
      <div v-else-if="results" class="open-modal-empty">{{ failed ? "Search failed" : "No notes found" }}</div>
    </div>
    <SearchKeys :count="results?.length" />
  </Modal>
</template>

<style lang="scss" scoped>
@use "../colours";

.open-modal-list {
  list-style:none;
  padding:6px 8px;
  margin:0;
  max-height:51vh;
  overflow:auto;

  li {
    display:grid;
    grid-template-columns:1.15fr 1fr 132px;
    gap:10px;
    padding:7px 10px;
    align-items:center;
    border-radius:5px;
    cursor:pointer;
    span, small { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
    small, time { font-size:12px; color:var(--colour-text-muted); }
    &.selected { background:var(--colour-background-highlight); color:var(--colour-brand); }
  }
}
.open-modal-empty { padding:22px; color:var(--colour-text-muted); }
@media (max-width:560px) {
  .open-modal-list li { grid-template-columns:1fr 1fr; time { display:none; } }
}
</style>
