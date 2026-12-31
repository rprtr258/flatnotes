import {
  StateField,
  type Extension,
  type EditorState,
} from "@codemirror/state";
import {EditorView, Decoration, type DecorationSet} from "@codemirror/view";

// A fully invisible replacement decoration. Used to hide raw markdown markup
// that has been rendered into a widget/line decoration.
export const invisibleDecoration = Decoration.replace({});

// A StateField that recomputes its DecorationSet whenever the document or
// selection changes, and provides those decorations to the view.
export function decoratorStateField(
  create: (state: EditorState) => DecorationSet,
): Extension {
  return StateField.define<DecorationSet>({
    create,
    update(value, tr) {
      if (tr.docChanged || tr.selection) return create(tr.state);
      return value;
    },
    provide: (f) => EditorView.decorations.from(f),
  });
}

// Returns true when the editor cursor (any selection range) overlaps the
// given [from, to) range. Plugins use this to keep raw markup visible while
// the user is editing inside a node.
export function isCursorInRange(
  state: EditorState,
  from: number,
  to: number,
): boolean {
  return state.selection.ranges.some((r) => r.from <= to && r.to >= from);
}
