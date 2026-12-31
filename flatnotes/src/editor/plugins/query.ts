import {frontmatterBlock} from "./frontmatter.js";
import {EditorState, StateEffect, StateField, Extension} from "@codemirror/state";
import {Decoration, EditorView, ViewPlugin, WidgetType, ViewUpdate} from "@codemirror/view";
import {syntaxTree} from "@codemirror/language";
import {CompletionContext} from "@codemirror/autocomplete";
import api from "../../api.js";
import {eventBus} from "../../eventBus.js";
import {toast} from "../../composables/useToast.js";
import {isCursorInRange} from "../util.js";
import {noteTitleFacet} from "./link.js";

type Row = Record<string, unknown>;
type Result = {
  source: string,
  view: "list" | "table" | "tasks" | "count",
  columns: string[],
  groups: {key: unknown, rows: Row[]}[],
  truncated: boolean,
};
type Outcome = Result | {message: string};
type Block = {from: number, to: number, text: string, start: number};

export function queryBlocks(state: EditorState): Block[] {
  const blocks: Block[] = [];
  if (state.readOnly || state.facet(noteTitleFacet).startsWith(".meta/")) return blocks;
  const body = frontmatterBlock(state)?.body ?? 0;
  for (let node = syntaxTree(state).topNode.firstChild; node !== null; node = node.nextSibling) {
    if (node.from < body || node.name !== "FencedCode") continue;
    const info = node.getChild("CodeInfo");
    if (info === null || state.sliceDoc(info.from,info.to).trim() !== "query") continue;
    const start = state.doc.lineAt(node.from).to + 1;
    const end = node.lastChild?.name === "CodeMark" ? node.lastChild.from : node.to;
    blocks.push({from: node.from, to: node.to, start, text: state.sliceDoc(start,end)});
  }
  return blocks;
}

const fields: Record<string, string[]> = {
  notes: "title path modified created tags meta".split(" "),
  tasks: "note line text done tags".split(" "),
  files: "path size mime modified references".split(" "),
  links: "note line text raw kind target fragment image broken".split(" "),
  tags: "name count notes".split(" "),
  diagnostics: "severity rule path line column message target".split(" "),
};

export async function completeQuery(ctx: CompletionContext) {
  const block = queryBlocks(ctx.state).find(b => b.start <= ctx.pos && ctx.pos <= b.to);
  if (block === undefined) return null;
  const word = ctx.matchBefore(/[\p{L}\p{N}_.]*/u);
  const from = word?.from ?? ctx.pos;
  const before = ctx.state.sliceDoc(block.start,from).trim();
  const source = /^from\s+(\w+)/.exec(before)?.[1];
  let labels = ["from"];
  if (before === "from") labels = Object.keys(fields);
  else if (/\bview$/.test(before)) {
    labels = ["table","list","count"];
    if (source === "tasks") labels.push("tasks");
  } else if (source !== undefined && Object.hasOwn(fields,source)) {
    const tags = /\btags\s+like\s*"$/.test(before);
    if (tags || word?.text.startsWith("meta.") === true) {
      const result = await api<Result>("/api/query", {body:{text:"from notes select tags, meta"}}).catch(() => null);
      const values = result?.groups.flatMap(g => g.rows.flatMap(r =>
        tags ? r.tags as string[] : Object.keys(r.meta as Row).map(k => "meta."+k),
      )) ?? [];
      labels = [...new Set(values)];
    } else {
      labels = [...fields[source], "where","like","and","or","not","sort","asc","desc",
        "limit","group by","select","view","true","false","null","current.title"];
    }
  }
  return {from,options:labels.map(label => ({label}))};
}

