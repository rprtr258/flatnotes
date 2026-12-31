import {EditorState, Extension, Prec, StateField} from "@codemirror/state";
import {Decoration, keymap} from "@codemirror/view";
import {decoratorStateField} from "../util.js";

export function frontmatter(source: string) {
  if (!source.startsWith("---")) return null;
  const match = /^---[ \t]*\r?\n([\s\S]*?)^---[ \t]*\r?$/m.exec(source);
  if (match?.index !== 0) return null;
  const end = match[0].length;
  return {yaml: match[1], end, body: Math.min(end + 1, source.length)};
}

function detect(state: EditorState) {
  if (state.doc.sliceString(0, 3) !== "---") return null;
  return frontmatter(state.doc.toString());
}

const matterField = StateField.define<ReturnType<typeof frontmatter>>({
  create:detect,
  update: (value,tr) => tr.docChanged ? detect(tr.state) : value,
});

export function frontmatterBlock(state: EditorState) {
  const value = state.field(matterField,false);
  return value === undefined ? detect(state) : value;
}

export function frontmatterPlugin(): Extension {
  return [
    matterField,
    decoratorStateField(state => {
      const matter = frontmatterBlock(state);
      if (matter === null) return Decoration.none;
      if (state.selection.ranges.some(range => range.from <= matter.end)) {
        const lines = [];
        for (let i = 1; i <= state.doc.lineAt(matter.end).number; i++) {
          lines.push(Decoration.line({class:"sb-frontmatter"}).range(state.doc.line(i).from));
        }
        return Decoration.set(lines);
      }
      return Decoration.set([Decoration.replace({block:true}).range(0, matter.body)]);
    }),
    Prec.high(keymap.of([{
      key: "ArrowUp",
      run(view) {
        const matter = frontmatterBlock(view.state);
        const cursor = view.state.selection.main;
        if (matter === null || !cursor.empty || cursor.head !== matter.body || matter.end === matter.body) return false;
        view.dispatch({selection:{anchor:matter.end}, scrollIntoView:true});
        return true;
      },
    }])),
  ];
}
