import {afterEach, expect, test} from "bun:test";
import {createApp, h, ref, type App} from "vue";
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
  globalThis.fetch = async path => String(path).endsWith("=old") ? first.promise : results("new");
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
  globalThis.fetch = async () => Response.json([]);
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
