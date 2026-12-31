import {EditorView} from "@codemirror/view";
import {linkPlugin} from "./src/editor/plugins/link.js";
import {expect, test} from "bun:test";
import {EditorState} from "@codemirror/state";
import {markdown} from "@codemirror/lang-markdown";
import {describeNote} from "./src/editor/outline.js";
import {frontmatter, frontmatterBlock, frontmatterPlugin} from "./src/editor/plugins/frontmatter.js";
import {queryBlocks} from "./src/editor/plugins/query.js";

test("the outline skips frontmatter and code and keeps source line numbers", () => {
  const doc = [
    "---", "# Hidden", "tags: [city, maps]", "route:", "  stops: [one, two]", "---",
    "## Start", "#city #trip", "~~~", "# Not a title", "#ignored", "~~~",
    "#### Detail", "### Next", "End", "===",
  ].join("\n");
  const info = describeNote(doc);
  expect(info.tags).toEqual(["city","maps","trip"]);
  expect(info.meta).toEqual({route:{stops:["one","two"]}});
  expect(info.headings.map(h => h.line)).toEqual([7,15]);
  expect(info.headings[0].children.map(h => h.text)).toEqual(["Detail","Next"]);
});

test("frontmatter must start at zero and end on a delimiter line", () => {
  expect(frontmatter("intro\n---\nx\n---")).toBeNull();
  expect(frontmatter("---\na: 1\n---text")).toBeNull();
  expect(frontmatter("---\n---\nbody")?.body).toBe(8);
  expect(frontmatter("---\r\nstatus: hello\r\n---\r\nbody")?.body).toBe(25);
  expect(describeNote("---\ntags: [\n---\n# Body").error).not.toBe("");
});

test("editing the delimiter updates the editor without losing the source", () => {
  const doc = "---\n~~~query\nfrom notes\n~~~\n---\n# Body";
  const state = EditorState.create({doc, extensions:[markdown(),frontmatterPlugin()]});
  expect(queryBlocks(state)).toHaveLength(0);
  const moved = state.update({selection:{anchor:doc.length}}).state;
  expect(moved.doc.toString()).toBe(doc);
  expect(frontmatterBlock(moved)?.body).toBe(doc.indexOf("# Body"));
  const edited = moved.update({changes:{from:0,to:3}}).state;
  expect(frontmatterBlock(edited)).toBeNull();
  expect(queryBlocks(edited)).toHaveLength(1);
});

test("frontmatter without metadata does not create empty sections", () => {
  const info = describeNote("---\ntags: [vue, editor]\n---\n#vue and `#hidden`");
  expect(info.tags).toEqual(["vue","editor"]);
  expect(info.meta).toEqual({});
  expect(info.headings).toEqual([]);
});

test("link preview preserves brackets in complete and unfinished YAML", () => {
  for (const suffix of ["", "\n---\n[[link]]"]) {
    const doc = "---\ntags: [a, b, c]\nref: [link]" + suffix;
    const state = EditorState.create({doc, extensions:[markdown(),frontmatterPlugin(),linkPlugin()]});
    const hidden: string[] = [];
    for (const set of state.facet(EditorView.decorations)) {
      if (typeof set === "function") continue;
      set.between(0, doc.length, (from, to, decoration) => {
        if (from < to && decoration.point) hidden.push(doc.slice(from,to));
      });
    }
    expect(hidden).toEqual(suffix === "" ? [] : ["[[", "]]"]);
  }
});
