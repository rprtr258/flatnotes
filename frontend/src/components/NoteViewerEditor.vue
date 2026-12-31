<script setup lang="ts">
import {computed, ref, watch, onBeforeUnmount, nextTick} from "vue";
import * as constants from "../constants.js";
import {eventBus} from "../eventBus.js";
import NoteInspector from "./NoteInspector.vue";
import Doctor from "./Doctor.vue";
import {refreshConfig, configDraft, Issue} from "../config.js";
import {localIssues} from "../editor/plugins/config.js";
import LoadingIndicator from "./LoadingIndicator.vue";
import MarkdownEditor from "../editor/MarkdownEditor.vue";
import Icon from "../ui/Icon.vue";
import {removeNote, saveNote} from "../notes.js";
import {cheatsheetTitle} from "../systemNotes.js";
import {Note} from "../classes.js";
import api, {ApiError} from "../api.js";
import {toast} from "../composables/useToast.js";
import {msgBoxConfirm} from "../composables/useModal.js";
import {NoteContentResponseModel} from "../types.js";

const props = defineProps<{ titleToLoad?: string | null, showInspector?: boolean, actionsTarget?: HTMLElement | null }>();
const emit = defineEmits<{ "note-deleted": [title:string, content:string], jump: [] }>();

const currentNote = ref<Note | null>(null);
const titleInput = ref("");
const initialContent = ref("");
const liveContent = ref("");
const titleField = ref<HTMLInputElement | null>(null);
const editingTitle = ref(false);
let previewTimer: number | undefined;

function startTitleEdit() {
  if (isVirtual.value) return;
  editingTitle.value = true;
  nextTick(() => {
    const field = titleField.value;
    if (field !== null) field.setSelectionRange(field.value.lastIndexOf("/") + 1, field.value.length);
  });
}

function updateTitle(event: Event) {
  titleInput.value = (event.target as HTMLInputElement).value;
  scheduleSave();
}

function updateContent() {
  scheduleSave();
  window.clearTimeout(previewTimer);
  previewTimer = window.setTimeout(() => {
    liveContent.value = markdownEditor.value?.getContent() ?? initialContent.value;
  }, 160);
}

function jump(line:number) {
  markdownEditor.value?.jumpToLine(line);
  emit("jump");
}
const editorKey = ref(0);
const noteLoadFailed = ref(false);
const noteLoadFailedIcon = ref<string | null>(null);
const noteLoadFailedMessage = ref("Failed to load Note");
const markdownEditor = ref<{
  getContent(): string,
  jumpToLocation(): void,
  jumpToLine(line:number): void,
  focus(): void,
  handleDrag(event: DragEvent): void,
  finishUploads(): Promise<void>,
  readonly uploading: boolean,
} | null>(null);

const isVirtual = computed(() => currentNote.value?.title.startsWith(".meta/") ?? false);
const configMode = computed(() => currentNote.value !== null && titleInput.value.trim() === "CONFIG" && !isVirtual.value);
const saving = ref(false);
const issues = ref<Issue[]>([]);
const checking = ref(false);
let checkTimer: number | undefined;
let validation: {content:string, result:Promise<boolean>} | undefined;
let version = 0;

function scheduleCheck(content = markdownEditor.value?.getContent() ?? initialContent.value) {
  const id = ++version;
  window.clearTimeout(checkTimer);
  validation = undefined;
  checking.value = configMode.value;
  issues.value = configMode.value ? localIssues(content) : [];
  if (configMode.value) checkTimer = window.setTimeout(() => {
    if (version === id) void checkConfig(content);
  }, 200);
}

