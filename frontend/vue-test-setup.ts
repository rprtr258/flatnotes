import {Window} from "happy-dom";
import {compileScript, parse} from "vue/compiler-sfc";

// Vue captures document at import time, so Bun preloads this setup before tests.
export const browser = new Window({url: "http://localhost/note/A"});
// Match the standards mode of frontend/index.html for KaTeX.
Object.defineProperty(browser.document, "compatMode", {value: "CSS1Compat"});
for (const key of ["window", "document", "history", "location", "localStorage", "sessionStorage", "HTMLElement", "Element", "SVGElement", "Document", "ShadowRoot", "navigator"] as const) {
  Object.defineProperty(globalThis, key, {value: browser[key], configurable: true});
}

export function mockFetch(handler: (...args: Parameters<typeof fetch>) => Promise<Response>) {
  globalThis.fetch = Object.assign(handler, {preconnect: fetch.preconnect});
}

Bun.plugin({
  name: "vue-test",
  setup(build) {
    build.onLoad({filter: /\.vue$/}, async ({path}) => {
      if (path.endsWith("/MarkdownEditor.vue")) {
        return {loader: "js", contents: `
          import {h} from "vue";
          export default {
            props: ["initialValue", "readOnly"], emits: ["change"],
            methods: { getContent() { return this.$el.value } },
            mounted() { this.$el.value = this.initialValue },
            watch: { initialValue(next) { this.$el.value = next } },
            render() { return h("textarea", { readonly: this.readOnly, onInput: () => this.$emit("change") }) }
          }`};
      }
      if (!/\/(App|NavBar|Doctor|NoteInspector|TreeExplorer|NoteViewerEditor|SearchResults|RecentlyModified|LoadingIndicator|Icon|Modal)\.vue$/.test(path)) {
        return {loader: "js", contents: "export default { render: () => null }"};
      }
      const {descriptor} = parse(await Bun.file(path).text(), {filename: path});
      return {loader: "ts", contents: compileScript(descriptor, {id: path, inlineTemplate: true}).content};
    });
  },
});
