import {Decoration, EditorView, WidgetType} from "@codemirror/view";
import {eventBus} from "../../eventBus.js";

// Markdown links inside fenced YAML are normally just text. Only the generated
// resolved settings page enables this widget.
class SourceLink extends WidgetType {
  constructor(readonly line: string) { super(); }

  toDOM() {
    const link = document.createElement("a");
    const href = "/note/CONFIG#L" + this.line;
    link.href = href;
    link.textContent = "CONFIG.md:" + this.line;
    link.onclick = event => {
      event.preventDefault();
      eventBus.emit("navigate", {href, event});
    };
    return link;
  }
}

export const configSources = EditorView.decorations.compute(["doc"], state => {
  const links = [];
  for (let i = 1; i <= state.doc.lines; i++) {
    const line = state.doc.line(i);
    const match = /^\s*# (\[CONFIG\.md:(\d+)\]\(\/note\/CONFIG#L\2\))$/.exec(line.text);
    if (match !== null) {
      links.push(Decoration.replace({widget:new SourceLink(match[2])}).range(line.to - match[1].length, line.to));
    }
  }
  return Decoration.set(links);
});
