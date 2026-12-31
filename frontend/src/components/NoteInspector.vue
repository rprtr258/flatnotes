<script setup lang="ts">
import {computed, ref, watch} from "vue";
import {Note} from "../classes.js";
import {describeNote} from "../editor/outline.js";
import {eventBus} from "../eventBus.js";
import api from "../api.js";
import Icon from "../ui/Icon.vue";
import OutlineTree from "./OutlineTree.vue";
import PropertyTree from "./PropertyTree.vue";

const props = defineProps<{note: Note, content: string}>();
defineEmits<{jump: [line: number]}>();
const info = computed(() => describeNote(props.content));
function tagHref(tag: string) {
  return "/note/.meta/TAGS#" + encodeURIComponent(tag.trim().replace(/\s+/g, " ").toLowerCase());
}
const backlinks = ref<Note[]>([]);
const failed = ref(false);
type Links = {groups: {rows: {note:string}[]}[], truncated:boolean};
const truncated = ref(false);

watch(() => props.note.lastModified === null ? "" : props.note.title, async (title, _, onCleanup) => {
  const load = {stale: false};
  onCleanup(() => { load.stale = true; });
  backlinks.value = [];
  failed.value = false;
  truncated.value = false;
  if (title === "" || title.startsWith(".meta/")) return;
  try {
    const data = await api<Links>("/api/query", {body: {
      text: `from links where kind = "note" and target = current.title select note`,
      current: title,
    }});
    if (load.stale) return;
    const titles = new Set(data.groups.flatMap(group => group.rows.map(row => row.note)));
    titles.delete(title);
    backlinks.value = [...titles].sort().map(name => new Note(name));
    truncated.value = data.truncated;
  } catch {
    if (!load.stale) failed.value = true;
  }
}, {immediate:true});
</script>

<template>
  <aside class="inspector" aria-label="Note information">
    <details open>
      <summary>Properties</summary>
      <div class="property"><span>Modified</span>{{ note.lastModified === null ? 'Unsaved' : note.lastModifiedAsString }}</div>
      <div v-if="info.tags.length" class="property">
        <span>Tags</span>
        <div class="d-flex flex-wrap gap-1">
          <a v-for="tag in info.tags" :key="tag" class="tag" :href="tagHref(tag)"
            @click.prevent="eventBus.emit('navigate',{href:tagHref(tag),event:$event})">#{{ tag }}</a>
        </div>
      </div>
    </details>
    <details v-if="info.error || Object.keys(info.meta).length" open>
      <summary>Frontmatter</summary>
      <small v-if="info.error">{{ info.error }}</small>
      <PropertyTree v-else :value="info.meta" :depth="0" />
    </details>
    <details v-if="info.headings.length" open>
      <summary>Table of contents</summary>
      <OutlineTree :headings="info.headings" @jump="$emit('jump', $event)" />
    </details>
    <details v-if="failed || backlinks.length" open>
      <summary>Backlinks <small>{{ backlinks.length }}{{ truncated ? '+' : '' }}</small></summary>
      <small v-if="failed">Could not load backlinks</small>
      <a v-for="link in backlinks" :key="link.title" class="bttn" :href="link.href" :title="link.title"
        @click.prevent="eventBus.emit('navigate',{href:link.href,event:$event})">
        <Icon name="arrow-up-left" /> {{ link.name }}
      </a>
    </details>
  </aside>
</template>

<style scoped>
.inspector {
  width:294px; flex:none; overflow:auto; overflow-wrap:anywhere;
  border-left:1px solid var(--colour-border); padding:4px 18px 20px 15px;
  font-size:13px; background:var(--colour-background);
}
details { padding:7px 0; }
summary { font-weight:600; padding:2px 0 5px; }
summary::marker, small, .property > span { color:var(--colour-text-muted); font-weight:400; }
.property { display:grid; grid-template-columns:85px minmax(0,1fr); gap:5px; padding:4px 0; }
.property > span { font-size:12px; }
a { display:block; padding:4px; }
@media (max-width:1050px) { .inspector { width:252px; } }
@media (max-width:850px) {
  .inspector { position:fixed; inset:36px 0 0 auto; z-index:4; width:min(300px,90vw); }
}
</style>
