import {frontmatterBlock} from "./frontmatter.js";
import {Extension, EditorState} from "@codemirror/state";
import {Decoration, DecorationSet} from "@codemirror/view";
import {syntaxTree} from "@codemirror/language";
import {decoratorStateField, invisibleDecoration, isCursorInRange} from "../util.js";

const MARK_CLASS: Partial<Record<string, string>> = {
  Emphasis: "sb-em",
  StrongEmphasis: "sb-strong",
  Strikethrough: "sb-strike",
  InlineCode: "sb-code",
};

// The Lezer delimiter mark node name wrapping each emphasis variant.
const MARK_NODE: Record<string, string> = {
  Emphasis: "EmphasisMark",
  StrongEmphasis: "EmphasisMark",
  Strikethrough: "StrikethroughMark",
  InlineCode: "CodeMark",
};

// Hides the leading/trailing delimiter marks of emphasis/inline-code nodes
// and marks the inner content. Honours the cursor-adjacency rule: when the
// cursor is inside the node the raw markdown is left untouched.
export function emphasisPlugin(): Extension {
  return decoratorStateField((state: EditorState): DecorationSet => {
    const decorations: { from: number, to: number, value: Decoration }[] = [];
    const body = frontmatterBlock(state)?.body ?? 0;
    syntaxTree(state).iterate({
      from: body,
      enter(node) {
        if (node.from < body) return;
        const cls = MARK_CLASS[node.name];
        if (cls === undefined) return;
        if (isCursorInRange(state, node.from, node.to)) return;
        const markName = MARK_NODE[node.name];
        const first = node.node.firstChild;
        const last = node.node.lastChild;
        if (first === null || last === null || first.name !== markName || last.name !== markName) return;
        if (first.to >= last.from) return; // empty content
        decorations.push({from: node.from, to: first.to, value: invisibleDecoration});
        decorations.push({from: first.to, to: last.from, value: Decoration.mark({class: cls})});
        decorations.push({from: last.from, to: node.to, value: invisibleDecoration});
      },
    });
    return Decoration.set(
      decorations.map((d) => d.value.range(d.from, d.to)),
      true,
    );
  });
}
