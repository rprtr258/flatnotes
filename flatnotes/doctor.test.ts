import {expect, test} from "bun:test";
import {createApp} from "vue";
import NoteViewerEditor from "./src/components/NoteViewerEditor.vue";
import {mockFetch} from "./vue-test-setup.js";

test("Doctor requests a fresh report on open and refresh without mounting an editor", async () => {
  const root = document.createElement("div");
  const originalFetch = globalThis.fetch;
  const calls: string[] = [];
  mockFetch(async path => {
    if (typeof path !== "string") throw new Error("Expected a URL string");
    calls.push(path);
    const finding = {severity:"error", rule:"invalid-query", path:"Books/A B.md", line:4, message:"Unknown field"};
    return Response.json({diagnostics: calls.length === 1 ? [finding, {...finding,line:2}] : [], externalAllowed:false, incomplete:calls.length === 2});
  });
  const app = createApp(NoteViewerEditor, {titleToLoad:".meta/DOCTOR"});
  try {
    app.mount(root);
    await Bun.sleep(0);
    expect(root.querySelector("textarea")).toBeNull();
    expect(root.querySelector("select, input")).toBeNull();
    expect(root.querySelectorAll("h1").length).toBe(1);
    const headings = root.querySelectorAll("article h2");
    expect(headings).toHaveLength(1);
    expect(root.querySelectorAll("article li").length).toBe(2);
    expect(root.querySelector("nav ul ul a")?.getAttribute("href")).toBe("#"+encodeURIComponent(headings[0].id));
    expect(root.querySelector("article li:last-child a")?.getAttribute("href")).toBe("/note/Books/A%20B?line=4");
    expect(root.textContent).toContain("Unknown field");
    const buttons = root.querySelectorAll("button");
    expect(buttons).toHaveLength(1);
    buttons[0].click();
    await Bun.sleep(0);
    expect(root.textContent).toContain("Incomplete scan");
    expect(root.textContent).not.toContain("Unknown field");
    expect(calls).toEqual(["/api/doctor", "/api/doctor"]);
  } finally {
    app.unmount();
    globalThis.fetch = originalFetch;
  }
});
