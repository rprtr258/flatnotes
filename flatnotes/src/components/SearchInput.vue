<script setup lang="ts">
import {ref, watch, onMounted, onUnmounted} from "vue";
import {eventBus} from "../eventBus";

const props = defineProps<{ initialValue?: string }>();
const emit = defineEmits<{ search: [term: string]; submit: [term: string] }>();
const query = ref(props.initialValue ?? "");
const includeHighlightClass = ref(false);
const input = ref<HTMLInputElement | null>(null);
let timer: number | undefined;

watch(() => props.initialValue, value => {
  window.clearTimeout(timer);
  if (query.value.trim() !== (value ?? "")) query.value = value ?? "";
});

watch(query, value => {
  window.clearTimeout(timer);
  const term = value.trim();
  if (term === (props.initialValue ?? "")) return;
  if (!term) emit("search", "");
  else timer = window.setTimeout(() => emit("search", term), 150);
});

function submit() {
  window.clearTimeout(timer);
  emit("submit", query.value.trim());
}

let highlightTimer: number | undefined;
function highlightSearchInput(): void {
  includeHighlightClass.value = true;
  highlightTimer = window.setTimeout(() => {
    includeHighlightClass.value = false;
  }, 1500);
}

onMounted(() => {
  input.value?.focus();

  eventBus.on("highlight-search-input", highlightSearchInput);
});

onUnmounted(() => {
  window.clearTimeout(timer);
  eventBus.off("highlight-search-input", highlightSearchInput);
  if (highlightTimer) window.clearTimeout(highlightTimer);
});
</script>

<template>
  <form @submit.prevent="submit" class="w-100">
    <input
      id="search-input"
      ref="input"
      type="text"
      inputmode="search"
      class="form-control"
      :class="{ highlight: includeHighlightClass }"
      placeholder="Search"
      aria-label="Search notes"
      v-model="query"
    />
  </form>
</template>

<style lang="scss" scoped>
@use "../colours";

@keyframes highlight {
  from {
    background-color: var(--colour-background-highlight);
  }

  to {
    background-color: var(--colour-background-elevated);
  }
}

.highlight {
  animation-name: highlight;
  animation-duration: 1.5s;
}

#search-input {
  background-color: var(--colour-background-elevated);
  border-color: var(--colour-border);
  color: var(--colour-text);

  &:focus {
    background-color: var(--colour-background-elevated);
    color: var(--colour-text);
  }

  &::placeholder {
    color: var(--colour-text);
  }
}
</style>