function checkConfig(content:string): Promise<boolean> {
  if (validation?.content === content) return validation.result;
  window.clearTimeout(checkTimer);
  const id = version;
  checking.value = true;
  const result = api<{issues:Issue[]}>("/api/config/validate", {body:{content}})
    .then(data => {
      if (id !== version) return false;
      issues.value = data.issues;
      return issues.value.length === 0;
    })
    .catch(() => {
      if (id === version) {
        issues.value = [{line:1, column:1, message:"Cannot validate settings. Try again."}];
        validation = undefined;
      }
      return false;
    })
    .finally(() => { if (id === version) checking.value = false; });
  validation = {content,result};
  return result;
}

let timer: number | undefined;
let inFlight: Promise<boolean> | null = null;
let discarded = false;
let deleting = false;

function folderIndex(title: string) {
  return title.endsWith("/index") && !title.startsWith(".meta/");
}

let revision: string | undefined;
watch(() => props.titleToLoad, async (title, _, onCleanup) => {
  if (currentNote.value !== null && title === currentNote.value.title) return;
  const load = {stale: false};
  onCleanup(() => { load.stale = true; });
  currentNote.value = null;
  editingTitle.value = false;
  window.clearTimeout(previewTimer);
  window.clearTimeout(checkTimer);
  window.clearTimeout(timer);
  window.onbeforeunload = null;
  ++version;
  validation = undefined;
  checking.value = false;
  issues.value = [];
  if (title === ".meta/DOCTOR") return;
  noteLoadFailed.value = false;
  discarded = false;
  try {
    const data = title !== undefined && title !== null && title !== "" ? await api<NoteContentResponseModel>("/api/notes/" + encodeURIComponent(title)).catch(error => {
      if (error instanceof ApiError && error.status === 404 && (title === "CONFIG" || folderIndex(title))) return null;
      throw error;
    }) : null;
    if (load.stale) return;
    revision = data?.revision;
    currentNote.value = data !== null ? new Note(data.title, data.lastModified, data.content)
      : new Note(title ?? "", null, title === "CONFIG" ? configDraft : "");
    titleInput.value = currentNote.value.title;
    initialContent.value = currentNote.value.content ?? "";
    liveContent.value = initialContent.value;
    editorKey.value++;
    if (title === null) {
      const prefix = new URLSearchParams(location.search).get("folder") ?? "";
      if (prefix.endsWith("/") && !prefix.startsWith(".meta/")) {
        currentNote.value.title = prefix;
        titleInput.value = prefix;
      }
      nextTick(() => titleField.value?.focus());
    }
    if (configMode.value) scheduleCheck(initialContent.value);
  } catch (error) {
    if (load.stale) return;
    noteLoadFailed.value = true;
    if (error instanceof ApiError && error.status === 404) {
      noteLoadFailedIcon.value = "file-earmark-x";
      noteLoadFailedMessage.value = "Note not found";
    } else {
      eventBus.emit("unhandled-server-error", {error});
    }
  }
}, {immediate: true});

function dirty(): boolean {
  const note = currentNote.value;
  return note !== null && markdownEditor.value !== null && (
    titleInput.value.trim() !== note.title ||
    markdownEditor.value.getContent() !== (note.content ?? "")
  );
}

function scheduleSave(): void {
  if (discarded || deleting || isVirtual.value) return;
  if (configMode.value || checking.value || issues.value.length > 0) scheduleCheck();
  window.clearTimeout(timer);
  window.onbeforeunload = (event) => {
    if (!dirty() && inFlight === null && markdownEditor.value?.uploading !== true) return;
    event.preventDefault();
    event.returnValue = true;
  };
  timer = window.setTimeout(() => void flush(false), 1000);
}

