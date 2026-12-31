import {expect, test} from "bun:test";
import {markdown} from "@codemirror/lang-markdown";
import {EditorView, runScopeHandlers} from "@codemirror/view";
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

test.each(["The footnote.", "Short"])("renders footnotes with definition %s", (body) => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const doc = "Some text.[^1] Again[^1] [^missing] `[^1]`\n\n[^1]: " + body;
  const view = new EditorView({
    parent: document.body, doc,
    extensions: [markdown({extensions: [GFM]}), linkPlugin()],
  });
  try {
    expect(Array.from(view.dom.querySelectorAll("sup"), el => el.textContent)).toEqual(["1", "1", "1"]);
    expect(view.dom.querySelector("sup")?.title).toBe(body);
    expect(view.dom.querySelector("a.sb-link")).toBeNull();
    expect(view.contentDOM.textContent).toContain("1 " + body);
    view.dispatch({selection: {anchor: doc.indexOf("^")}});
    expect(view.contentDOM.textContent).toContain("Some text.[^1]");
    expect(view.state.doc.toString()).toBe(doc);
  } finally {
    view.destroy();
  }
});

test("numbers references by definition order and renumbers after edits", () => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const doc = "text [^a] [^bebebe][^a] [^missing]\n\n[^bebebe]: bbb\n[^a]: aaa";
  const view = new EditorView({
    parent: document.body, doc,
    extensions: [markdown({extensions: [GFM]}), linkPlugin()],
  });
  try {
    const numbers = () => Array.from(view.dom.querySelectorAll("sup"), el => el.textContent);
    expect(numbers()).toEqual(["2", "1", "2", "1", "2"]);
    expect(view.dom.querySelector("sup")?.title).toBe("aaa");
    expect(view.contentDOM.textContent).toContain("[^missing]");
    view.dispatch({changes: {from: doc.indexOf("[^bebebe]:"), to: doc.length, insert: "[^a]: aaa\n[^bebebe]: bbb"}});
    expect(numbers()).toEqual(["1", "2", "1", "1", "2"]);
  } finally {
    view.destroy();
  }
});

test("footnotes move below the body and link back to each reference", () => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const doc = "See [^a] and [^a].\n\n[^a]: Example.\n\nLast paragraph.";
  const view = new EditorView({
    parent: document.body, doc,
    extensions: [markdown({extensions: [GFM]}), linkPlugin()],
  });
  try {
    const section = view.contentDOM.querySelector(".sb-footnotes");
    if (section === null) throw new Error("Missing footnotes");
    expect(section.firstElementChild?.tagName).toBe("HR");
    expect(view.contentDOM.textContent).toMatch(/Last paragraph\.1 Example\./);
    expect(view.contentDOM.textContent.match(/Example\./g)).toHaveLength(1);
    const refs = view.dom.querySelectorAll<HTMLAnchorElement>(".sb-footnote a");
    const backs = section.querySelectorAll<HTMLAnchorElement>("a");
    expect(backs).toHaveLength(2);
    refs[1].click();
    expect(document.activeElement).toBe(section.querySelector("div"));
    backs[1].click();
    expect(document.activeElement).toBe(refs[1]);
    section.querySelector("div")?.click();
    expect(view.contentDOM.textContent).toContain("[^a]: Example.");
    expect(view.state.doc.toString()).toBe(doc);
    view.dispatch({changes: {from: doc.indexOf("[^a]:"), to: doc.indexOf("Last")}});
    expect(view.dom.querySelector(".sb-footnotes")).toBeNull();
  } finally {
    view.destroy();
  }
});

test.each(["ArrowDown", "ArrowUp"])("%s reveals each hidden footnote definition in order", key => {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const doc = "Before\n[^a]: first\n[^b]: second\nAfter";
  const down = key === "ArrowDown";
  const view = new EditorView({
    parent: document.body, doc,
    selection: {anchor: down ? 2 : doc.indexOf("After") + 2},
    extensions: [markdown({extensions: [GFM]}), EditorView.lineWrapping, linkPlugin()],
  });
  try {
    expect(view.contentDOM.textContent).not.toContain("[^");
    for (const number of down ? [2, 3] : [3, 2]) {
      expect(runScopeHandlers(view, new window.KeyboardEvent("keydown", {key}), "editor")).toBe(true);
      const line = view.state.doc.line(number);
      expect(view.state.selection.main.head).toBe(line.from + 2);
      expect(view.contentDOM.textContent).toContain(line.text);
    }
    expect(runScopeHandlers(view, new window.KeyboardEvent("keydown", {key}), "editor")).toBe(false);
    expect(view.state.doc.toString()).toBe(doc);
  } finally {
    view.destroy();
  }
});
