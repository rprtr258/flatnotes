import {Note} from "./classes.js";

export const cheatsheetTitle = ".meta/CHEATSHEET";

export const systemNotes = [
  "CONFIG",
  cheatsheetTitle,
  ".meta/DOCTOR",
  ".meta/TAGS",
  ".meta/CONFIG.resolved",
  ".meta/docs/index",
  ".meta/docs/CONFIG",
  ".meta/docs/QUERY",
].map(title => new Note(title));
