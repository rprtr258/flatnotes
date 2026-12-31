import api from "./api.js";
import {eventBus} from "./eventBus.js";
import {NoteContentResponseModel} from "./types.js";

export async function saveNote(previousTitle: string | null, title: string, content: string) {
  const saved = previousTitle === null
    ? await api<NoteContentResponseModel>("/api/notes", {body: {title, content}})
    : await api<NoteContentResponseModel>(`/api/notes/${encodeURIComponent(previousTitle)}`, {
        method: "PATCH", body: {newTitle: title, newContent: content},
      });
  if (previousTitle !== saved.title) eventBus.emit("note-list-changed");
  return saved;
}

export async function removeNote(title: string, revision?: string): Promise<void> {
  await api<void>(`/api/notes/${encodeURIComponent(title)}`, {method: "DELETE", params: revision !== undefined && revision !== "" ? {revision} : undefined});
  eventBus.emit("note-list-changed");
}
