import {frontmatterBlock} from "./frontmatter.js";
import {Facet, Extension, EditorState, Prec} from "@codemirror/state";
import {
  Decoration,
  EditorView,
  WidgetType,
  DecorationSet,
  keymap,
} from "@codemirror/view";
import {syntaxTree} from "@codemirror/language";
import {SyntaxNodeRef} from "@lezer/common";
import {eventBus} from "../../eventBus.js";
import {decoratorStateField, isCursorInRange} from "../util.js";

// Lezer child node names (verified in node_modules/@lezer/markdown):
//   Link, Image  -> container nodes
//   LinkMark     -> the "[", "]", "(", ")", "!" delimiter marks
//   URL          -> the destination URL
//
// Two image shapes are handled:
//   ![alt](url)      standard markdown image (URL child present)
//   ![[filename]]    wikilink embed (inner Link child, no URL)
//
// Images always render. When the cursor is inside the node the raw markdown is
// left in place for editing and the image is additionally shown as a block
// widget on its own line above it.

// The title of the note currently being edited (slash-separated, e.g.
// "sub/note"). It resolves relative image paths against the note's
// directory via the /attachments route.
export const noteTitleFacet = Facet.define<string, string>({
  combine: (values) => (values.length > 0 ? values[values.length - 1] : ""),
});

// Builds a URL the backend can serve for an image path, resolving it
// relative to the current note's file path using strict relative-URL
// resolution: the note's filename segment is dropped (so a bare `img.png`
// points at the note's sibling directory), and `.` / `..` segments pop the
// directory stack — `../img.png` reaches the note's parent directory.
// Absolute URLs (schemes, site-absolute paths) are returned unchanged.
function resolveImageSrc(src: string, noteTitle: string): string {
  if (/^[a-z][a-z0-9+.-]*:/i.test(src)) return src; // http(s):, data:, etc.
  if (src.startsWith("/")) return src; // site-absolute path
  // Base is the note's file path; resolution drops the filename segment.
  // (The `.md` extension is immaterial — the last segment is dropped either
  // way — so noteTitle, which is the path sans extension, is the base.)
  const segments = noteTitle.includes("/")
    ? noteTitle.slice(0, noteTitle.lastIndexOf("/")).split("/")
    : [];
  for (const seg of src.split("/")) {
    if (seg === "" || seg === ".") continue;
    if (seg === "..") {
      segments.pop();
      continue;
    }
    segments.push(seg);
  }
  const full = segments.join("/");
  return "/attachments/" + full.split("/").map(encodeURIComponent).join("/");
}

// For a Link/Image node, locate the opening "[" and closing "]" LinkMark
// children and return the text range between them. Returns null when the
// node is not a bracketed link/image (e.g. an autolink).
function linkTextRange(
  state: EditorState,
  ref: SyntaxNodeRef,
): { textFrom: number, textTo: number } | null {
  let open: number | null = null;
  let close: number | null = null;
  for (let child = ref.node.firstChild; child !== null; child = child.nextSibling) {
    if (child.name !== "LinkMark") continue;
    const text = state.sliceDoc(child.from, child.to);
    if (text === "[" && open === null) {
      open = child.to;
    } else if (text === "]" && open !== null && close === null) {
      close = child.from;
    }
  }
  if (open === null || close === null || open >= close) return null;
  return {textFrom: open, textTo: close};
}

interface Footnote {
  index: number,
  title: string,
  from: number,
  references: number[],
}

function footnoteLink(view: EditorView, text: string, id: string, pos: number | null, label: string): HTMLAnchorElement {
  const link = document.createElement("a");
  link.href = "#" + id;
  link.textContent = text;
  link.setAttribute("aria-label", label);
  link.onclick = event => {
    event.preventDefault();
    // CodeMirror only mounts the visible part of a long note.
    const focusTarget = () => {
      const target = view.contentDOM.querySelector<HTMLElement>("#" + id);
      target?.focus({preventScroll: true});
      target?.scrollIntoView({block: "center"});
      return target;
    };
    if (focusTarget() === null) {
      view.dispatch({effects: EditorView.scrollIntoView(pos ?? view.state.doc.length, {y: "center"})});
      view.requestMeasure({read: () => null, write: focusTarget});
    }
  };
  return link;
}

class FootnoteWidget extends WidgetType {
  constructor(readonly index: number, readonly preview: string, readonly from: number) {
    super();
  }

  eq(other: FootnoteWidget): boolean {
    return this.index === other.index && this.preview === other.preview && this.from === other.from;
  }

  toDOM(view: EditorView): HTMLElement {
    const sup = document.createElement("sup");
    sup.className = "sb-footnote";
    sup.title = this.preview;
    const link = footnoteLink(view, String(this.index), "fn-" + String(this.index), null, "Footnote " + String(this.index));
    link.id = "fnref-" + String(this.from);
    sup.append(link);
    return sup;
  }
}

