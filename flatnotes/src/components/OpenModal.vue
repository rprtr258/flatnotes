<script setup lang="ts">
import {computed, ref} from "vue";
import Modal from "../ui/Modal.vue";
import Icon from "../ui/Icon.vue";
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
const {results: matches, failed} = useNoteSearch(() => term.value, 50);
const results = computed(() => {
  const filter = term.value.toLowerCase().trim().replace(/\.md$/, "");
  const shortcuts = systemNotes.filter(note => note.title.toLowerCase().includes(filter));
  const ordinary = (matches.value ?? []).filter(match => !shortcuts.some(s => s.title === match.title));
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
  <Modal
    :model-value="props.modelValue"
    :hide-header="true"
    :hide-footer="true"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div ref="container" class="open-modal">
      <div class="open-modal-input-row">
        <Icon name="search" />
        <SearchInput
          compact
          placeholder="Open a note…"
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
          {{ result.title }}
        </li>
      </ul>
      <div v-else-if="results" class="open-modal-empty">{{ failed ? "Search failed" : "No notes found" }}</div>
    </div>
  </Modal>
</template>

<style lang="scss" scoped>
@use "../colours";

.open-modal {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.open-modal-input-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  border-bottom: 1px solid var(--colour-border);
  padding-bottom: 0.5rem;

  :deep(svg), :deep(.bi) {
    color: var(--colour-text-muted);
    flex-shrink: 0;
  }
}

.open-modal-list {
  list-style: none;
  margin: 0;
  padding: 0;
  max-height: 300px;
  overflow-y: auto;

  li {
    padding: 0.4rem 0.5rem;
    border-radius: 0.25rem;
    cursor: pointer;
    color: var(--colour-text);

    &.selected {
      background-color: var(--colour-background-highlight);
    }
  }
}

.open-modal-empty {
  color: var(--colour-text-muted);
  padding: 0.25rem 0.5rem;
}
</style>
