<script setup lang="ts">
import {ref, onMounted, onBeforeUnmount, watch} from "vue";
import {EditorState, Compartment} from "@codemirror/state";
import {
  EditorView,
  keymap,
  highlightSpecialChars,
  drawSelection,
  highlightActiveLine,
  lineNumbers,
} from "@codemirror/view";
import {autocompletion} from "@codemirror/autocomplete";
import {setDiagnostics} from "@codemirror/lint";
import {cheatsheetTitle} from "../systemNotes.js";
import {history, defaultKeymap, historyKeymap, toggleComment} from "@codemirror/commands";
import {searchKeymap} from "@codemirror/search";
import {
  ensureSyntaxTree,
  syntaxHighlighting,
  HighlightStyle,
} from "@codemirror/language";
import {tags} from "@lezer/highlight";
import {markdown, markdownLanguage} from "@codemirror/lang-markdown";
import {languages} from "@codemirror/language-data";
import {GFM} from "@lezer/markdown";
import {mathMarkdown} from "./plugins/math.js";
import "katex/dist/katex.min.css";
import {configuration, Issue} from "../config.js";
import {configCompletions} from "./plugins/config.js";
import {noteTitleFacet} from "./plugins/link.js";
import {configSources} from "./plugins/configSources.js";
import {frontmatter} from "./plugins/frontmatter.js";
import {cleanPlugins} from "./clean.js";
import api from "../api.js";
import {toast} from "../composables/useToast.js";
import "./editor.scss";

const props = defineProps<{
  initialValue?: string,
  readOnly?: boolean,
  configMode?: boolean,
  issues?: Issue[],
  noteTitle?: string,
}>();

const emit = defineEmits<{ change: [], upload: [] }>();

// Theme-aware syntax highlighting. Colours are CSS variables, so the same
// style keeps contrast on both light and dark themes (the built-in
// defaultHighlightStyle is light-only and goes near-invisible on dark).
const highlightStyle = HighlightStyle.define([
  {tag: tags.link, color: "var(--colour-brand)", textDecoration: "underline"},
  {tag: tags.heading, fontWeight: "bold"},
  {tag: tags.strong, fontWeight: "bold"},
  {tag: tags.emphasis, fontStyle: "italic"},
  {tag: tags.strikethrough, textDecoration: "line-through"},
  {tag: tags.keyword, color: "var(--colour-brand)"},
  {tag: [tags.url, tags.contentSeparator, tags.labelName], color: "var(--colour-brand)"},
  {tag: [tags.atom, tags.bool, tags.literal, tags.number], color: "var(--colour-code-literal)"},
  {tag: [tags.string, tags.inserted], color: "var(--colour-code-string)"},
  {tag: [tags.regexp, tags.escape, tags.special(tags.string), tags.deleted], color: "var(--colour-danger)"},
  {tag: [tags.function(tags.variableName), tags.function(tags.propertyName), tags.propertyName], color: "var(--colour-code-name)"},
  {tag: [tags.typeName, tags.namespace, tags.className, tags.macroName, tags.tagName], color: "var(--colour-code-type)"},
  {tag: tags.comment, color: "var(--colour-text-muted)"},
  {tag: tags.meta, color: "var(--colour-text)"},
  {tag: tags.invalid, color: "#f00"},
]);

const hostEl = ref<HTMLElement | null>(null);
let view: EditorView | null = null;

// Reconfigured when the note title changes so the image plugin can resolve
// relative image paths against the (possibly renamed) note's directory.
const titleCompartment = new Compartment();
const configCompartment = new Compartment();
const numbersCompartment = new Compartment();

function jumpToLine(n: number) {
  if (view === null || !Number.isSafeInteger(n) || n < 1 || n > view.state.doc.lines) return;
  const {from, to} = view.state.doc.line(n);
  view.dispatch({selection: {anchor:from, head:to}, effects:EditorView.scrollIntoView(from,{y:"center"})});
}

