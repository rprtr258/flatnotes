import {syntaxTree} from "@codemirror/language";
import {Range} from "@codemirror/state";
import {Decoration, EditorView, WidgetType} from "@codemirror/view";
import {MarkdownConfig} from "@lezer/markdown";
import katex from "katex";
import {decoratorStateField, isCursorInRange} from "../util.js";
import {frontmatterBlock} from "./frontmatter.js";

const dollar = 36;

export const mathMarkdown: MarkdownConfig = {
  defineNodes: ["InlineMath", "DisplayMath"],
  parseInline: [{
    name: "Math",
    parse(cx, next, pos) {
      if (next !== dollar) return -1;
      const display = cx.char(pos + 1) === dollar;
      const start = pos + (display ? 2 : 1);
      if (!display && /\s/.test(cx.slice(start, start + 1))) return -1;
      for (let i = start; i < cx.end; i++) {
        const ch = cx.char(i);
        if (!display && ch === 10) return -1;
        if (ch === 92) {
          if (cx.char(i + 1) !== 10) i++;
          continue;
        }
        if (ch !== dollar) continue;
        if (display && cx.char(i + 1) !== dollar) continue;
        if (!display && (cx.char(i + 1) === dollar || /\s/.test(cx.slice(i - 1, i)) || /\d/.test(cx.slice(i + 1, i + 2)))) return -1;
        if (!display && /^\d+(?:[.,]\d+)*[.,!?]\s/.test(cx.slice(start, i))) return -1;
        if (cx.slice(start, i).trim() === "") return -1;
        return cx.addElement(cx.elt(display ? "DisplayMath" : "InlineMath", pos, i + (display ? 2 : 1)));
      }
      return -1;
    },
  }],
};

class MathWidget extends WidgetType {
  constructor(readonly formula: string, readonly displayMode: boolean) {
    super();
  }

  eq(other: MathWidget) {
    return this.formula === other.formula && this.displayMode === other.displayMode;
  }

  toDOM(view: EditorView) {
    const el = document.createElement("span");
    katex.render(this.formula, el, {displayMode: this.displayMode, throwOnError: false});
    if (this.displayMode) {
      el.style.display = "block";
      el.style.overflowX = "auto";
    }
    el.onmousedown = event => {
      if (event.button !== 0 || view.state.readOnly) return;
      event.preventDefault();
      view.dispatch({selection: {anchor: view.posAtDOM(el) + (this.displayMode ? 2 : 1)}});
      view.focus();
    };
    return el;
  }
}

export function mathPlugin() {
  return decoratorStateField(state => {
    const decorations: Range<Decoration>[] = [];
    syntaxTree(state).iterate({
      from: frontmatterBlock(state)?.body ?? 0,
      enter({name, from, to}) {
        if (name !== "InlineMath" && name !== "DisplayMath") return;
        if (!state.readOnly && isCursorInRange(state, from, to)) return;
        const display = name === "DisplayMath";
        const size = display ? 2 : 1;
        const widget = new MathWidget(state.sliceDoc(from + size, to - size), display);
        decorations.push(Decoration.replace({widget}).range(from, to));
      },
    });
    return Decoration.set(decorations);
  });
}