class FootnoteSection extends WidgetType {
  constructor(readonly notes: Footnote[]) {
    super();
  }

  eq(other: FootnoteSection): boolean {
    return JSON.stringify(this.notes) === JSON.stringify(other.notes);
  }

  toDOM(view: EditorView): HTMLElement {
    const section = document.createElement("section");
    section.className = "sb-footnotes";
    section.setAttribute("aria-label", "Footnotes");
    section.append(document.createElement("hr"));
    for (const {index, title, references, from} of this.notes) {
      const row = document.createElement("div");
      row.id = "fn-" + String(index);
      row.tabIndex = -1;
      const number = document.createElement("sup");
      number.textContent = String(index);
      row.append(number, " " + title);
      if (!view.state.readOnly) {
        row.title = "Click to edit footnote";
        row.onclick = event => {
          if (event.defaultPrevented) return;
          view.dispatch({selection: {anchor: from}, scrollIntoView: true});
          view.focus();
        };
      }
      for (const [i, pos] of references.entries()) {
        const text = references.length === 1 ? "↩" : "↩" + String(i + 1);
        row.append(" ", footnoteLink(view, text, "fnref-" + String(pos), pos, "Back to reference " + String(i + 1) + " for footnote " + String(index)));
      }
      section.append(row);
    }
    return section;
  }
}

// Renders an inline <img> for an Image node.
class ImageWidget extends WidgetType {
  constructor(readonly src: string, readonly alt: string) {
    super();
  }

  eq(other: ImageWidget): boolean {
    return this.src === other.src && this.alt === other.alt;
  }

  toDOM(): HTMLElement {
    const img = document.createElement("img");
    img.src = this.src;
    img.alt = this.alt;
    img.className = "sb-image";
    img.loading = "lazy";
    return img;
  }
}

// Resolves an Image node into {src, alt}. Returns null for unrecognised
// shapes (autolinks, malformed), which the caller leaves raw.
function resolveImage(
  state: EditorState,
  ref: SyntaxNodeRef,
): { src: string, alt: string } | null {
  let url: string | null = null;
  let linkChild: SyntaxNodeRef | null = null;
  let openEnd: number | null = null; // end of the leading "![" mark
  let altClose: number | null = null; // start of the "]" closing the alt text
  for (let child = ref.node.firstChild; child !== null; child = child.nextSibling) {
    if (child.name === "URL") {
      url = state.sliceDoc(child.from, child.to);
    } else if (child.name === "Link") {
      linkChild = child;
    } else if (child.name === "LinkMark") {
      const text = state.sliceDoc(child.from, child.to);
      if (text.startsWith("![")) {
        openEnd = child.to;
      } else if (text === "]" && openEnd !== null && altClose === null) {
        altClose = child.from;
      }
    }
  }
  if (url !== null) {
    // ![alt](url)
    const alt =
      openEnd !== null && altClose !== null
        ? state.sliceDoc(openEnd, altClose)
        : "";
    return {src: url, alt};
  }
  if (linkChild !== null) {
    // ![[filename]] — the inner Link's text is the filename
    const inner = linkTextRange(state, linkChild);
    if (inner === null) return null;
    const filename = state.sliceDoc(inner.textFrom, inner.textTo);
    return {src: filename, alt: filename};
  }
  return null;
}

// Builds the SPA note URL for a note path, matching Note.href and
// TreeExplorer.noteHref so wikilinks route through the app's /note handler.
function noteHref(notePath: string): string {
  return "/note/" + notePath.split("/").map(encodeURIComponent).join("/");
}

