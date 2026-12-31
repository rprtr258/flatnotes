import {markdownLanguage} from "@codemirror/lang-markdown";
import {parseDocument} from "yaml";
import {frontmatter} from "./plugins/frontmatter.js";

export type Heading = {text: string, level: number, line: number, children: Heading[]};

export function describeNote(content: string) {
  const matter = frontmatter(content);
  const meta: Record<string, unknown> = {};
  let error = "";
  if (matter !== null) {
    try {
      const doc = parseDocument(matter.yaml);
      if (doc.errors.length > 0) throw doc.errors[0];
      // Never resolve aliases into cyclic or exponentially large UI trees.
      const fields: unknown = doc.toJS({maxAliasCount:0});
      if (fields !== null && typeof fields === "object" && !Array.isArray(fields)) {
        for (const [key, value] of Object.entries(fields)) {
          if (key !== "__proto__") meta[key] = value;
        }
      }
    } catch (e) {
      error = e instanceof Error ? e.message : "Invalid YAML";
    }
  }

  const tags = new Set<string>();
  const declared = Array.isArray(meta.tags) ? meta.tags as unknown[] : [meta.tags];
  if (declared.every(tag => typeof tag === "string")) {
    for (const tag of declared) tags.add(tag.replace(/^#/, ""));
    delete meta.tags;
  }
  const body = content.slice(matter?.body ?? 0);
  const root: Heading = {text:"", level:0, line:0, children:[]};
  const parents = [root];
  let line = content.slice(0, matter?.body ?? 0).split("\n").length;
  let previous = 0;
  let prose = 0;
  function collect(end: number) {
    for (const match of body.slice(prose,end).matchAll(/(?:^|\s)#([\p{L}\p{M}\p{N}_]+)/gu)) tags.add(match[1]);
  }
  markdownLanguage.parser.parse(body).iterate({
    enter(node) {
      if (/^(FencedCode|CodeBlock|InlineCode|URL|HTMLBlock)$/.test(node.name)) {
        collect(node.from);
        prose = node.to;
        return false;
      }
      const match = /^(?:ATX|Setext)Heading([1-6])$/.exec(node.name);
      if (match === null) return;
      const text = body.slice(node.from,node.to).split("\n")[0].replace(/^#{1,6}\s+/, "").replace(/\s+#+$/, "").trim();
      if (text === "") return;
      const level = Number(match[1]);
      while (parents[parents.length-1].level >= level) parents.pop();
      line += body.slice(previous, node.from).split("\n").length - 1;
      previous = node.from;
      const heading: Heading = {text, level, line, children:[]};
      parents[parents.length-1].children.push(heading);
      parents.push(heading);
    },
  });
  collect(body.length);
  return {headings:root.children, meta, tags:[...tags], error};
}
