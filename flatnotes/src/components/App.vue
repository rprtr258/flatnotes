<script setup lang="ts">
import {computed, ref, watch, onMounted, onUnmounted, nextTick} from "vue";

import {configuration, refreshConfig} from "../config.js";
import NavBar from "./NavBar.vue";
import {saveNote} from "../notes.js";
import {Note} from "../classes.js";
import Icon from "../ui/Icon.vue";
import SearchIcon from "../ui/SearchIcon.vue";
import SearchKeys from "./SearchKeys.vue";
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
const actionsTarget = ref<HTMLElement | null>(null);
const noteTitle = ref<string | null>(null);
const searchTerm = ref<string | null>(null);
const darkTheme = ref(false);
const pageResults = ref<InstanceType<typeof SearchResults> | null>(null);
const modalResults = ref<InstanceType<typeof SearchResults> | null>(null);
const modalTerm = ref("");
const searchModalOpen = ref(false);
const openModalOpen = ref(false);

const explorerVisible = ref(localStorage.getItem("explorerVisible") !== "false");
watch(explorerVisible, visible => localStorage.setItem("explorerVisible", String(visible)));

const mobile = ref(window.innerWidth < 851);
const mobileExplorer = ref(false);
const mobileInspector = ref(false);
const inspectorVisible = ref(localStorage.getItem("inspectorVisible") !== "false");
const showExplorer = computed(() => mobile.value ? mobileExplorer.value : explorerVisible.value);
const showInspector = computed(() => mobile.value ? mobileInspector.value : inspectorVisible.value);
const page = computed(() => {
  if (currentView.value === views.search) return "Search";
  if (currentView.value === views.todos) return "Todos";
  return currentView.value === views.note && noteTitle.value === null ? "New note" : "";
});
const azHref = constants.basePaths.search + "?" + new URLSearchParams({
  term: "*", sortBy: String(constants.searchSortOptions.title), showHighlights: "false",
}).toString();

function toggleExplorer() {
  if (mobile.value) {
    mobileInspector.value = false;
    mobileExplorer.value = !mobileExplorer.value;
  } else explorerVisible.value = !explorerVisible.value;
}

function toggleInspector() {
  if (mobile.value) {
    mobileExplorer.value = false;
    mobileInspector.value = !mobileInspector.value;
  } else {
    inspectorVisible.value = !inspectorVisible.value;
    localStorage.setItem("inspectorVisible", String(inspectorVisible.value));
  }
}

const minWidth = 160;
const maxWidth = ref(Math.floor(window.innerWidth / 2));
const storedWidth = Number(localStorage.getItem("explorerWidth"));
const preferredWidth = ref(Number.isFinite(storedWidth) && storedWidth !== 0 ? storedWidth : 215);
const dragWidth = ref<number | null>(null);
const explorerWidth = computed(() => clampWidth(dragWidth.value ?? preferredWidth.value));
let drag: {id: number, x: number, width: number} | null = null;

function updateMaxWidth() {
  mobile.value = window.innerWidth < 851;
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
  mobileExplorer.value = false;
  mobileInspector.value = false;
  openModalOpen.value = false;
  noteTitle.value = null;
  searchTerm.value = null;
  const path = window.location.pathname.split("/");
  const basePath = `/${path[1]}`;
  searchModalOpen.value = false;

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
    updateDocumentTitle(noteTitle.value);
    currentView.value = views.note;
  }
}

const editor = ref<{flush(): Promise<boolean>, readonly deleting: boolean, jumpToLocation(): void} | null>(null);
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
  const previousTitle = noteTitle.value;
  route();
  if (previousTitle !== null && previousTitle !== "" && previousTitle === noteTitle.value) editor.value?.jumpToLocation();
}

