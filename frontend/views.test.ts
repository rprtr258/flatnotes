import {mockFetch} from "./vue-test-setup.js";
import NoteInspector from "./src/components/NoteInspector.vue";
import {Note} from "./src/classes.js";
import TreeExplorer from "./src/components/TreeExplorer.vue";
import {removeNote, saveNote} from "./src/notes.js";
import {afterEach, expect, test} from "bun:test";
import {createApp, h, ref, App} from "vue";
import SearchResults from "./src/components/SearchResults.vue";
import RecentlyModified from "./src/components/RecentlyModified.vue";
import Modal from "./src/ui/Modal.vue";

const originalFetch = globalThis.fetch;
let app: App | undefined;

afterEach(() => {
  app?.unmount();
  app = undefined;
  globalThis.fetch = originalFetch;
});

test("search ignores stale results and falls back to score for invalid sort values", async () => {
  history.replaceState(null, "", "/search?sortBy=1bad");
  const first = Promise.withResolvers<Response>();
  const results = (title: string) => Response.json([{title, score: 1, lastModified: 1}]);
  mockFetch(async path => typeof path === "string" && path.endsWith("=old") ? first.promise : results("new"));
  const term = ref("old");
  const root = document.createElement("div");
  app = createApp(() => h(SearchResults, {searchTerm: term.value}));
  app.mount(root);
  term.value = "new";
  await Bun.sleep(0);
  expect(root.querySelector("select")?.value).toBe("0");
  expect(root.querySelector(".result-title")?.textContent).toBe("new");
  first.resolve(results("old"));
  await Bun.sleep(0);
  expect(root.querySelector(".result-title")?.textContent).toBe("new");
});

test("empty tags preserve the first note prompt", async () => {
  mockFetch(async () => Response.json([]));
  const root = document.createElement("div");
  app = createApp(RecentlyModified);
  app.mount(root);
  await Bun.sleep(0);
  expect(root.textContent).toContain("add your first note");
});

test("unmounting an open modal restores body scrolling", () => {
  app = createApp(Modal, {modelValue: true});
  app.mount(document.createElement("div"));
  expect(document.body.classList.contains("modal-open")).toBe(true);
  app.unmount();
  app = undefined;
  expect(document.body.classList.contains("modal-open")).toBe(false);
});

test("explorer reflects creates, moves and deletes even when an older search finishes last", async () => {
  const initial = Promise.withResolvers<Response>();
  let titles: string[] = [];
  mockFetch(async (_path, options) => {
    if (options?.method === "GET") return Response.json(titles.map(title => ({title})));
    if (options?.method === "DELETE") {
      titles = [];
      return new Response(null, {status: 204});
    }
    if (typeof options?.body !== "string") throw new Error("Expected a JSON body");
    const body = JSON.parse(options.body) as {newTitle?: string, title: string};
    const title = body.newTitle ?? body.title;
    titles = [title];
    return Response.json({title, lastModified: 1});
  });
  const server = globalThis.fetch;
  mockFetch(() => initial.promise);
  const root = document.createElement("div");
  const activeTitle = ref<string | null>(null);
  app = createApp(() => h(TreeExplorer, {activeTitle: activeTitle.value}));
  app.mount(root);
  globalThis.fetch = server;
  const labels = () => Array.from(root.querySelectorAll(".tree-row .label"), el => el.textContent);
  await saveNote(null, "A", "");
  await Bun.sleep(0);
  expect(labels()).toEqual([".meta", "A", "CONFIG"]);
  activeTitle.value = "folder/B";
  await saveNote("A", "folder/B", "");
  await Bun.sleep(0);
  expect(labels()).toEqual([".meta", "folder", "B", "CONFIG"]);
  await removeNote("folder/B");
  await Bun.sleep(0);
  expect(labels()).toEqual([".meta", "CONFIG"]);
  initial.resolve(Response.json([{title: "old"}]));
  await Bun.sleep(0);
  expect(labels()).toEqual([".meta", "CONFIG"]);
});

test("virtual folders use the explorer tree and root CONFIG appears once", async () => {
  mockFetch(async () => Response.json([{title: "CONFIG"}]));
  const root = document.createElement("div");
  app = createApp(TreeExplorer, {activeTitle: null});
  app.mount(root);
  await Bun.sleep(0);
  root.querySelector<HTMLElement>(".tree-row.dir")?.click();
  await Bun.sleep(0);
  root.querySelector<HTMLButtonElement>("[aria-label=\"docs\"]")?.click();
  await Bun.sleep(0);
  expect(Array.from(root.querySelectorAll(".tree-row .label"), el => el.textContent))
    .toEqual([".meta", "docs", "CONFIG", "QUERY", "CHEATSHEET", "CONFIG.resolved", "DOCTOR", "TAGS", "CONFIG"]);
  expect(root.querySelectorAll("a[href=\"/note/CONFIG\"]").length).toBe(1);
  expect(root.querySelector("a[href=\"/note/.meta/docs/CONFIG\"]")).not.toBeNull();
});

test("only folders with a physical or virtual index use a filled folder icon", async () => {
  mockFetch(async () => Response.json([{title: "Books/index"}, {title: "Work/Task"}]));
  const root = document.createElement("div");
  app = createApp(TreeExplorer, {activeTitle: ".meta/docs/index"});
  app.mount(root);
  await Bun.sleep(0);
  const icon = (folder: string) => root.querySelector(`button[aria-label="${folder}"] + i`)?.className;
  expect(icon("Books")).toBe("bi bi-folder-fill");
  expect(icon("docs")).toBe("bi bi-folder-fill");
  expect(icon("Work")).toBe("bi bi-folder");
  expect(icon(".meta")).toBe("bi bi-folder-symlink");
});

test.each(["input", "blurred", "keyup"])("Escape closes a modal (%s)", async scenario => {
  const open = ref(true);
  app = createApp(() => h(Modal, {
    modelValue: open.value,
    "onUpdate:modelValue": (value: boolean) => { open.value = value; },
  }, () => h("input", {id: "modal-test"})));
  app.mount(document.createElement("div"));
  await Bun.sleep(0);
  const input = document.querySelector<HTMLInputElement>("#modal-test");
  if (input === null) throw new Error("Missing input");
  input.focus();
  if (scenario !== "input") input.blur();
  const type = scenario === "keyup" ? "keyup" : "keydown";
  document.activeElement?.dispatchEvent(new window.KeyboardEvent(type, {key:"Escape", bubbles:true}));
  expect(open.value).toBe(false);
});

test("inspector links YAML and inline tags to the tag index", () => {
  const root = document.createElement("div");
  app = createApp(NoteInspector, {note: new Note(), content: "---\ntags: [C++]\n---\n#Дом"});
  app.mount(root);
  expect(Array.from(root.querySelectorAll("a.tag"), el => el.getAttribute("href")))
    .toEqual(["/note/.meta/TAGS#c%2B%2B", "/note/.meta/TAGS#" + encodeURIComponent("дом")]);
});