function jumpToLocation() {
  const line = new URLSearchParams(location.search).get("line") ?? location.hash.match(/^#L(\d+)$/)?.[1];
  if (line !== undefined && line !== "") {
    jumpToLine(Number(line));
    return;
  }
  if (view === null || location.hash === "") return;
  const slug = (text: string) => text.toLowerCase().replace(/\s/g, "-").replace(/[^\p{L}\p{N}_-]/gu, "");
  let target: string;
  try {
    const fragment = decodeURIComponent(location.hash.slice(1));
    if (props.noteTitle === ".meta/TAGS") {
      const doc = view.state.doc;
      for (let i = 1; i <= doc.lines; i++) {
        if (doc.line(i).text === "# " + fragment) {
          jumpToLine(i);
          return;
        }
      }
    }
    target = slug(fragment);
  } catch {
    return;
  }
  const doc = view.state.doc;
  let heading = 0;
  ensureSyntaxTree(view.state, doc.length, 100)?.iterate({enter(node) {
    if (heading !== 0 || !/^(ATX|Setext)Heading/.test(node.name)) return;
    const source = doc.lineAt(node.from);
    if (slug(source.text.replace(/^#{1,6}\s+/, "").replace(/\s+#+$/, "")) === target) heading = source.number;
  }});
  if (heading !== 0) jumpToLine(heading);
}

function showIssues() {
  if (view === null || (!props.configMode && props.issues === undefined)) return;
  const state = view.state;
  view.dispatch(setDiagnostics(state, (props.issues ?? []).map(issue => {
    const line = state.doc.line(Math.min(state.doc.lines, Math.max(issue.line, 1)));
    const from = Math.min(line.to, line.from + Math.max(0,issue.column-1));
    return {from, to:line.to, severity:"error", message:issue.message};
  })));
}
watch(() => props.issues, showIssues);
watch(() => props.configMode, active => {
  view?.dispatch({effects:configCompartment.reconfigure(active ? configCompletions : [])});
});
watch(() => configuration.value?.settings.editor.lineNumbers, active => {
  view?.dispatch({effects:numbersCompartment.reconfigure(active === true ? lineNumbers() : [])});
});

const pending = new Set<{ pos: number, done: Promise<void> }>();

async function upload(file: File): Promise<string> {
  try {
    const asset = await api<{ url: string, image: boolean }>("/api/assets", {
      params: {name: file.name}, body: file,
    });
    const label = file.name.replace(/[\r\n]/g, " ").replace(/[\\[\]`*_<>]/g, "\\$&");
    return `${asset.image ? "!" : ""}[${label}](${asset.url})`;
  } catch {
    toast(`Could not upload ${file.name}.`, {variant: "danger"});
    return "";
  }
}

const dropCursorStyle = ref<{ left: string, top: string, height: string } | null>(null);

function handleDrag(event: DragEvent) {
  if (event.type === "dragleave") {
    const page = event.currentTarget as HTMLElement;
    if (!(event.relatedTarget instanceof Node && page.contains(event.relatedTarget))) {
      dropCursorStyle.value = null;
    }
    return;
  }
  if (view === null || props.readOnly || event.dataTransfer?.types.includes("Files") !== true) return;
  event.preventDefault();
  event.stopPropagation();
  if (props.noteTitle === cheatsheetTitle) return;
  event.dataTransfer.dropEffect = "copy";


  const editor = view;
  const pos = editor.posAtCoords({x: event.clientX, y: event.clientY}, false);
  if (event.type === "dragover") {
    const rect = editor.coordsAtPos(pos);
    dropCursorStyle.value = rect === null ? null : {
      left: `${rect.left}px`,
      top: `${rect.top}px`,
      height: `${rect.bottom - rect.top}px`,
    };
    return;
  }

  dropCursorStyle.value = null;
  const drop = {pos, done: Promise.resolve()};
  pending.add(drop);
  emit("upload");
  editor.focus();
  drop.done = Promise.all(Array.from(event.dataTransfer.files, upload))
    .then(links => {
      const insert = links.filter(Boolean).join("\n");
      if (view === editor && insert !== "") {
        editor.dispatch({changes: {from: drop.pos, insert}, userEvent: "input.drop"});
      }
    })
    .finally(() => { pending.delete(drop); });
}

async function finishUploads() {
  while (pending.size > 0) await Promise.all(Array.from(pending, drop => drop.done));
}

onMounted(() => {
  if (hostEl.value === null) return;
  view = new EditorView({
    state: EditorState.create({
      doc: props.initialValue ?? "",
      selection: {anchor:frontmatter((props.initialValue ?? "").replaceAll("\r\n","\n"))?.body ?? 0},
      extensions: [
        EditorState.readOnly.of(!!props.readOnly),
        EditorView.editable.of(!props.readOnly),
        titleCompartment.of(noteTitleFacet.of(props.noteTitle ?? "")),
        props.readOnly ? [] : autocompletion(),
        props.readOnly && props.noteTitle === ".meta/CONFIG.resolved" ? configSources : [],
        configCompartment.of(props.configMode ? configCompletions : []),
        numbersCompartment.of(configuration.value?.settings.editor.lineNumbers === true ? lineNumbers() : []),
        EditorView.lineWrapping,
        highlightSpecialChars(),
        drawSelection(),
        highlightActiveLine(),
        history(),
        keymap.of([{key:"Alt-/", run:toggleComment}, ...defaultKeymap, ...historyKeymap, ...searchKeymap]),
        markdown({
          base: markdownLanguage,
          codeLanguages: languages,
          addKeymap: true,
          extensions: [GFM, mathMarkdown],
        }),
        syntaxHighlighting(highlightStyle),
        ...cleanPlugins(),
        EditorView.updateListener.of((tr) => {
          if (!tr.docChanged) return;
          for (const drop of pending) drop.pos = tr.changes.mapPos(drop.pos);
          emit("change");
        }),
      ],
    }),
    parent: hostEl.value,
  });
  if (!props.readOnly) view.focus();
  showIssues();
  jumpToLocation();
});

onBeforeUnmount(() => {
  view?.destroy();
  view = null;
});

watch(
  () => props.initialValue,
  (incoming) => {
    if (view === null || incoming === undefined) return;
    const current = view.state.doc.toString();
    if (incoming === current) return;
    view.dispatch({
      changes: {from: 0, to: current.length, insert: incoming},
    });
  },
);

watch(
  () => props.noteTitle,
  (title) => {
    if (view === null) return;
    view.dispatch({
      effects: titleCompartment.reconfigure(noteTitleFacet.of(title ?? "")),
    });
  },
);

function getContent(): string {
  return view?.state.doc.toString() ?? "";
}

defineExpose({getContent, focus: () => view?.focus(), jumpToLine, jumpToLocation, handleDrag, finishUploads, get uploading() { return pending.size > 0; }});
</script>

<template>
  <div ref="hostEl" class="cm-host"></div>
  <Teleport to="body">
    <span v-if="dropCursorStyle" class="file-drop-cursor" :style="dropCursorStyle" aria-hidden="true"></span>
  </Teleport>
</template>