function noteDeletedToast(title:string, content:string): void {
  toast("Note deleted", {
    timeout:10000,
    undo:async () => {
      try {
        const restored = await saveNote(null, title, content);
        if (title === "CONFIG") void refreshConfig();
        await navigate(new Note(restored.title).href);
      } catch {
        toast("Could not restore the note. Check whether the name is already in use.", {variant:"danger"});
      }
    },
  });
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

function textSearch() {
  mobileExplorer.value = false;
  openModalOpen.value = false;
  modalTerm.value = "";
  searchModalOpen.value = true;
}

function openFiles() {
  mobileExplorer.value = false;
  searchModalOpen.value = false;
  openModalOpen.value = true;
}

function openSearch(): void {
  if (([views.home, views.search] as number[]).includes(currentView.value)) {
    focusSearchInput();
    eventBus.emit("highlight-search-input");
  } else {
    textSearch();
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

function handleShortcut(event: KeyboardEvent) {
  if (event.key === "Escape" && mobile.value && !searchModalOpen.value && !openModalOpen.value) {
    mobileExplorer.value = false;
    mobileInspector.value = false;
  }
  if (!event.ctrlKey || event.shiftKey || event.altKey || event.metaKey || event.isComposing) return;
  if (event.code !== "KeyK" && event.code !== "Slash") return;
  if (document.body.classList.contains("modal-open") && !searchModalOpen.value && !openModalOpen.value) return;
  event.preventDefault();
  event.stopPropagation();
  if (event.code === "KeyK") openFiles();
  else if (openModalOpen.value) textSearch();
  else openSearch();
}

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
  window.addEventListener("keydown", handleShortcut, true);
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
  window.removeEventListener("keydown", handleShortcut, true);
});
</script>

<template>
  <div class="d-flex flex-column h-100">
    <Modal v-model="searchModalOpen" finder="text" hide-header hide-footer>
      <div class="finder-input">
        <SearchIcon />
        <SearchInput compact placeholder="Search text across notes…" :initial-value="modalTerm"
          @search="modalTerm = $event" @move="modalResults?.move($event)" @open="modalResults?.openSelected()" />
      </div>
      <SearchResults ref="modalResults" :search-term="modalTerm" modal />
      <SearchKeys :count="modalResults?.count">
        <button class="bttn tag" @click="navigate('/search?term=' + encodeURIComponent(modalTerm))">All results ↗</button>
      </SearchKeys>
    </Modal>
    <OpenModal v-if="openModalOpen" v-model="openModalOpen" />

    <NavBar :page="page" :title="noteTitle" :explorer-visible="showExplorer" :inspector-visible="showInspector"
      @toggle-explorer="toggleExplorer" @toggle-inspector="toggleInspector">
      <div ref="actionsTarget" class="d-flex align-items-center gap-1"></div>
    </NavBar>
    <div class="d-flex flex-grow-1 main-layout">
      <button v-if="mobile && (showExplorer || showInspector)" class="scrim" aria-label="Close sidebar"
        @click="mobileExplorer = mobileInspector = false" />
      <aside v-show="showExplorer && dragWidth !== 0" id="explorer" class="sidebar"
        :style="{width: explorerWidth + 'px'}" aria-label="Explorer">
        <nav class="shortcuts">
          <a class="bttn" href="/" @click.prevent="navigate('/', $event)"><Icon name="house" /> Home</a>
          <a class="bttn" href="/search" @click.prevent="navigate('/search', $event)"><Icon name="search" /> Search</a>
          <button class="bttn" @click="openFiles"><SearchIcon file /> Open file <kbd>Ctrl K</kbd></button>
          <button class="bttn" @click="textSearch"><SearchIcon /> Search text <kbd>Ctrl /</kbd></button>
        </nav>
        <TreeExplorer :active-title="noteTitle" />
        <div class="utilities">
          <a class="bttn" :href="azHref" title="All notes" @click.prevent="navigate(azHref, $event)">A–Z</a>
          <a class="bttn" href="/todos" @click.prevent="navigate('/todos', $event)"><Icon name="check2-square" /> Todos</a>
          <button id="theme-button" class="bttn" title="Toggle theme" aria-label="Toggle theme" @click="toggleTheme">
            <Icon :name="darkTheme ? 'sun' : 'moon'" />
          </button>
        </div>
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
        <div v-if="currentView === views.home || currentView === views.search" class="page">
          <div class="page-title">
            <h1>{{ currentView === views.home ? "Overview" : "Search" }}</h1>
            <SearchInput :initial-value="searchTerm ?? undefined" placeholder="Search all notes…"
              @search="search" @move="pageResults?.move($event)" @open="pageResults?.openSelected()" />
          </div>
          <RecentlyModified v-if="currentView === views.home" />
          <SearchResults v-else ref="pageResults" :search-term="searchTerm" />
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
          :show-inspector="showInspector"
          :actions-target="actionsTarget"
          @jump="mobileInspector = false"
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
  display: flex;
  flex-direction: column;
  padding: 0 8px;
  background: var(--colour-background-tint);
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

.shortcuts {
  padding: 6px 0;
  border-bottom: 1px solid var(--colour-border);
  margin-bottom: 9px;
  .bttn { width:100%; display:flex; align-items:center; gap:8px; padding:5px 8px; font-size:13px; }
  kbd { margin-left:auto; }
}
.utilities {
  display:flex;
  align-items:center;
  justify-content:space-between;
  padding:5px 0;
  border-top:1px solid var(--colour-border);
  font-size:13px;
}
.page, .todos-view { padding:14px 18px; overflow:auto; }
.page-title {
  display:flex;
  align-items:center;
  gap:20px;
  margin-bottom:15px;
  h1 { font-size:26px; font-weight:650; letter-spacing:-.7px; margin:0; }
  form { max-width:450px; margin-left:auto; }
}
.scrim { position:fixed; inset:36px 0 0; background:#0005; z-index:3; border:0; }
@media (max-width:850px) {
  .sidebar { position:fixed; inset:36px auto 0 0; width:min(270px,90vw) !important; z-index:4; }
  .resize-handle { display:none; }
  .page-title { flex-wrap:wrap; gap:10px; }
  .page-title form { max-width:none; }
}
</style>
