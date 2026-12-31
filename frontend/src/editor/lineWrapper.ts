import {Extension, EditorState, Range} from "@codemirror/state";
import {Decoration, DecorationSet} from "@codemirror/view";
import {syntaxTree} from "@codemirror/language";
import {frontmatterBlock} from "./plugins/frontmatter.js";
import {decoratorStateField, isCursorInRange, invisibleDecoration} from "./util.js";

// Maps lezer markdown block node names to line CSS classes.
const CLASS_MAP: Partial<Record<string, string>> = {
  ATXHeading1: "sb-line-h1",
  ATXHeading2: "sb-line-h2",
  ATXHeading3: "sb-line-h3",
  ATXHeading4: "sb-line-h4",
  ATXHeading5: "sb-line-h5",
  ATXHeading6: "sb-line-h6",
  SetextHeading1: "sb-line-h1",
  SetextHeading2: "sb-line-h2",
  Blockquote: "sb-line-blockquote",
  FencedCode: "sb-line-code",
  HorizontalRule: "sb-line-hr",
};

export function lineWrapperPlugin(): Extension {
  return decoratorStateField((state: EditorState): DecorationSet => {
    const decorations: Range<Decoration>[] = [];
    const body = frontmatterBlock(state)?.body ?? 0;
    syntaxTree(state).iterate({
      enter(node) {
        if (node.to <= body) return false;
        if (node.from < body) return;
        const cls = CLASS_MAP[node.name];
        if (cls !== undefined) {
          const first = state.doc.lineAt(node.from).number;
          const last = node.name === "FencedCode" ? state.doc.lineAt(node.to).number : first;
          const decoration = Decoration.line({class:cls});
          for (let line = first; line <= last; line++) {
            decorations.push(decoration.range(state.doc.line(line).from));
          }
          if (node.name === "FencedCode") return false;
        }
        if (!node.name.startsWith("ATXHeading") || isCursorInRange(state,node.from,node.to)) return;
        const marker = /^#{1,6}[ \t]+/.exec(state.sliceDoc(node.from,node.to));
        if (marker !== null) decorations.push(invisibleDecoration.range(node.from,node.from+marker[0].length));
      },
    });
    return Decoration.set(decorations,true);
  });
}