async function save(note: Note, title: string, content: string): Promise<boolean> {
  try {
    if (title === "CONFIG" && !await checkConfig(content)) return false;
    if (folderIndex(title) && title === note.title && content.trim() === "") {
      if (note.lastModified !== null) {
        await removeNote(title, revision);
        window.dispatchEvent(new window.Event("wildpaper:saved"));
      }
      revision = undefined;
      currentNote.value = new Note(title, null, content);
      return true;
    }
    const response = await saveNote(note.lastModified === null ? null : note.title, title, content);
    window.dispatchEvent(new window.Event("wildpaper:saved"));
    if (title === "CONFIG" || note.title === "CONFIG") void refreshConfig();
    // Only advance the saved snapshot. The user may still be typing.
    revision = response.revision;
    currentNote.value = new Note(response.title, response.lastModified, response.content);
    if (titleInput.value.trim() === title) titleInput.value = response.title;
    if (note.title !== response.title || note.lastModified === null) {
      eventBus.emit("update-note-title", {title: response.title});
    }
    if (!dirty()) toast("Note saved ✓", {variant: "success"});
    return true;
  } catch (error) {
    if (error instanceof ApiError && error.status === 422) {
      if (content === markdownEditor.value?.getContent()) issues.value = (error.body as {issues:Issue[]}).issues;
    } else if (error instanceof ApiError && error.status === 412) {
      toast("The folder note changed on disk. Reload before clearing it.", {variant:"danger"});
    } else if (error instanceof ApiError && error.status === 409) {
      toast("A note with this title already exists. Please choose another title.", {variant: "danger"});
    } else if (error instanceof ApiError && error.status === 400) {
      toast("Invalid note title.", {variant: "danger"});
    } else {
      eventBus.emit("unhandled-server-error", {error});
    }
    return false;
  }
}

// Navigation waits for every outstanding edit. Autosave leaves newer edits
// to their debounce timer. All callers share the same in-flight request.
async function flush(leaving = true): Promise<boolean> {
  if (deleting) return false;
  if (isVirtual.value) return true;
  if (leaving && markdownEditor.value?.uploading === true) await markdownEditor.value.finishUploads();
  if (discarded) return true;
  window.clearTimeout(timer);
  while (inFlight !== null || dirty()) {
    if (inFlight === null) {
      const title = titleInput.value.trim();
      if (title === "" || title.endsWith("/")) {
        if (leaving) toast("Give the note a title to save it.", {variant: "danger"});
        return false;
      }
      if (currentNote.value === null || markdownEditor.value === null) return false;
      saving.value = true;
      inFlight = save(currentNote.value, title, markdownEditor.value.getContent())
        .finally(() => { inFlight = null; saving.value = false; });
    }
    if (!await inFlight) return false;
    if (!leaving && dirty()) {
      scheduleSave();
      return true;
    }
  }
  if (markdownEditor.value?.uploading !== true) window.onbeforeunload = null;
  return true;
}
function handleShortcut(event: KeyboardEvent) {
  if (configMode.value && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
    event.preventDefault();
    void flush();
  }
}
window.addEventListener("keydown", handleShortcut);
defineExpose({flush, jumpToLocation: () => markdownEditor.value?.jumpToLocation(), get deleting() { return deleting; }});

function closeNote(): void {
  discarded = true;
  window.clearTimeout(timer);
  window.onbeforeunload = null;
  eventBus.emit("navigate", {href: constants.basePaths.home});
}

async function deleteNote(): Promise<void> {
  window.clearTimeout(timer);
  if (inFlight !== null) await inFlight;
  const note = currentNote.value;
  if (note === null || note.lastModified === null) return;
  if (!await msgBoxConfirm(`Delete the note '${note.title}'?`, {
    title: "Delete note?", okVariant: "danger",
  })) {
    if (dirty()) scheduleSave();
    return;
  }
  if (currentNote.value !== note) return;
  deleting = true;
  try {
    const content = markdownEditor.value?.getContent() ?? note.content ?? "";
    await removeNote(note.title, revision);
    if (note.title === "CONFIG") await refreshConfig();
    emit("note-deleted",note.title,content);
    deleting = false;
    closeNote();
  } catch (error) {
    deleting = false;
    if (dirty()) scheduleSave();
    if (error instanceof ApiError && error.status === 412) {
      toast("The note changed on disk. Reload before deleting.", {variant:"danger"});
    } else eventBus.emit("unhandled-server-error", {error});
  }
}