// Markdown paths are relative to the note's folder. Keep explicit SPA
// routes and other site URLs (including API links in system notes) intact.
export function markdownHref(raw: string, title: string): string | null {
  if (/^(?:[a-z][a-z0-9+.-]*:|\/\/|\/(?:note|api|attachments|static)\/)/i.test(raw)) return raw;
  if (/^www\./i.test(raw)) return normalizeUrl(raw);
  const [path] = raw.split(/[?#]/, 1);
  // Allow literal heading text as well as already escaped fragments.
  const suffix = raw.slice(path.length).replace(/#(.*)$/, (_, heading: string) =>
    "#" + encodeURIComponent(heading).replace(/%25([0-9a-f]{2})/gi, "%$1"),
  );
  if (path === "") return noteHref(title) + suffix;
  let decoded: string;
  try {
    decoded = decodeURIComponent(path);
  } catch {
    return null;
  }
  const segments = decoded.startsWith("/") ? [] : title.split("/").slice(0, -1);
  for (const part of decoded.split("/")) {
    if (part === "" || part === ".") continue;
    if (part === "..") {
      if (segments.length === 0) return null;
      segments.pop();
    } else segments.push(part);
  }
  const name = segments.join("/");
  if (name === "") return null;
  if (name.endsWith(".md") || name.startsWith(".meta/") || segments.at(-1)?.includes(".") !== true) {
    return noteHref(name.replace(/\.md$/, "")) + suffix;
  }
  return "/attachments/" + segments.map(encodeURIComponent).join("/") + suffix;
}

// Ensures a bare URL is openable: leaves scheme-bearing URLs (http,
// mailto, data, ...) and protocol-relative `//host` URLs alone, and
// prefixes `https://` for schemeless hosts (`www.example.com`).
function normalizeUrl(url: string): string {
  if (/^[a-z][a-z0-9+.-]*:/i.test(url)) return url;
  if (url.startsWith("//")) return "https:" + url;
  return "https://" + url;
}

function linkMark(href: string): Decoration {
  if (/^javascript:/i.test(href.replace(/[\t\n\r]/g, ""))) return Decoration.mark({});
  const attributes: Record<string, string> = {href, contenteditable: "false"};
  if (!href.startsWith("/note/")) {
    attributes.target = "_blank";
    attributes.rel = "noopener noreferrer";
  }
  return Decoration.mark({tagName: "a", class: "sb-link", attributes});
}

function renderedLink(event: MouseEvent): HTMLAnchorElement | null {
  return event.target instanceof Element ? event.target.closest<HTMLAnchorElement>("a.sb-link") : null;
}

// Hides the surrounding markup of inline links, renders images inline, and
// navigates (instead of placing the cursor) when a rendered link is clicked.
export function linkPlugin(): Extension {
  const hiddenDefinition = Decoration.replace({block: true});
  const decorationsField = decoratorStateField((state: EditorState): DecorationSet => {
    const decorations: { from: number, to: number, value: Decoration }[] = [];
    const definitions = new Map<string, Footnote>();
    const footnotes: {from: number, to: number, label: string, definition: boolean}[] = [];
    const noteTitle = state.facet(noteTitleFacet);
    const body = frontmatterBlock(state)?.body ?? 0;
    // Keep YAML values literal while the closing delimiter is being typed.
    const pending = body === 0 && /^---[ \t]*$/.test(state.doc.line(1).text);
    syntaxTree(state).iterate({
      from: body,
      enter(node) {
        if (node.from < body) return;
        if (pending && (node.name === "Link" || node.name === "Image" || node.name === "URL")
          && /^\s*(?:-\s+)?[^:]+:(?:\s|$)/.test(state.doc.lineAt(node.from).text)) return false;
        // A single-word definition parses as a LinkReference with a URL child.
        if (node.name === "Link" || node.name === "LinkReference") {
          const from = node.from;
          const to = node.name === "Link" ? node.to : node.node.firstChild?.to ?? node.to;
          // Lezer groups adjacent references as one reference-style link.
          const match = /^\[\^([^\s[\]]+)\](?:\[\^([^\s[\]]+)\])?$/.exec(state.sliceDoc(from, to));
          const label = match?.[1];
          const adjacent = match?.[2];
          if (label !== undefined && node.node.parent?.name !== "Image" &&
            !(from > 0 && state.sliceDoc(from - 1, from) === "[" && state.sliceDoc(to, to + 1) === "]")) {
            if (adjacent !== undefined) {
              const split = from + label.length + 3;
              footnotes.push({from, to: split, label, definition: false},
                {from: split, to, label: adjacent, definition: false});
              return false;
            }
            const line = state.doc.lineAt(from);
            const definition = /^ {0,3}$/.test(state.sliceDoc(line.from, from)) &&
              state.sliceDoc(to, to + 1) === ":";
            if (definition && !definitions.has(label)) {
              definitions.set(label, {from, references: [], index: definitions.size + 1, title: state.sliceDoc(to + 1, line.to).trim()});
            }
            footnotes.push({from, to, label, definition});
            return false;
          }
        }
        if (node.name === "Image") {
          const img = resolveImage(state, node);
          if (img === null) return;
          const src = resolveImageSrc(img.src, noteTitle);
          if (isCursorInRange(state, node.from, node.to)) {
            // Cursor inside: keep the raw markdown editable and show the
            // image as a block widget on its own line above it.
            decorations.push({
              from: node.from,
              to: node.from,
              value: Decoration.widget({
                widget: new ImageWidget(src, img.alt),
                block: true,
              }),
            });
          } else {
            decorations.push({
              from: node.from,
              to: node.to,
              value: Decoration.replace({
                widget: new ImageWidget(src, img.alt),
                block: false,
              }),
            });
          }
          return;
        }
        if (node.name === "URL") {
          // Bare/autolink URLs (standalone `https://x.com` or the inner
          // URL of `<https://x.com>`). URLs that belong to a Link/Image are
          // handled (or hidden) by their parent branch.
          const parent = node.node.parent;
          if (parent !== null && (parent.name === "Link" || parent.name === "Image")) {
            return;
          }
          if (isCursorInRange(state, node.from, node.to)) return;
          decorations.push({
            from: node.from,
            to: node.to,
            value: linkMark(normalizeUrl(state.sliceDoc(node.from, node.to))),
          });
          return;
        }
        if (node.name !== "Link") return;
        const range = linkTextRange(state, node);
        if (range === null) return;
        let {from, to} = node;
        let {textFrom} = range;
        const {textTo} = range;
        // A URL inside the label is not the Markdown destination.
        const url = node.node.getChildren("URL").find(child => child.from > textTo);
        let target: string;
        if (url !== undefined) {
          target = state.sliceDoc(url.from, url.to);
        } else {
          // Lezer parses only the inner bracket pair of a wikilink.
          if (from === 0 || state.sliceDoc(from - 1, from) !== "[" ||
            state.sliceDoc(to, to + 1) !== "]" || node.node.parent?.name === "Image") return false;
          from--;
          to++;
          const inner = state.sliceDoc(textFrom, textTo);
          const pipe = inner.indexOf("|");
          target = pipe < 0 ? inner : inner.slice(0, pipe);
          if (pipe >= 0) textFrom += pipe + 1;
          if (target.trim() === "" || textFrom === textTo) return false;
        }
        if (isCursorInRange(state, from, to)) return false;
        const href = markdownHref(target, noteTitle);
        if (href === null) return false;
        decorations.push(
          {from, to: textFrom, value: Decoration.replace({})},
          {from: textFrom, to: textTo, value: linkMark(href)},
          {from: textTo, to, value: Decoration.replace({})},
        );
        return false;
      },
    });
    for (const {from, to, label, definition} of footnotes) {
      const note = definitions.get(label);
      if (note === undefined) continue;
      if (definition) {
        const line = state.doc.lineAt(from);
        if (from === note.from && (state.readOnly || !isCursorInRange(state, line.from, line.to))) {
          decorations.push({from: line.from, to: line.to, value: hiddenDefinition});
        }
        continue;
      }
      note.references.push(from);
      if (!state.readOnly && isCursorInRange(state, from, to)) continue;
      decorations.push({
        from, to,
        value: Decoration.replace({widget: new FootnoteWidget(note.index, note.title, from)}),
      });
    }
    if (definitions.size > 0) {
      decorations.push({
        from: state.doc.length, to: state.doc.length,
        value: Decoration.widget({widget: new FootnoteSection([...definitions.values()]), block: true, side: 1}),
      });
    }
    return Decoration.set(
      decorations.map((d) => d.value.range(d.from, d.to)),
      true,
    );
  });
  const clickHandler = EditorView.domEventHandlers({
    // Keep CodeMirror from moving the cursor and removing the anchor before click.
    mousedown(event) {
      return event.button === 0 && renderedLink(event) !== null;
    },
    click(event) {
      if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return false;
      const href = renderedLink(event)?.getAttribute("href");
      if (href?.startsWith("/note/") !== true) return false;
      eventBus.emit("navigate", {href, event});
      return true;
    },
  });
  // Vertical motion skips block replacements. Enter the hidden source line
  // so the selection reveals it, just as clicking the footer does.
  function enterDefinition(view: EditorView, forward: boolean): boolean {
    const {state} = view;
    const cursor = state.selection.main;
    if (state.readOnly || !cursor.empty || state.selection.ranges.length !== 1) return false;
    const line = state.doc.lineAt(cursor.head);
    const number = line.number + (forward ? 1 : -1);
    if (number < 1 || number > state.doc.lines) return false;
    const next = state.doc.line(number);
    const iter = state.field(decorationsField).iter(next.from);
    while (iter.value !== null && iter.from <= next.from && iter.value !== hiddenDefinition) iter.next();
    if (iter.value !== hiddenDefinition || iter.from !== next.from) return false;
    if (view.lineWrapping && view.moveToLineBoundary(cursor, forward, true).head !== (forward ? line.to : line.from)) {
      return false;
    }
    const anchor = Math.min(next.from + cursor.head - line.from, next.to);
    view.dispatch({selection: {anchor}, scrollIntoView: true, userEvent: "select"});
    return true;
  }
  const arrows = Prec.high(keymap.of([
    {key: "ArrowUp", run: view => enterDefinition(view, false)},
    {key: "ArrowDown", run: view => enterDefinition(view, true)},
  ]));
  return [decorationsField, clickHandler, arrows];
}
