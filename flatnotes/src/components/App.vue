<script setup lang="ts">
import {computed, ref, watch, onMounted, onUnmounted, nextTick} from "vue";
import Mousetrap from "mousetrap";

import {configuration, refreshConfig} from "../config.js";
import NavBar from "./NavBar.vue";
import {Note} from "../classes.js";
import Logo from "./Logo.vue";
import SearchInput from "./SearchInput.vue";
import OpenModal from "./OpenModal.vue";
import SearchResults from "./SearchResults.vue";
import RecentlyModified from "./RecentlyModified.vue";
import NoteViewerEditor from "./NoteViewerEditor.vue";
import Todos from "./Todos.vue";
import TreeExplorer from "./TreeExplorer.vue";

import Modal from "../ui/Modal.vue";
import ToastHost from "../ui/ToastHost.vue";
import ConfirmModal from "../ui/ConfirmModal.vue";

import * as constants from "../constants.js";
import * as helpers from "../helpers.js";
import {eventBus} from "../eventBus.js";
import {toast} from "../composables/useToast.js";

const views = {
  home: 1,
  note: 2,
  search: 3,
  todos: 4,
} as const;

const currentView = ref<number>(views.home);
const noteTitle = ref<string | null>(null);
const openFolder = ref(false);
const searchTerm = ref<string | null>(null);
const darkTheme = ref(false);
const pageResults = ref<InstanceType<typeof SearchResults> | null>(null);
const modalResults = ref<InstanceType<typeof SearchResults> | null>(null);
const modalTerm = ref("");
const searchModalOpen = ref(false);
const openModalOpen = ref(false);

const explorerVisible = ref(localStorage.getItem("explorerVisible") !== "false");
watch(explorerVisible, visible => localStorage.setItem("explorerVisible", String(visible)));

const minWidth = 160;
const maxWidth = ref(Math.floor(window.innerWidth / 2));
const storedWidth = Number(localStorage.getItem("explorerWidth"));
const preferredWidth = ref(Number.isFinite(storedWidth) && storedWidth !== 0 ? storedWidth : 240);
const dragWidth = ref<number | null>(null);
const explorerWidth = computed(() => clampWidth(dragWidth.value ?? preferredWidth.value));
let drag: {id: number, x: number, width: number} | null = null;

function updateMaxWidth() {
  maxWidth.value = Math.floor(window.innerWidth / 2);
}

function clampWidth(width: number) {
  return Math.max(minWidth, Math.min(width, maxWidth.value));
}

function startResize(event: PointerEvent) {
  if (event.button !== 0 || drag !== null) return;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  drag = {id: event.pointerId, x: event.clientX, width: explorerWidth.value};
}

function resize(event: PointerEvent) {
  if (drag?.id !== event.pointerId) return;
  const width = drag.width + event.clientX - drag.x;
  dragWidth.value = width < minWidth / 2 ? 0 : clampWidth(width);
}

function finishResize() {
  if (dragWidth.value === 0) {
    explorerVisible.value = false;
  } else if (dragWidth.value !== null) {
    preferredWidth.value = dragWidth.value;
    saveWidth();
  }
  dragWidth.value = null;
  drag = null;
}

function saveWidth() {
  localStorage.setItem("explorerWidth", String(preferredWidth.value));
}

function adjustWidth(delta: number) {
  preferredWidth.value = clampWidth(explorerWidth.value + delta);
  saveWidth();
}

watch(darkTheme, (value) => {
  if (value) {
    document.body.classList.add("dark-theme");
  } else {
    document.body.classList.remove("dark-theme");
  }
});

function updateDocumentTitle(suffix?: string): void {
  window.document.title = (suffix !== undefined && suffix !== "" ? `${suffix} - ` : "") + "flatnotes";
}

function focusSearchInput(): void {
  const input = document.getElementById("search-input") as HTMLInputElement | null;
  if (input !== null) {
    input.focus();
    input.select();
  }
}

function route(): void {
  const path = window.location.pathname.split("/");
  const basePath = `/${path[1]}`;
  searchModalOpen.value = false;
  openFolder.value = false;

  if (basePath === constants.basePaths.home) {
    const home = configuration.value?.settings.ui.home;
    if (home !== undefined && home !== "") {
      history.replaceState(null, "", new Note(home).href);
      activeURL = location.href;
      noteTitle.value = home;
      updateDocumentTitle(home);
      currentView.value = views.note;
      return;
    }
    updateDocumentTitle();
    currentView.value = views.home;
    nextTick(() => focusSearchInput());
  } else if (basePath === constants.basePaths.search) {
    updateDocumentTitle("Search");
    searchTerm.value = helpers.getSearchParam(constants.params.searchTerm);
    currentView.value = views.search;
  } else if (basePath === constants.basePaths.todos) {
    updateDocumentTitle("Todos");
    currentView.value = views.todos;
  } else if (basePath === constants.basePaths.new) {
    updateDocumentTitle("New Note");
    currentView.value = views.note;
  } else if (basePath === constants.basePaths.note) {
    noteTitle.value = decodeURIComponent(path.slice(2).join("/"));
    if (location.search === "?folder" && noteTitle.value.endsWith("/index")) {
      openFolder.value = true;
      history.replaceState(null, "", location.pathname);
      activeURL = location.href;
    }
    updateDocumentTitle(noteTitle.value);
    currentView.value = views.note;
  }
}

