<script setup lang="ts">
import {computed} from "vue";
const props = defineProps<{value: object, depth: number}>();
const entries = computed(() => Object.entries(props.value) as [string, unknown][]);
</script>

<template>
  <div class="properties">
    <template v-for="[key, item] in entries" :key="key">
      <details v-if="item !== null && typeof item === 'object'" :open="depth === 0 && !Array.isArray(item)">
        <summary>{{ key }} <small>{{ Array.isArray(item) ? '[' + item.length + ']' : '{' + Object.keys(item).length + '}' }}</small></summary>
        <PropertyTree v-if="depth < 12" :value="item" :depth="depth+1" />
        <small v-else>See source for more levels</small>
      </details>
      <div v-else class="pair">
        <small>{{ key }}</small>
        <a v-if="typeof item === 'string' && /^https?:\/\//i.test(item)" :href="item" target="_blank" rel="noopener noreferrer">{{ item }} ↗</a>
        <span v-else :class="{number: typeof item === 'number'}">{{ String(item) }}</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.properties { font-size:13px; overflow-wrap:anywhere; }
.properties .properties { padding-left:14px; }
summary { font:13px/1.9 monospace; }
summary::marker, small { color:var(--colour-text-muted); }
.pair { display:grid; grid-template-columns: minmax(0, 40%) minmax(0, 1fr); gap:6px; padding:4px 0; }
small { font:12px/1.6 monospace; }
a { color:var(--colour-brand); text-decoration:none; }
.number { color:var(--colour-brand); }
</style>
