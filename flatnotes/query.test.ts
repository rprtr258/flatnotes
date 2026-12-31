import {expect, test} from "bun:test";
import {CompletionContext} from "@codemirror/autocomplete";
import {markdown} from "@codemirror/lang-markdown";
import {EditorState} from "@codemirror/state";
import {EditorView} from "@codemirror/view";
import {GFM} from "@lezer/markdown";
import {completeQuery, queryBlocks, queryPlugin} from "./src/editor/plugins/query.js";
import {noteTitleFacet} from "./src/editor/plugins/link.js";
import {mockFetch} from "./vue-test-setup.js";

function editor(doc: string, readOnly = false) {
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  return EditorState.create({doc, extensions:[
    markdown({extensions:[GFM]}), noteTitleFacet.of("Test"), EditorState.readOnly.of(readOnly), queryPlugin(),
  ]});
}

test("only top-level query fences execute in editable notes", () => {
  const doc = "~~~~md\n~~~query\nfrom files\n~~~\n~~~~\n\n> ~~~query\n> from tasks\n> ~~~\n\n~~~query\nfrom notes\n~~~";
  expect(queryBlocks(editor(doc)).map(b => b.text)).toEqual(["from notes\n"]);
  expect(queryBlocks(editor(doc,true))).toEqual([]);
});

test("completion fields follow the selected query source", async () => {
  const state = editor("~~~query\nfrom tasks where d\n~~~");
  const ctx = new CompletionContext(state,state.doc.line(2).to,true);
  const fields = (await completeQuery(ctx))?.options.map(x => x.label);
  expect(fields).toContain("done");
  expect(fields).not.toContain("modified");
});

test("query preview navigates to source and editing restores the block", async () => {
  const original = globalThis.fetch;
  mockFetch(async () => Response.json([{
    source:"tasks",view:"tasks",columns:["note","line","text","done"],
    groups:[{key:null,rows:[{note:"A/B",line:4,text:"task",done:false}]}],
  }]));
  const view = new EditorView({state:editor("# Dashboard\n\n~~~query\nfrom tasks\n~~~"),parent:document.body});
  try {
    await Bun.sleep(400);
    expect(view.dom.querySelector(".sb-query a")?.getAttribute("href")).toBe("/note/A/B?line=4");
    expect(view.dom.querySelector(".sb-query button")).toBeNull();
    view.dispatch({selection:{anchor:view.state.doc.line(4).from}});
    expect(view.dom.querySelector(".sb-query")).toBeNull();
    expect(view.state.doc.lineAt(view.state.selection.main.head).text).toBe("from tasks");
  } finally {
    view.destroy();
    globalThis.fetch = original;
  }
});

test("first-block dashboard can toggle its own saved task in the editor", async () => {
  const doc = "~~~query\nfrom tasks\n~~~\n\n- [ ] local";
  const hash = await crypto.subtle.digest("SHA-256",new TextEncoder().encode(doc));
  const revision = Buffer.from(hash).toString("hex");
  const original = globalThis.fetch;
  mockFetch(async path => path === "/api/notes/Test" ? Response.json({content:doc,revision}) : Response.json([{
    source:"tasks",view:"tasks",columns:["note","line","text","done"],
    groups:[{key:null,rows:[{note:"Test",line:5,text:"local",done:false,_revision:revision}]}],
  }]));
  const view = new EditorView({state:editor(doc),parent:document.body});
  try {
    await Bun.sleep(400);
    view.dom.querySelector<HTMLInputElement>(".sb-query input")?.click();
    await Bun.sleep(25);
    expect(view.state.doc.line(5).text).toBe("- [x] local");
    view.dom.querySelector<HTMLElement>(".sb-query")?.click();
    expect(view.dom.querySelector(".sb-query")).toBeNull();
    expect(view.state.selection.main.head).toBe(view.state.doc.line(2).from);
  } finally {
    view.destroy();
    globalThis.fetch = original;
  }
});