const editor = ref<{flush(): Promise<boolean>, readonly deleting: boolean} | null>(null);
let navigation = 0;
let activeURL = location.href;

async function navigate(href: string, event?: Event, pop = false): Promise<void> {
  if ((event as MouseEvent | undefined)?.ctrlKey === true) {
    window.open(href);
    return;
  }
  const id = ++navigation;
  const saved = editor.value === null || await editor.value.flush();
  if (id !== navigation) return;
  if (!saved && (editor.value?.deleting === true || !window.confirm("Your changes couldn’t be saved. Leave and discard them?"))) {
    if (pop) history.pushState(null, "", activeURL);
    return;
  }
  if (!pop) history.pushState(null, "", href);
  activeURL = location.href;
  noteTitle.value = null;
  searchTerm.value = null;
  route();
}

function noteDeletedToast(): void {
  toast("Note deleted ✓", {variant: "success"});
}

function search(term: string) {
  if (currentView.value === views.search) {
    helpers.setSearchParam(constants.params.searchTerm, term);
    activeURL = location.href;
    searchTerm.value = term;
  } else if (term !== "") {
    navigate(`${constants.basePaths.search}?${constants.params.searchTerm}=${encodeURIComponent(term)}`);
  }
}

function openSearch(): void {
  if (([views.home, views.search] as number[]).includes(currentView.value)) {
    focusSearchInput();
    eventBus.emit("highlight-search-input");
  } else {
    modalTerm.value = "";
    searchModalOpen.value = true;
  }
}

function unhandledServerErrorToast(error: unknown): void {
  console.log(error);
  toast("Unknown error communicating with the server. Please try again.", {variant: "danger"});
}

function toggleTheme(): void {
  darkTheme.value = !darkTheme.value;
  localStorage.setItem("darkTheme", String(darkTheme.value));
}

function updateNoteTitle(title: string): void {
  if (location.href === activeURL) {
    history.replaceState(null, "", new Note(title).href);
    activeURL = location.href;
  }
  noteTitle.value = title;
  updateDocumentTitle(title);
}

eventBus.on("navigate", (payload) => navigate(payload.href, payload.event));
eventBus.on("unhandled-server-error", (payload) => unhandledServerErrorToast(payload.error));
eventBus.on("update-note-title", (payload) => updateNoteTitle(payload.title));

Mousetrap.bind("ctrl+/", () => {
  openSearch();
  return false;
});

Mousetrap.bind("ctrl+k", () => {
  openModalOpen.value = true;
  return false;
});

const systemTheme = typeof window.matchMedia === "function"
  ? window.matchMedia("(prefers-color-scheme: dark)")
  : undefined;
function applyTheme() {
  const theme = configuration.value?.settings.ui.theme;
  const local = localStorage.getItem("darkTheme");
  darkTheme.value = theme === undefined || theme === "auto"
    ? (local === null ? systemTheme?.matches === true : local === "true")
    : theme === "dark";
}
applyTheme();
watch(() => configuration.value?.settings.ui.theme, applyTheme);
route();
void refreshConfig().then(() => {
  if (currentView.value === views.home && location.pathname === "/" && (configuration.value?.settings.ui.home ?? "") !== "") route();
});

let refreshTimer: number;
function refreshVisible() {
  if (!document.hidden) void refreshConfig();
}
function onPopState(): void {
  void navigate(location.href, undefined, true);
}

onMounted(() => {
  systemTheme?.addEventListener("change", applyTheme);
  refreshTimer = window.setInterval(refreshVisible, 15000);
  window.addEventListener("focus", refreshVisible);
  window.addEventListener("resize", updateMaxWidth);
  window.addEventListener("popstate", onPopState);
});

onUnmounted(() => {
  systemTheme?.removeEventListener("change", applyTheme);
  window.clearInterval(refreshTimer);
  window.removeEventListener("focus", refreshVisible);
  window.removeEventListener("resize", updateMaxWidth);
  window.removeEventListener("popstate", onPopState);
  eventBus.off("navigate");
  eventBus.off("unhandled-server-error");
  eventBus.off("update-note-title");
  Mousetrap.unbind("ctrl+/");
  Mousetrap.unbind("ctrl+k");
});
</script>

