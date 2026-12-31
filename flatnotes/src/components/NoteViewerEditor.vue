<script setup lang="ts">
import {computed, ref, watch, onBeforeUnmount} from "vue";
import * as constants from "../constants.js";
import {eventBus} from "../eventBus.js";
import Doctor from "./Doctor.vue";
import {refreshConfig, configDraft, Issue} from "../config.js";
import {localIssues} from "../editor/plugins/config.js";
import LoadingIndicator from "./LoadingIndicator.vue";
import MarkdownEditor from "../editor/MarkdownEditor.vue";
import Icon from "../ui/Icon.vue";
import {removeNote, saveNote} from "../notes.js";
import {Note} from "../classes.js";
import api, {ApiError} from "../api.js";
import {toast} from "../composables/useToast.js";
import {msgBoxConfirm} from "../composables/useModal.js";
import {NoteContentResponseModel} from "../types.js";

const props = defineProps<{ titleToLoad?: string | null }>();
const emit = defineEmits<{ "note-deleted": [] }>();

const currentNote = ref<Note | null>(null);
const titleInput = ref("");
const initialContent = ref("");
const editorKey = ref(0);
const noteLoadFailed = ref(false);
const noteLoadFailedIcon = ref<string | null>(null);
const noteLoadFailedMessage = ref("Failed to load Note");
const markdownEditor = ref<{
  getContent(): string,
  jumpToLocation(): void,
  handleDrag(event: DragEvent): void,
  finishUploads(): Promise<void>,
  readonly uploading: boolean,
} | null>(null);

const readOnly = computed(() => currentNote.value?.title.startsWith(".meta/") ?? false);
const configMode = computed(() => currentNote.value !== null && titleInput.value.trim() === "CONFIG" && !readOnly.value);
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
    editorKey.value++;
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
  if (discarded || deleting || readOnly.value) return;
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
        window.dispatchEvent(new window.Event("flatnotes:saved"));
      }
      revision = undefined;
      currentNote.value = new Note(title, null, content);
      return true;
    }
    const response = await saveNote(note.lastModified === null ? null : note.title, title, content);
    window.dispatchEvent(new window.Event("flatnotes:saved"));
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
  if (readOnly.value) return true;
  if (leaving && markdownEditor.value?.uploading === true) await markdownEditor.value.finishUploads();
  if (discarded) return true;
  window.clearTimeout(timer);
  while (inFlight !== null || dirty()) {
    if (inFlight === null) {
      const title = titleInput.value.trim();
      if (title === "") {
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
  if (note === null) return;
  if (!await msgBoxConfirm(`Delete the note '${note.title}'?`, {
    title: "Confirm Deletion", okVariant: "danger",
  })) {
    if (dirty()) scheduleSave();
    return;
  }
  deleting = true;
  try {
    await removeNote(note.title);
    if (note.title === "CONFIG") await refreshConfig();
    emit("note-deleted");
    deleting = false;
    closeNote();
  } catch (error) {
    deleting = false;
    eventBus.emit("unhandled-server-error", {error});
  }
}

onBeforeUnmount(() => {
  ++version;
  window.clearTimeout(checkTimer);
  window.removeEventListener("keydown",handleShortcut);
  window.clearTimeout(timer);
  window.onbeforeunload = null;
});
</script>

<template>
  <!-- Note -->
  <div
    class="note-view pb-4"
    @dragover.capture="markdownEditor?.handleDrag($event)"
    @dragleave.capture="markdownEditor?.handleDrag($event)"
    @drop.capture="markdownEditor?.handleDrag($event)"
  >
    <!-- Loading -->
    <Doctor v-if="titleToLoad === '.meta/DOCTOR'" />
    <div v-else-if="currentNote === null" class="h-100 d-flex flex-column justify-content-center">
      <LoadingIndicator
        :failed="noteLoadFailed"
        :failed-icon="noteLoadFailedIcon ?? undefined"
        :failed-message="noteLoadFailedMessage"
      />
    </div>

    <!-- Loaded -->
    <div v-else class="d-flex flex-column h-100">
      <!-- Buttons -->
      <div class="d-flex justify-content-between flex-wrap align-items-end mb-3">
        <!-- Title -->
        <input
          type="text"
          class="h2 title-input flex-grow-1"
          v-model="titleInput"
          :readonly="readOnly"
          placeholder="Title"
          @input="scheduleSave"
        />

        <!-- Buttons -->
        <div class="d-flex align-items-center gap-2">
          <span v-if="configMode && issues.length" class="config-error" role="img"
            aria-label="Invalid configuration" :title="issues[0].message">
            <Icon name="exclamation-circle-fill" />
          </span>
          <span v-else-if="saving" class="saving" role="status" aria-label="Saving"></span>
          <!-- Delete -->
          <button
            v-if="!readOnly && currentNote.lastModified != null"
            type="button"
            class="bttn"
            :disabled="saving"
            @click="deleteNote"
          >
            <Icon name="trash" /> Delete
          </button>
        </div>
      </div>

      <!-- Editor -->
      <div class="note flex-grow-1">
        <MarkdownEditor
          :key="editorKey"
          :read-only="readOnly"
          :config-mode="configMode"
          :issues="configMode ? issues : undefined"
          :initial-value="initialContent"
          :note-title="currentNote?.title ?? ''"
          ref="markdownEditor"
          @change="scheduleSave"
          @upload="scheduleSave"
        />
      </div>
    </div>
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
.note-view, .note { min-height: 0; }
.title-input {
  border: none;

  // Override user agent styling
  background-color: transparent;
  color: var(--colour-text);
  padding: 0;

  &:focus {
    outline: none;
  }
}
</style>