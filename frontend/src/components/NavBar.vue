<script setup lang="ts">
import {computed,ref,watch} from "vue";
import {Note} from "../classes.js";
import {basePaths} from "../constants.js";
import {eventBus} from "../eventBus.js";
import Icon from "../ui/Icon.vue";

const props = defineProps<{
  title: string | null,
  page: string,
  explorerVisible: boolean,
  inspectorVisible: boolean,
  darkTheme: boolean,
}>();
defineEmits<{toggleExplorer: [], toggleInspector: [], toggleTheme: []}>();

const crumbs = computed(() => {
  const parts = props.title?.split("/") ?? [];
  if (parts.length === 0) return props.page !== "" ? [{name: props.page, href: ""}] : [];
  return parts.map((name, i) => {
    const path = parts.slice(0, i+1).join("/");
    const href = i === parts.length - 1 ? new Note(path).href
      : path === ".meta" ? new Note(".meta/docs/index").href : new Note(path + "/index").href;
    return {name, href};
  });
});

const trail = ref<HTMLElement | null>(null);
watch(crumbs, () => {
  if (trail.value !== null) trail.value.scrollLeft = trail.value.scrollWidth;
}, {flush:"post"});

const createHref = computed(() => {
  const title = props.title ?? "";
  const folder = title.slice(0, title.lastIndexOf("/") + 1);
  return folder !== "" && !folder.startsWith(".meta/") ? basePaths.new + "?folder=" + encodeURIComponent(folder) : basePaths.new;
});

function navigate(href: string, event: Event) {
  eventBus.emit("navigate", {href, event});
}
</script>

<template>
  <header>
    <button class="bttn" aria-controls="explorer" :aria-expanded="explorerVisible"
      aria-label="Toggle file explorer" title="Toggle file explorer" @click="$emit('toggleExplorer')">
      <Icon name="layout-sidebar" />
    </button>
    <nav ref="trail" aria-label="Breadcrumb">
      <a class="bttn" href="/" @click.prevent="navigate('/', $event)">Notes</a>
      <template v-for="(crumb, i) in crumbs" :key="i">
        <Icon name="chevron-right" />
        <a v-if="crumb.href" class="bttn" :href="crumb.href" @click.prevent="navigate(crumb.href, $event)">{{ crumb.name }}</a>
        <span v-else>{{ crumb.name }}</span>
      </template>
    </nav>
    <slot />
    <a class="bttn create" :href="createHref" aria-label="New note" title="New note" @click.prevent="navigate(createHref, $event)">
      <Icon name="plus-lg" /><span class="d-none d-md-inline">New note</span>
    </a>
    <button id="theme-button" class="bttn" title="Toggle theme" aria-label="Toggle theme" @click="$emit('toggleTheme')">
      <Icon :name="darkTheme ? 'sun' : 'moon'" />
    </button>
    <button v-if="page === 'New note' || (title && title !== '.meta/DOCTOR')" class="bttn inspector-toggle"
      aria-label="Toggle note information" title="Toggle note information" :aria-expanded="inspectorVisible"
      @click="$emit('toggleInspector')">
      <Icon name="layout-sidebar-reverse" />
    </button>
  </header>
</template>

<style scoped>
header, nav, .bttn { display:flex; align-items:center; gap:4px; white-space:nowrap; }
header {
  height:36px; flex:none; border-bottom:1px solid var(--colour-border); padding:0 10px; font-size:12.5px;
}
nav { min-width:0; overflow-x:auto; scrollbar-width:none; margin-right:auto; color:var(--colour-text-muted); gap:1px; }
nav > :last-child { color:var(--colour-text); }
nav .bi { font-size:10px; }
.bttn { padding:4px 7px; }
nav .bttn { padding:3px 4px; }
.create { color:white; background:var(--colour-action); }
.create:hover { filter:brightness(1.13); }
.inspector-toggle { margin-left:5px; border-left:1px solid var(--colour-border); border-radius:0; padding-left:11px; }
@media (max-width:767px) {
  header { padding:0 4px; gap:1px; }
}
</style>