function node<K extends keyof HTMLElementTagNameMap>(tag: K, text = "") {
  const el = document.createElement(tag);
  el.textContent = text;
  return el;
}
function display(value: unknown): string {
  return typeof value === "string" ? value : JSON.stringify(value);
}
function link(title: string, line?: unknown) {
  const a = node("a",title);
  const href = "/note/"+title.split("/").map(encodeURIComponent).join("/")+(typeof line === "number" && line > 0 ? "?line="+String(line) : "");
  a.href = href;
  a.onclick = event => {
    event.preventDefault();
    eventBus.emit("navigate",{href,event});
  };
  return a;
}
function cell(parent: HTMLElement, row: Row, column: string) {
  const value = row[column];
  if ((column === "title" || column === "note") && typeof value === "string") {
    parent.append(link(value,row.line));
  } else if (column === "notes" && Array.isArray(value)) {
    for (const [i, title] of value.entries()) {
      if (i > 0) parent.append(", ");
      parent.append(link(display(title)));
    }
  } else parent.append(display(value));
}

async function toggle(view: EditorView, row: Row, done: boolean) {
  const line = Number(row.line);
  const state = view.state;
  if (row.note !== state.facet(noteTitleFacet)) {
    await api("/api/tasks/set",{body:{note:row.note,revision:row._revision,line,done}});
    return;
  }
  // An HTTP patch to the currently open note could overwrite an unsaved edit.
  const disk = await api<{content: string, revision: string}>("/api/notes/" + encodeURIComponent(String(row.note)));
  if (view.state.doc !== state.doc || view.state.readOnly || view.state.facet(noteTitleFacet) !== row.note ||
      disk.content.replace(/\r\n?/g,"\n") !== state.doc.toString()) throw new Error("Unsaved task");
  if (disk.revision === "" || disk.revision !== row._revision) throw new Error("Stale task");
  const source = state.doc.line(line);
  let marker = -1;
  syntaxTree(state).iterate({from:source.from,to:source.to,enter(n) {
    if (n.name === "TaskMarker") marker = n.from;
  }});
  if (marker < 0 || state.sliceDoc(marker+3,source.to).trim() !== row.text ||
      (state.sliceDoc(marker,marker+3) === "[ ]") !== done) throw new Error("Missing task marker");
  view.dispatch({changes:{from:marker,to:marker+3,insert:done ? "[x]" : "[ ]"},userEvent:"input"});
}

class QueryWidget extends WidgetType {
  constructor(readonly block: Block,readonly outcome: Outcome) { super(); }
  eq(other: QueryWidget) {
    return this.block.start === other.block.start && this.outcome === other.outcome;
  }
  toDOM(view: EditorView) {
    const wrap = node("div");
    wrap.className = "sb-query sb-table";
    wrap.onclick = event => {
      if (event.target instanceof Element && event.target.closest("a, input") !== null) return;
      if (window.getSelection()?.isCollapsed === false) return;
      view.dispatch({selection:{anchor:Math.min(this.block.start,view.state.doc.length)}});
      view.focus();
    };
    const result = this.outcome;
    if ("message" in result) {
      wrap.append(node("strong",result.message));
      return wrap;
    }
    if (!result.groups.some(g => g.rows.length > 0)) wrap.append(node("span","No matches"));
    for (const group of result.groups) {
      if (group.key !== null && group.key !== undefined) wrap.append(node("strong",display(group.key)));
      if (result.view === "count") {
        wrap.append(node("div",String(group.rows[0].count)));
      } else if (result.view === "table") {
        const table = node("table");
        const header = table.createTHead().insertRow();
        for (const col of result.columns) header.append(node("th",col));
        const body = table.createTBody();
        for (const row of group.rows) {
          const tr = body.insertRow();
          for (const col of result.columns) cell(tr.insertCell(),row,col);
        }
        wrap.append(table);
      } else {
        for (const row of group.rows) {
          const item = node("div");
          if (result.view === "tasks") {
            const box = node("input");
            box.type = "checkbox";
            box.checked = Boolean(row.done);
            box.setAttribute("aria-label",String(row.text));
            box.onchange = async () => {
              box.disabled = true;
              try {
                await toggle(view,row,box.checked);
              } catch {
                box.checked = Boolean(row.done);
                toast("Could not change this task. Check the source note.",{variant:"danger"});
              } finally {
                box.disabled = false;
                view.plugin(loader)?.refresh();
              }
            };
            item.append(box," ",String(row.text)," ",link(String(row.note),row.line));
          } else {
            const cols = result.source === "notes" && result.columns.join(" ") === fields.notes.join(" ") ? ["title"] : result.columns;
            for (const [i, col] of cols.entries()) {
              if (i > 0) item.append(" · ");
              cell(item,row,col);
            }
          }
          wrap.append(item);
        }
      }
    }
    if (result.truncated) wrap.append(node("em","Results truncated"));
    return wrap;
  }
}

