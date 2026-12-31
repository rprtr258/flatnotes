<script setup lang="ts">
import {computed} from "vue";
import * as constants from "../constants";
import {eventBus} from "../eventBus";
import Logo from "./Logo.vue";
import Icon from "../ui/Icon.vue";
import {vTooltip} from "../ui/tooltip";

withDefaults(
  defineProps<{
    explorerVisible: boolean;
    showLogo?: boolean;
    darkTheme?: boolean;
  }>(),
  {
    showLogo: true,
    darkTheme: false,
  },
);

defineEmits<{
  toggleExplorer: [];
  toggleTheme: [];
  search: [];
}>();

const azHref = computed(() => {
  const sp = new URLSearchParams();
  sp.set(constants.params.searchTerm, "*");
  sp.set(constants.params.sortBy, String(constants.searchSortOptions.title));
  sp.set(constants.params.showHighlights, String(false));
  return `${constants.basePaths.search}?${sp.toString()}`;
});

function navigate(href: string, event?: Event): void {
  eventBus.emit("navigate", { href, event });
}
</script>

<template>
  <div class="d-flex justify-content-between align-items-center">
    <div class="d-flex align-items-center">
      <button
        type="button"
        class="bttn d-none d-md-flex me-2"
        aria-controls="explorer"
        :aria-expanded="explorerVisible"
        :aria-label="explorerVisible ? 'Hide explorer' : 'Show explorer'"
        v-tooltip="explorerVisible ? 'Hide explorer' : 'Show explorer'"
        @click="$emit('toggleExplorer')"
      >
        <Icon name="layout-sidebar" />
      </button>
      <a
        :href="constants.basePaths.home"
        @click.prevent="navigate(constants.basePaths.home, $event)"
      >
        <Logo :class="{ invisible: !showLogo }" responsive />
      </a>
    </div>

    <!-- Buttons -->
    <div class="d-flex">
      <!-- New Note -->
      <a
        :href="constants.basePaths.new"
        class="bttn"
        @click.prevent="navigate(constants.basePaths.new, $event)"
        v-tooltip="'Create a New Note'"
      >
        <Icon name="plus-circle" /> New
      </a>

      <!-- Theme Toggle -->
      <button
        type="button"
        id="theme-button"
        class="bttn"
        @click="$emit('toggleTheme')"
        v-tooltip="'Toggle Theme'"
      >
        <Icon :name="darkTheme ? 'sun' : 'moon'" />
      </button>

      <!-- A-Z -->
      <a
        :href="azHref"
        class="bttn"
        @click.prevent="navigate(azHref, $event)"
        v-tooltip="'Show All Notes'"
        >A-Z</a
      >

      <!-- Todos -->
      <a
        :href="constants.basePaths.todos"
        class="bttn"
        @click.prevent="navigate(constants.basePaths.todos, $event)"
        v-tooltip="'Show All Todos'"
        >
        <Icon name="check2-square" />
      </a>

      <!-- Search -->
      <button
        type="button"
        id="search-button"
        class="bttn"
        @click="$emit('search')"
        v-tooltip="'Search (Keyboard Shortcut: /)'"
      >
        <Icon name="search" />
      </button>
    </div>
  </div>
</template>

<style lang="scss" scoped>
[aria-controls="explorer"].fn-tooltip-visible::after {
  left: 0;
  transform: none;
}

#search-button.fn-tooltip-visible::after {
  left: auto;
  right: 0;
  transform: none;
}

// Use visibility hidden instead of v-show to maintain consistent height
.invisible {
  visibility: hidden;
}
</style>
