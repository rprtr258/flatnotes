import {expect, test} from "bun:test";
import {markdown} from "@codemirror/lang-markdown";
import {EditorView} from "@codemirror/view";
import {GFM} from "@lezer/markdown";
import {linkPlugin, markdownHref, noteTitleFacet} from "./src/editor/plugins/link.js";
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

test("editor renders native links and leaves modified clicks to the browser", () => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const view = new EditorView({
    parent: document.body,
    doc: "See [book](Dune.md) [[Home]] [plain] www.example.com [unsafe](javascript:alert) [[#Getting Started]] [[My Guide#100% ready]]",
    extensions: [markdown({extensions: [GFM]}), noteTitleFacet.of("Books/index"), linkPlugin()],
  });
  try {
    const links = view.dom.querySelectorAll("a.sb-link");
    expect(Array.from(links, a => a.getAttribute("href"))).toEqual([
      "/note/Books/Dune", "/note/Books/Home", "https://www.example.com",
      "/note/Books/index#Getting%20Started", "/note/Books/My%20Guide#100%25%20ready",
    ]);
    expect(view.dom.textContent).toContain("Home [plain]");
    expect(links[2].getAttribute("target")).toBe("_blank");
    for (const [type, options] of [["click", {metaKey: true}], ["auxclick", {button: 1}], ["contextmenu", {button: 2}]] as const) {
      const event = new window.MouseEvent(type, {bubbles: true, cancelable: true, ...options});
      links[0].dispatchEvent(event);
      expect(event.defaultPrevented).toBe(false);
    }
    view.dispatch({selection: {anchor: view.state.doc.toString().indexOf("Home")}});
    expect(view.dom.textContent).toContain("[[Home]] [plain]");
    view.dispatch({selection: {anchor: 6}});
    expect(view.dom.textContent).toContain("[book](Dune.md)");
  } finally {
    view.destroy();
  }
});

test.each([
  ["/root/link", "/note/root/link"],
  ["dir/link#Intro", "/note/Books/dir/link#Intro"],
  ["../link", "/note/link"],
  ["https://example.org/path?q=1#top", "https://example.org/path?q=1#top"],
  ["www.example.org", "https://www.example.org"],
])("both link forms resolve %s from Books/index", (target, expected) => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const view = new EditorView({
    parent: document.body,
    doc: `See [[${target}]] [https://label.example](${target})`,
    extensions: [markdown({extensions: [GFM]}), noteTitleFacet.of("Books/index"), linkPlugin()],
  });
  try {
    expect(Array.from(view.dom.querySelectorAll("a.sb-link"), a => a.getAttribute("href"))).toEqual([expected, expected]);
  } finally {
    view.destroy();
  }
});