<template>
  <div class="d-flex flex-column h-100">
    <!-- Search Modal -->
    <Modal v-model="searchModalOpen" :hide-header="true" :hide-footer="true">
      <SearchInput
        :initial-value="modalTerm"
        @search="modalTerm = $event"
        @move="modalResults?.move($event)"
        @open="modalResults?.openSelected()"
      />
      <SearchResults ref="modalResults" :search-term="modalTerm" modal class="mt-2 overflow-auto" style="max-height: 60vh" />
    </Modal>

    <!-- Open Modal (Ctrl+K) -->
    <OpenModal v-if="openModalOpen" v-model="openModalOpen" />

    <!-- Nav Bar -->
    <NavBar
      class="w-100 mb-5"
      :show-logo="currentView !== views.home"
      :explorer-visible="explorerVisible"
      @toggle-explorer="explorerVisible = !explorerVisible"
      :dark-theme="darkTheme"
      @toggle-theme="toggleTheme()"
    ></NavBar>

    <!-- Main layout: sidebar + content -->
    <div class="d-flex flex-row flex-grow-1 main-layout">
      <aside
        id="explorer"
        class="sidebar d-none"
        :class="{'d-md-block': explorerVisible && dragWidth !== 0}"
        :style="{width: explorerWidth + 'px'}"
        aria-label="Explorer"
      >
        <TreeExplorer :active-title="noteTitle" />
        <div
          class="resize-handle"
          role="separator"
          tabindex="0"
          aria-label="Explorer width"
          aria-orientation="vertical"
          aria-controls="explorer"
          :aria-valuemin="minWidth"
          :aria-valuemax="maxWidth"
          :aria-valuenow="explorerWidth"
          @pointerdown.prevent="startResize"
          @pointermove="resize"
          @lostpointercapture="finishResize"
          @keydown.left.prevent="adjustWidth(-16)"
          @keydown.right.prevent="adjustWidth(16)"
        />
      </aside>
      <div class="main-content d-flex flex-column flex-grow-1">
        <div
          v-if="currentView === views.home || currentView === views.search"
          class="d-flex flex-column flex-grow-1"
          :class="currentView === views.home
            ? 'home-view align-self-center justify-content-center align-items-center w-100'
            : 'search-results-view'"
        >
          <Logo v-if="currentView === views.home" class="mb-3" />
          <SearchInput
            :initial-value="searchTerm ?? undefined"
            :class="currentView === views.home ? 'search-input mb-4' : 'mb-1'"
            @search="search"
            @move="pageResults?.move($event)"
            @open="pageResults?.openSelected()"
          />
          <div v-if="currentView === views.home">
            <RecentlyModified class="recently-modified" :max-notes="5" />
          </div>
          <SearchResults v-else ref="pageResults" :search-term="searchTerm" class="flex-grow-1" />
        </div>

        <!-- Todos -->
        <div
          v-if="currentView === views.todos"
          class="flex-grow-1 todos-view d-flex flex-column"
        >
          <Todos class="flex-grow-1" />
        </div>

        <!-- Note -->
        <NoteViewerEditor
          ref="editor"
          v-if="currentView === views.note"
          class="flex-grow-1"
          :title-to-load="noteTitle"
          :open-folder="openFolder"
          @note-deleted="noteDeletedToast"
        ></NoteViewerEditor>
      </div>
    </div>

    <!-- Global overlays -->
    <ToastHost />
    <ConfirmModal />
  </div>
</template>

<style lang="scss" scoped>
@use "../colours";

.main-layout {
  min-height: 0;
}

.sidebar {
  position: relative;
  flex-shrink: 0;
  border-right: 1px solid var(--colour-border);
}

.resize-handle {
  position: absolute;
  inset: 0 -5px 0 auto;
  width: 9px;
  cursor: col-resize;
  touch-action: none;
  user-select: none;
  z-index: 1;

  &:hover, &:active, &:focus-visible {
    background: linear-gradient(to right, transparent 3px, var(--colour-text-muted) 3px 6px, transparent 6px);
  }
}

.main-content {
  min-width: 0;
  min-height: 0;
}

.home-view {
  max-width: 500px;
}

.search-results-view {
  max-width: 700px;
}

.todos-view {
  max-width: 700px;
}

.search-input {
  box-shadow: 0 0 20px var(--colour-shadow);
}

.recently-modified {
  // Prevent UI from moving during load
  min-height: 190px;
}
</style>