const loaded = StateEffect.define<Map<string,Outcome>>();
const results = StateField.define<Map<string,Outcome>>({
  create: () => new Map(),
  update(value,tr) {
    for (const effect of tr.effects) if (effect.is(loaded)) return effect.value;
    return value;
  },
  provide: field => EditorView.decorations.compute([field,"doc","selection"],state => {
    const data = state.field(field);
    return Decoration.set(queryBlocks(state).flatMap(b => {
      const outcome = data.get(b.text);
      // Position zero is the initial selection when opening a dashboard.
      const atStart = b.from === (frontmatterBlock(state)?.body ?? 0) && state.selection.main.to === b.from;
      if (outcome === undefined || (!atStart && isCursorInRange(state,b.from,b.to))) return [];
      return [Decoration.replace({block:true,widget:new QueryWidget(b,outcome)}).range(b.from,b.to)];
    }));
  }),
});

const loader = ViewPlugin.fromClass(class {
  timer?: number;
  generation = 0;
  constructor(readonly view: EditorView) {
    window.addEventListener("flatnotes:saved",this.refresh);
    window.addEventListener("focus",this.refresh);
    this.refresh();
  }
  update(update: ViewUpdate) {
    if (update.docChanged || update.startState.facet(noteTitleFacet) !== update.state.facet(noteTitleFacet)) this.refresh();
  }
  refresh = () => {
    const id = ++this.generation;
    window.clearTimeout(this.timer);
    this.timer = window.setTimeout(() => this.run(id),250);
  };
  async run(id: number) {
    const {state} = this.view;
    const blocks = [...new Set(queryBlocks(state).map(b => b.text))];
    if (blocks.length === 0) return;
    if (!document.hidden) {
      const current = state.facet(noteTitleFacet);
      const values: Outcome[] = [];
      for (let i=0; i<blocks.length; i+=64) {
        const batch = blocks.slice(i,i+64);
        const rows = await api<Outcome[]>("/api/query",{body:{blocks:batch,current}})
          .catch(() => batch.map(() => ({message:"Could not load query results."})));
        if (id !== this.generation) return;
        values.push(...rows);
      }
      if (id !== this.generation) return;
      const previous = this.view.state.field(results);
      const next = new Map(blocks.map((text,i) => [text,values[i]]));
      if (JSON.stringify([...previous]) !== JSON.stringify([...next])) {
        this.view.dispatch({effects:loaded.of(next)});
      }
    }
    this.timer = window.setTimeout(() => this.run(id),15000);
  }
  destroy() {
    this.generation++;
    window.clearTimeout(this.timer);
    window.removeEventListener("flatnotes:saved",this.refresh);
    window.removeEventListener("focus",this.refresh);
  }
});

export function queryPlugin(): Extension {
  return [results,loader,EditorState.languageData.of(() => [{autocomplete:completeQuery}]),
    EditorView.baseTheme({
      ".sb-query":{padding:"0.5rem",borderLeft:"3px solid var(--colour-brand)",overflow:"auto"},
      ".sb-query strong":{display:"block",margin:"0.25em 0"},
    })];
}
