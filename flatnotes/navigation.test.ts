import {expect, test} from "bun:test";
import {markdown} from "@codemirror/lang-markdown";
import {EditorView} from "@codemirror/view";
import {GFM} from "@lezer/markdown";
import {markdownHref} from "./src/editor/plugins/link.js";
import {tablePlugin} from "./src/editor/plugins/table.js";

test.each([
  ["Dune.md", "/note/Books/Dune"],
  ["./New%20Book.md#intro", "/note/Books/New%20Book#intro"],
  ["../.meta/docs/QUERY.md", "/note/.meta/docs/QUERY"],
  ["../assets/a.pdf", "/attachments/assets/a.pdf"],
  ["#intro", "/note/Books/index#intro"],
  ["/note/Dune?line=4", "/note/Dune?line=4"],
  ["/api/config/schema", "/api/config/schema"],
  ["https://example.com/a.md", "https://example.com/a.md"],
  ["../../outside.md", null],
])("resolves %s from Books/index", (src, expected) => {
  expect(markdownHref(src, "Books/index")).toBe(expected);
});

test("schema union types stay in the type column", () => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const view = new EditorView({
    parent: document.body,
    doc: "# Notes\n\n| Field | Type |\n| --- | --- |\n| `created` | `Datetime \\| null` |",
    extensions: [markdown({extensions:[GFM]}), tablePlugin()],
  });
  try {
    expect(Array.from(view.dom.querySelectorAll("td"), cell => cell.textContent)).toEqual(["created", "Datetime | null"]);
  } finally {
    view.destroy();
  }
});
