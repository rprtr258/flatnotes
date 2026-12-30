import { expect, test } from "bun:test";
import { markdown } from "@codemirror/lang-markdown";
import { EditorState } from "@codemirror/state";
import { syntaxTree } from "@codemirror/language";
import { GFM } from "@lezer/markdown";

const md = markdown({ addKeymap: true, extensions: [GFM] });

test.each([
  ["bare https://example.com here", "https://example.com"],
  ["<https://example.com>", "https://example.com"],
  ["see http://x.com/y yes", "http://x.com/y"],
  ["www.example.com path", "www.example.com"],
])("recognizes the URL in %s", (doc, expected) => {
  const state = EditorState.create({ doc, extensions: [md] });
  const urls: string[] = [];
  syntaxTree(state).iterate({
    enter(node) {
      if (node.name === "URL") urls.push(state.sliceDoc(node.from, node.to));
    },
  });
  expect(urls).toEqual([expected]);
});
