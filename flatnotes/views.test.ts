import {mockFetch} from "./vue-test-setup.js";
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
  expect(labels()).toEqual(["A"]);
  activeTitle.value = "folder/B";
  await saveNote("A", "folder/B", "");
  await Bun.sleep(0);
  expect(labels()).toEqual(["folder", "B"]);
  await removeNote("folder/B");
  await Bun.sleep(0);
  expect(labels()).toEqual([]);
  initial.resolve(Response.json([{title: "old"}]));
  await Bun.sleep(0);
  expect(root.textContent).toContain("No notes");
});
