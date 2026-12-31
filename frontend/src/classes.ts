import {basePaths} from "./constants.js";
import {SearchResultModel} from "./types.js";

export class Note {
  title: string;
  lastModified: number | null;
  content?: string;

  // lastModified is null only for the unsaved "new note" placeholder.
  constructor(title: string = "", lastModified: number | null = null, content?: string) {
    this.title = title;
    this.lastModified = lastModified;
    this.content = content;
  }

  get name(): string { return this.title.slice(this.title.lastIndexOf("/") + 1); }
  get folder(): string { return this.title.slice(0, Math.max(0, this.title.lastIndexOf("/"))); }

  get href(): string {
    return `${basePaths.note}/${this.title.split("/").map(encodeURIComponent).join("/")}`;
  }

  get lastModifiedAsDate(): Date {
    return new Date((this.lastModified ?? 0) * 1000);
  }

  get lastModifiedAsString(): string {
    return this.lastModifiedAsDate.toLocaleString("en-GB", {day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit"});
  }
}

export class SearchResult extends Note {
  score: number;
  titleHighlights: string | null;
  contentHighlights: string | null;
  tags: string[];
  tagMatches: string[] | null;

  constructor(searchResult: SearchResultModel) {
    super(searchResult.title, searchResult.lastModified);
    this.score = searchResult.score;
    this.titleHighlights = searchResult.titleHighlights;
    this.contentHighlights = searchResult.contentHighlights;
    this.tags = searchResult.tags ?? [];
    this.tagMatches = searchResult.tagMatches;
  }

  get titleHighlightsOrTitle(): string {
    return this.titleHighlights !== null && this.titleHighlights !== "" ? this.titleHighlights : this.title;
  }

  get includesHighlights(): boolean {
    return (this.titleHighlights ?? "") !== "" ||
      (this.contentHighlights ?? "") !== "" ||
      (this.tagMatches?.length ?? 0) > 0;
  }
}
