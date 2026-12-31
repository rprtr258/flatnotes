import {expect, test} from "bun:test";
import {markdown} from "@codemirror/lang-markdown";
import {EditorState} from "@codemirror/state";
import {EditorView} from "@codemirror/view";
import {mathMarkdown, mathPlugin} from "./src/editor/plugins/math.js";

function editor(doc: string) {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  return new EditorView({state: EditorState.create({doc, extensions: [
    markdown({extensions: [mathMarkdown]}), mathPlugin(),
  ]})});
}

test("renders inline and display math and reveals source for editing", () => {
  const view = editor("Text $x_i^2$ and $$y$$\n\n$$\n\\frac{1}{2}\n$$");
  expect(view.dom.querySelectorAll(".katex")).toHaveLength(3);
  expect(view.dom.querySelectorAll(".katex-display")).toHaveLength(2);
  view.dispatch({selection: {anchor: 6}});
  expect(view.dom.querySelectorAll(".katex")).toHaveLength(2);
  expect(view.contentDOM.textContent).toContain("$x_i^2$");
  view.destroy();
});

test("leaves prices, escapes, code and frontmatter alone", () => {
  const view = editor("---\ntitle: $x$\n---\nPay $5 or $10. \\$x$ `$y$`\n\n```\n$$z$$\n```");
  expect(view.dom.querySelector(".katex")).toBeNull();
  view.destroy();
});
