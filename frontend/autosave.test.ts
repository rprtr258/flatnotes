import {resolveConfirm} from "./src/composables/useModal.js";
import {afterEach, beforeEach, expect, test} from "bun:test";
import {browser, mockFetch} from "./vue-test-setup.js";
import {createApp} from "vue";
import App from "./src/components/App.vue";
import {eventBus} from "./src/eventBus.js";

const settle = () => Bun.sleep(0);
let app: ReturnType<typeof createApp>;
let pending: ReturnType<typeof Promise.withResolvers<Response>>;
let writes: { path: string, body: { newContent: string } }[];
const originalFetch = globalThis.fetch;
// eslint-disable-next-line @typescript-eslint/unbound-method -- Restore the original property without calling it.
const originalConfirm = window.confirm;
const note = (title: string, content: string) => Response.json({title, content, lastModified: 1});

beforeEach(async () => {
  history.replaceState(null, "", "/note/A");
  window.confirm = () => false;
  writes = [];
  pending = Promise.withResolvers<Response>();
  mockFetch(async (path, options) => {
    if (typeof path !== "string") throw new Error("Expected a URL string");
    if (path === "/api/config") return Response.json({
      settings: {ui: {theme: "auto", home: ""}, editor: {lineNumbers: false}}, fallback: "",
    });
    if (path === "/api/query") return Response.json({groups: [], truncated: false});
    if (path.startsWith("/api/search") || path === "/api/tags") return Response.json([]);
    if (options?.method === "GET") return note(decodeURIComponent(path.slice("/api/notes/".length)), "original");
    if (typeof options?.body !== "string") throw new Error("Expected a JSON body");
    writes.push({path, body: JSON.parse(options.body) as {newContent: string}});
    return pending.promise;
  });
  document.body.innerHTML = "<div id=\"app\"></div>";
  app = createApp(App);
  app.mount("#app");
  await settle();
});

afterEach(() => {
  window.confirm = originalConfirm;
  app.unmount();
  globalThis.fetch = originalFetch;
});

function textarea() {
  const input = browser.document.querySelector("textarea");
  if (input === null) throw new Error("Missing editor textarea");
  return input;
}

function edit(value: string) {
  const input = textarea();
  input.value = value;
  input.dispatchEvent(new browser.Event("input"));
}

test("a delayed save cannot replace newer edits", async () => {
  edit("first");
  await Bun.sleep(1050);
  expect(writes).toHaveLength(1);
  const remove = Array.from(document.querySelectorAll("button")).find(el => el.textContent.trim() === "Delete");
  expect(remove?.disabled).toBe(true);
  expect(document.querySelector("[aria-label=\"Saving\"]")).not.toBeNull();
  edit("second");
  const first = pending;
  pending = Promise.withResolvers<Response>();
  first.resolve(note("A", "first"));
  await settle();
  expect(remove?.disabled).toBe(false);
  expect(document.querySelector("[aria-label=\"Saving\"]")).toBeNull();
  expect(document.querySelector("textarea")?.value).toBe("second");
  expect(window.onbeforeunload).toBeTruthy();
  await Bun.sleep(1050);
  expect(writes[1].body.newContent).toBe("second");
  pending.resolve(note("A", "second"));
  await settle();
  expect(window.onbeforeunload).toBeNull();
});

for (const href of ["/", "/note/B"]) {
  test("navigation flushes pending edits before opening " + href, async () => {
    edit("unsaved");
    eventBus.emit("navigate", {href});
    await settle();
    expect(writes).toHaveLength(1);
    expect(writes[0].path).toBe("/api/notes/A");
    expect(writes[0].body.newContent).toBe("unsaved");
    pending.resolve(note("A", "unsaved"));
    await settle();
    expect(location.pathname).toBe(href);
    if (href === "/note/B") expect(textarea().value).toBe("original");
  });
}

test("a conflict keeps the unsaved draft open", async () => {
  edit("draft");
  eventBus.emit("navigate", {href: "/"});
  pending.resolve(Response.json({message: "duplicate"}, {status: 409}));
  await settle();
  expect(location.pathname).toBe("/note/A");
  expect(textarea().value).toBe("draft");
  expect(window.onbeforeunload).toBeTruthy();
});

test("creating a note queues subsequent edits as a PATCH", async () => {
  eventBus.emit("navigate", {href: "/new"});
  await settle();
  const title = browser.document.querySelector(".title-input");
  if (!(title instanceof browser.HTMLInputElement)) throw new Error("Missing title input");
  title.value = "new note";
  title.dispatchEvent(new browser.Event("input"));
  edit("first");
  eventBus.emit("navigate", {href: "/"});
  await settle();
  expect(writes[0].path).toBe("/api/notes");
  const remove = Array.from(document.querySelectorAll("button")).find(el => el.textContent.trim() === "Delete");
  expect(remove).toBeUndefined();
  expect(document.querySelector("[aria-label=\"Saving\"]")).not.toBeNull();
  edit("second");
  const first = pending;
  pending = Promise.withResolvers<Response>();
  first.resolve(note("new note", "first"));
  await settle();
  expect(writes).toHaveLength(2);
  expect(writes[1].path).toBe("/api/notes/new%20note");
  expect(writes[1].body.newContent).toBe("second");
  pending.resolve(note("new note", "second"));
  await settle();
  expect(location.pathname).toBe("/");
});