onBeforeUnmount(() => {
  ++version;
  window.clearTimeout(checkTimer);
  window.clearTimeout(previewTimer);
  window.removeEventListener("keydown",handleShortcut);
  window.clearTimeout(timer);
  window.onbeforeunload = null;
});
</script>

<template>
  <!-- Note -->
  <div
    class="note-view d-flex"
    @dragover.capture="markdownEditor?.handleDrag($event)"
    @dragleave.capture="markdownEditor?.handleDrag($event)"
    @drop.capture="markdownEditor?.handleDrag($event)"
  >
    <!-- Loading -->
    <Doctor class="overflow-auto p-3 flex-grow-1" v-if="titleToLoad === '.meta/DOCTOR'" />
    <div v-else-if="currentNote === null" class="h-100 d-flex flex-column justify-content-center flex-grow-1">
      <LoadingIndicator
        :failed="noteLoadFailed"
        :failed-icon="noteLoadFailedIcon ?? undefined"
        :failed-message="noteLoadFailedMessage"
      />
    </div>

    <template v-else>
      <div class="paper d-flex flex-column flex-grow-1">
        <input ref="titleField" type="text" class="title-input"
          :value="editingTitle ? titleInput : titleInput.slice(titleInput.lastIndexOf('/') + 1)"
          :readonly="isVirtual" placeholder="Untitled" aria-label="Note title"
          @focus="startTitleEdit" @blur="editingTitle = false"
          @keydown.enter.prevent="markdownEditor?.focus()" @input="updateTitle" />
        <Teleport :to="actionsTarget ?? 'body'" :disabled="!actionsTarget">
          <span v-if="configMode && issues.length" class="config-error" role="img"
            aria-label="Invalid configuration" :title="issues[0].message">
            <Icon name="exclamation-circle-fill" />
          </span>
          <span v-else-if="saving" class="saving" role="status" aria-label="Saving"></span>
          <!-- Delete -->
          <button
            v-if="!isVirtual && currentNote.lastModified != null"
            type="button"
            class="bttn remove" title="Delete note" aria-label="Delete note"
            :disabled="saving"
            @click="deleteNote"
          >
            <Icon name="trash3" /> <span class="d-none d-md-inline">Delete</span>
          </button>
        </Teleport>

        <div class="note flex-grow-1">
          <MarkdownEditor
            :key="editorKey"
            :read-only="isVirtual && currentNote.title !== cheatsheetTitle"
            :config-mode="configMode"
            :issues="configMode ? issues : undefined"
            :initial-value="initialContent"
            :note-title="currentNote?.title ?? ''"
            ref="markdownEditor"
            @change="updateContent"
            @upload="scheduleSave"
          />
        </div>
      </div>
      <NoteInspector v-show="showInspector" :key="editorKey" :note="currentNote" :content="liveContent" @jump="jump" />
    </template>
  </div>
</template>

<style lang="scss" scoped>
@use "../colours";

.config-error { color: #dc3545; }
.saving {
  width: 1em;
  height: 1em;
  border: 2px solid currentColor;
  border-right-color: transparent;
  border-radius: 50%;
  animation: spin .75s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }
.note-view, .paper, .note { min-height:0; min-width:0; }
.paper { padding:11px 18px 0; }
.title-input {
  width:100%;
  background:transparent;
  border:none;
  color:var(--colour-text);
  padding:0;
  font:650 27px/1.32 system-ui;
  letter-spacing:-.7px;
  margin-bottom:8px;
  &:focus { outline:none; box-shadow:0 1px var(--colour-border); }
}
.remove {
  padding:4px 8px; color:var(--colour-danger);
  &:hover { background:#fa627821; }
}
@media (max-width:850px) {
  .paper { padding:10px 12px 0; }
  .title-input { font-size:23px; }
}
</style>
