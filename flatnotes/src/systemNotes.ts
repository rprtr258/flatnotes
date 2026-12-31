import {Note} from "./classes.js";

export const systemNotes = [
  "CONFIG",
  ".meta/DOCTOR",
  ".meta/CONFIG.resolved",
  ".meta/docs/index",
  ".meta/docs/CONFIG",
  ".meta/docs/QUERY",
].map(title => new Note(title));
