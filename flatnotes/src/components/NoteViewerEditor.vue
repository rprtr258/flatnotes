<script setup lang="ts">
import {ref, watch, onBeforeUnmount} from "vue";
import * as constants from "../constants";
import {eventBus} from "../eventBus";
import LoadingIndicator from "./LoadingIndicator.vue";
import MarkdownEditor from "../editor/MarkdownEditor.vue";
import Icon from "../ui/Icon.vue";
import {Note} from "../classes";
import api, { ApiError } from "../api";
import {toast} from "../composables/useToast";
import {msgBoxConfirm} from "../composables/useModal";
import type {NoteContentResponseModel} from "../types";

const props = defineProps<{ titleToLoad?: string | null; openFolder?: boolean }>();
const emit = defineEmits<{ "note-deleted": [] }>();

const currentNote = ref<Note | null>(null);
const titleInput = ref("");
const initialContent = ref("");
const editorKey = ref(0);
const noteLoadFailed = ref(false);
const noteLoadFailedIcon = ref<string | null>(null);
const noteLoadFailedMessage = ref("Failed to load Note");
const markdownEditor = ref<InstanceType<typeof MarkdownEditor> | null>(null);

let timer: number | undefined;
let inFlight: Promise<boolean> | null = null;
let discarded = false;
let deleting = false;

async function loadNote(title: string, stale: () => boolean): Promise<NoteContentResponseModel> {
  const path = `/api/notes/${encodeURIComponent(title)}`;
  try {
    return await api<NoteContentResponseModel>(path);
  } catch (error) {
    if (stale() || !props.openFolder || !(error instanceof ApiError && error.status === 404)) throw error;
  }
  try {
    return await api<NoteContentResponseModel>("/api/notes", { body: { title, content: "" } });
  } catch (error) {
    // Another tab may have created the index since the initial lookup.
    if (!(error instanceof ApiError && error.status === 409)) throw error;
    return api<NoteContentResponseModel>(path);
  }
}

watch(() => [props.titleToLoad, props.openFolder] as const, async ([title], _, onCleanup) => {
  if (currentNote.value && title === currentNote.value.title) return;
  let stale = false;
  onCleanup(() => { stale = true; });
  currentNote.value = null;
  noteLoadFailed.value = false;
  discarded = false;
  try {
    const data = title ? await loadNote(title, () => stale) : null;
    if (stale) return;
    currentNote.value = data ? new Note(data.title, data.lastModified, data.content) : new Note();
    titleInput.value = currentNote.value.title;
    initialContent.value = currentNote.value.content ?? "";
    editorKey.value++;
  } catch (error) {
    if (stale) return;
    noteLoadFailed.value = true;
    if (error instanceof ApiError && error.status === 404) {
      noteLoadFailedIcon.value = "file-earmark-x";
      noteLoadFailedMessage.value = "Note not found";
    } else {
      eventBus.emit("unhandled-server-error", { error });
    }
  }
}, { immediate: true });

function dirty(): boolean {
  const note = currentNote.value;
  return !!note && !!markdownEditor.value && (
    titleInput.value.trim() !== note.title ||
    markdownEditor.value.getContent() !== (note.content ?? "")
  );
}

function scheduleSave(): void {
  if (discarded || deleting) return;
  window.clearTimeout(timer);
  window.onbeforeunload = (event) => {
    if (!dirty() && !inFlight && !markdownEditor.value?.uploading) return;
    event.preventDefault();
    event.returnValue = true;
  };
  timer = window.setTimeout(() => void flush(false), 1000);
}

async function save(note: Note, title: string, content: string): Promise<boolean> {
  try {
    const response = note.lastModified == null
      ? await api<NoteContentResponseModel>("/api/notes", { body: { title, content } })
      : await api<NoteContentResponseModel>(`/api/notes/${encodeURIComponent(note.title)}`, {
          method: "PATCH", body: { newTitle: title, newContent: content },
        });
    // Only advance the saved snapshot. The user may still be typing.
    currentNote.value = new Note(response.title, response.lastModified, response.content);
    if (titleInput.value.trim() === title) titleInput.value = response.title;
    if (note.title !== response.title || note.lastModified == null) {
      eventBus.emit("update-note-title", { title: response.title });
    }
    if (!dirty()) toast("Note saved ✓", { variant: "success" });
    return true;
  } catch (error) {
    if (error instanceof ApiError && error.status === 409) {
      toast("A note with this title already exists. Please choose another title.", { variant: "danger" });
    } else if (error instanceof ApiError && error.status === 400) {
      toast("Invalid note title.", { variant: "danger" });
    } else {
      eventBus.emit("unhandled-server-error", { error });
    }
    return false;
  }
}

// Navigation waits for every outstanding edit. Autosave leaves newer edits
// to their debounce timer. All callers share the same in-flight request.
async function flush(leaving = true): Promise<boolean> {
  if (deleting) return false;
  if (leaving && markdownEditor.value?.uploading) await markdownEditor.value.finishUploads();
  if (discarded) return true;
  window.clearTimeout(timer);
  while (inFlight || dirty()) {
    if (!inFlight) {
      const title = titleInput.value.trim();
      if (!title) {
        if (leaving) toast("Give the note a title to save it.", { variant: "danger" });
        return false;
      }
      inFlight = save(currentNote.value!, title, markdownEditor.value!.getContent())
        .finally(() => { inFlight = null; });
    }
    if (!await inFlight) return false;
    if (!leaving && dirty()) {
      scheduleSave();
      return true;
    }
  }
  if (!markdownEditor.value?.uploading) window.onbeforeunload = null;
  return true;
}
defineExpose({ flush, get deleting() { return deleting; } });

function closeNote(): void {
  discarded = true;
  window.clearTimeout(timer);
  window.onbeforeunload = null;
  eventBus.emit("navigate", { href: constants.basePaths.home });
}

async function deleteNote(): Promise<void> {
  window.clearTimeout(timer);
  if (inFlight) await inFlight;
  const note = currentNote.value!;
  if (!await msgBoxConfirm(`Delete the note '${note.title}'?`, {
    title: "Confirm Deletion", okVariant: "danger",
  })) {
    if (dirty()) scheduleSave();
    return;
  }
  deleting = true;
  try {
    await api<void>(`/api/notes/${encodeURIComponent(note.title)}`, { method: "DELETE" });
    emit("note-deleted");
    deleting = false;
    closeNote();
  } catch (error) {
    deleting = false;
    eventBus.emit("unhandled-server-error", { error });
  }
}

onBeforeUnmount(() => {
  window.clearTimeout(timer);
  window.onbeforeunload = null;
});
</script>

<template>
  <!-- Note -->
  <div
    class="pb-4"
    @dragover.capture="markdownEditor?.handleDrag($event)"
    @dragleave.capture="markdownEditor?.handleDrag($event)"
    @drop.capture="markdownEditor?.handleDrag($event)"
  >
    <!-- Loading -->
    <div v-if="currentNote == null" class="h-100 d-flex flex-column justify-content-center">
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
          placeholder="Title"
          @input="scheduleSave"
        />

        <!-- Buttons -->
        <div class="d-flex">
          <!-- Delete -->
          <button
            v-if="currentNote.lastModified != null"
            type="button"
            class="bttn"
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