test("a new note cannot inherit text from a saved draft", async () => {
  edit("saved");
  eventBus.emit("navigate", {href: "/new"});
  pending.resolve(note("A", "saved"));
  await settle();
  expect(location.pathname).toBe("/new");
  expect(textarea().value).toBe("");
});

test("back navigation waits for save and stays on the draft on failure", async () => {
  edit("draft");
  history.replaceState(null, "", "/");
  browser.dispatchEvent(new browser.PopStateEvent("popstate"));
  await settle();
  expect(writes[0].body.newContent).toBe("draft");
  pending.resolve(Response.json({}, {status: 409}));
  await settle();
  expect(location.pathname).toBe("/note/A");
  expect(textarea().value).toBe("draft");
});

test("leaving an untitled draft requires confirmation", async () => {
  eventBus.emit("navigate", {href: "/new"});
  await settle();
  edit("discard");
  eventBus.emit("navigate", {href: "/"});
  await settle();
  expect(location.pathname).toBe("/new");
  window.confirm = () => true;
  eventBus.emit("navigate", {href: "/"});
  await settle();
  expect(location.pathname).toBe("/");
  expect(writes).toHaveLength(0);
  expect(window.onbeforeunload).toBeNull();
});

test("beforeunload warns only while edits are pending", () => {
  edit("draft");
  const unloading = () => browser.dispatchEvent(new browser.Event("beforeunload", {cancelable: true}));
  expect(unloading()).toBe(false);
  edit("original");
  expect(unloading()).toBe(true);
});

test("confirming deletion removes the open note from the explorer", async () => {
  let deleted = false;
  mockFetch(async (path, options) => {
    if (options?.method === "DELETE") {
      deleted = path === "/api/notes/A";
      return new Response(null, {status: 204});
    }
    return Response.json(deleted ? [] : [{title: "A", lastModified: 1}]);
  });
  eventBus.emit("note-list-changed");
  await settle();
  expect(document.querySelector("a[href=\"/note/A\"] .label")?.textContent).toBe("A");
  Array.from(document.querySelectorAll("button")).find(el => el.textContent.trim() === "Delete")?.click();
  resolveConfirm(true);
  await settle();
  expect(deleted).toBe(true);
  expect(document.querySelector("a[href=\"/note/A\"]")).toBeNull();
});

test("folder index stays virtual until edited and becomes a draft again when cleared", async () => {
  const calls: string[] = [];
  let exists = false;
  mockFetch(async (path,options) => {
    if (typeof path !== "string") throw new Error("Expected a URL string");
    if (path === "/api/query") return Response.json({groups: [], truncated: false});
    if (path.startsWith("/api/search")) {
      return Response.json([{title:"Books/Dune"}, ...(exists ? [{title:"Books/index"}] : [])]);
    }
    if (path === "/api/tags") return Response.json([]);
    if (options?.method === undefined) throw new Error(`Missing request options for ${path}`);
    calls.push(options.method + " " + path);
    if (options.method === "GET") return Response.json({}, {status:404});
    exists = options.method !== "DELETE";
    if (!exists) return new Response(null,{status:204});
    if (typeof options.body !== "string") throw new Error("Expected a JSON note body");
    return Response.json({title:"Books/index",content:(JSON.parse(options.body) as {content: string}).content,lastModified:1,revision:"abc"});
  });
  eventBus.emit("note-list-changed");
  await settle();
  const folder = () => document.querySelector("[aria-label=\"Books\"] + i");
  document.querySelector<HTMLElement>("[aria-label=\"Books\"]")?.parentElement?.click();
  await settle();
  expect(document.querySelector("textarea")?.value).toBe("");
  expect(folder()?.classList.contains("bi-folder")).toBe(true);
  expect(calls).toEqual(["GET /api/notes/Books%2Findex"]);
  edit("Introduction");
  await Bun.sleep(1100);
  expect(folder()?.classList.contains("bi-folder-fill")).toBe(true);
  edit("");
  await Bun.sleep(1100);
  expect(folder()?.classList.contains("bi-folder")).toBe(true);
  edit("New introduction");
  eventBus.emit("navigate", {href:"/"});
  await settle();
  expect(calls.slice(1)).toEqual(["POST /api/notes","DELETE /api/notes/Books%2Findex?revision=abc","POST /api/notes"]);
});

test("cheatsheet edits stay local and reset on reopening", async () => {
  const href = "/note/.meta/CHEATSHEET";
  eventBus.emit("navigate", {href});
  await settle();
  expect(textarea().readOnly).toBe(false);
  expect(document.querySelector<HTMLInputElement>(".title-input")?.readOnly).toBe(true);
  expect(document.querySelector(".remove")).toBeNull();
  edit("temporary");
  await Bun.sleep(1050);
  expect(textarea().value).toBe("temporary");
  expect(window.onbeforeunload).toBeNull();
  eventBus.emit("navigate", {href: "/note/.meta/docs/CONFIG"});
  await settle();
  expect(textarea().readOnly).toBe(true);
  eventBus.emit("navigate", {href});
  await settle();
  expect(textarea().value).toBe("original");
  expect(writes).toHaveLength(0);
});
