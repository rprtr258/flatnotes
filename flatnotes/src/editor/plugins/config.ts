import {EditorState} from "@codemirror/state";
import {CompletionContext, CompletionResult} from "@codemirror/autocomplete";
import {parser} from "@lezer/markdown";
import {parseDocument} from "yaml";
import api from "../../api.js";
import {Issue} from "../../config.js";

type Schema = {
  type: string,
  description?: string,
  default?: unknown,
  enum?: string[],
  properties?: Record<string, Schema>,
  items?: Schema,
};

function blocks(text: string) {
  const result: {start: number, end: number, line: number}[] = [];
  for (let node = parser.parse(text).topNode.firstChild; node !== null; node = node.nextSibling) {
    if (node.name !== "FencedCode") continue;
    const info = node.getChild("CodeInfo");
    if (info === null || text.slice(info.from, info.to).trim() !== "yaml config") continue;
    const opening = text.indexOf("\n", info.to);
    const closing = node.getChildren("CodeMark").at(1);
    const start = opening < 0 ? text.length : opening + 1;
    result.push({start, end: closing?.from ?? node.to, line: text.slice(0, start).split("\n").length});
  }
  return result;
}

// Provide syntax feedback immediately, while the authoritative schema check
// runs against the whole Markdown document on the server.
export function localIssues(text: string): Issue[] {
  return blocks(text).flatMap(({start, end, line}) =>
    parseDocument(text.slice(start,end), {prettyErrors: true}).errors.map(error => {
      const pos = error.linePos?.[0];
      return {line: line + (pos?.line ?? 1) - 1, column: pos?.col ?? 1, message: error.message.split("\n")[0]};
    }));
}

let schema: Schema | undefined;
export async function configCompletion(context: CompletionContext): Promise<CompletionResult | null> {
  const {pos,state} = context;
  const text = state.doc.toString();
  const block = blocks(text).find(b => b.start <= pos && pos <= b.end);
  if (block === undefined) return null;
  const lines = text.slice(block.start,pos).split("\n");
  const current = lines.pop() ?? "";
  const match = /^( *)(?:- )?(?:(\w+):[ ]*)([\w./-]*)$/.exec(current)
    ?? /^( *)(?:- )?()([\w]*)$/.exec(current);
  if (match === null || (!context.explicit && match[3] === "" && match[2] === "")) return null;
  const from = pos - match[3].length;

  // Walk outward by indentation so suggestions still work with incomplete YAML.
  const parents: string[] = [];
  let indent = match[1].length;
  for (const line of lines.reverse()) {
    const parent = /^( *)(\w+):\s*(?:#.*)?$/.exec(line);
    if (parent === null || parent[1].length >= indent) continue;
    indent = parent[1].length;
    parents.unshift(parent[2]);
  }
  try {
    schema ??= await api<Schema>("/api/config/schema");
    let node: Schema | undefined = schema;
    for (const name of parents) {
      node = node?.properties?.[name];
      if (node?.items !== undefined) node = node.items;
    }
    const key = match[2];
    if (key === "") {
      return {from, options: Object.entries(node?.properties ?? {}).map(([label, prop]) => ({
        label, type:"property", detail:prop.type, apply: label + ": ",
        info: [prop.description, prop.default === undefined ? "" : "Default: " + JSON.stringify(prop.default)].join(" "),
      }))};
    }
    const prop = node?.properties?.[key];
    let values = prop?.enum ?? (prop?.type === "boolean" ? ["true","false"] : []);
    if (parents.join(".") === "ui" && key === "home") {
      const notes = await api<{title:string}[]>("/api/search", {params:{term:"*"}});
      values = notes.map(note => note.title);
    }
    return {from, options: values.map(label => ({label, type:"value", apply:key === "home" ? JSON.stringify(label) : label}))};
  } catch {
    return null;
  }
}

export const configCompletions = EditorState.languageData.of(() => [{autocomplete:configCompletion}]);
