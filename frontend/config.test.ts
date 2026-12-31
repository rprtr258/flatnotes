import {afterEach, expect, test} from "bun:test";
import {createApp, App} from "vue";
import {EditorState} from "@codemirror/state";
import {CompletionContext} from "@codemirror/autocomplete";
import {mockFetch} from "./vue-test-setup.js";
import NoteViewerEditor from "./src/components/NoteViewerEditor.vue";
import {configCompletion, localIssues} from "./src/editor/plugins/config.js";

const originalFetch = globalThis.fetch;
let app: App | undefined;
afterEach(() => {
  app?.unmount();
  app = undefined;
  globalThis.fetch = originalFetch;
});

test("config completions are schema-driven and scoped to top-level config blocks", async () => {
  mockFetch(async () => Response.json({
    properties: {ui: {properties: {theme: {type:"string",enum:["dark","light"]}}}},
  }));
  const complete = async (before:string) => {
    const state = EditorState.create({doc:before + "\n~~~"});
    const result = await configCompletion(new CompletionContext(state,before.length,true));
    return result?.options.map(o => o.label);
  };
  expect(await complete("~~~yaml config\nui:\n  th")).toEqual(["theme"]);
  expect(await complete("~~~yaml config\nui:\n  theme: ")).toEqual(["dark","light"]);
  expect(await complete("~~~yaml\nui:\n  th")).toBeUndefined();
  expect(await complete("~~~~~markdown\n~~~yaml config\nui:\n  th")).toBeUndefined();
  expect(localIssues("Intro\n~~~yaml config\nui: }\n~~~")[0].line).toBe(3);
});

test("a missing config stays a draft, and stale validation cannot enable invalid writes", async () => {
  const stale = Promise.withResolvers<Response>();
  const writes:string[] = [];
  mockFetch(async (path,options) => {
    if (options?.method === "GET") return Response.json({}, {status:404});
    if (typeof options?.body !== "string") throw new Error("Expected a JSON body");
    const {content} = JSON.parse(options.body) as {content: string};
    if (path === "/api/config/validate") {
      if (content === "old") return stale.promise;
      return Response.json({issues: content === "bad" ? [{line:1,column:1,message:"Invalid key"}] : []});
    }
    writes.push(content);
    return Response.json({title:"CONFIG",content,lastModified:1});
  });
  const root = document.createElement("div");
  app = createApp(NoteViewerEditor, {titleToLoad:"CONFIG"});
  app.mount(root);
  await Bun.sleep(0);
  const input = root.querySelector("textarea");
  if (input === null) throw new Error("Expected a config editor");
  expect(input.value).toContain("yaml config");
  const edit = async (text:string) => {
    input.value = text;
    input.dispatchEvent(new window.Event("input"));
    await Bun.sleep(250);
  };
  await edit("old");
  await edit("bad");
  stale.resolve(Response.json({issues:[]}));
  await Bun.sleep(0);
  expect(root.textContent).not.toContain("Invalid key");
  expect(root.querySelector(".config-error")?.getAttribute("title")).toBe("Invalid key");
  expect(root.querySelector("button")).toBeNull();
  await Bun.sleep(850);
  await edit("fixed");
  expect(writes).toEqual([]);
  await Bun.sleep(850);
  expect(writes).toEqual(["fixed"]);
});

test("resolved YAML source comments link to the defining line", async () => {
  const {EditorView} = await import("@codemirror/view");
  const {configSources} = await import("./src/editor/plugins/configSources.js");
  globalThis.MutationObserver = window.MutationObserver;
  globalThis.Window = window.Window;
  globalThis.Node = window.Node;
  const view = new EditorView({
    parent: document.body,
    doc: "ui:\n    # [CONFIG.md:12](/note/CONFIG#L12)\n    theme: dark",
    extensions: [configSources],
  });
  try {
    expect(view.dom.querySelector("a")?.getAttribute("href")).toBe("/note/CONFIG#L12");
  } finally {
    view.destroy();
  }
});
