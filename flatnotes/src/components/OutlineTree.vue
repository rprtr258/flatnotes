<script setup lang="ts">
import {ref} from "vue";
import {Heading} from "../editor/outline.js";
import Icon from "../ui/Icon.vue";

defineProps<{headings: Heading[]}>();
defineEmits<{jump: [line: number]}>();
const collapsed = ref(new Set<number>());
function toggle(line: number) {
  if (collapsed.value.has(line)) collapsed.value.delete(line);
  else collapsed.value.add(line);
}
</script>

<template>
  <div class="outline">
    <template v-for="heading in headings" :key="heading.line">
      <div class="entry">
        <button v-if="heading.children.length" class="bttn arrow" :aria-expanded="!collapsed.has(heading.line)"
          :aria-label="'Toggle ' + heading.text" @click="toggle(heading.line)">
          <Icon :name="collapsed.has(heading.line) ? 'chevron-right' : 'chevron-down'" />
        </button>
        <span v-else class="arrow">•</span>
        <button class="bttn jump" @click="$emit('jump',heading.line)">{{ heading.text }}</button>
      </div>
      <OutlineTree v-if="heading.children.length" v-show="!collapsed.has(heading.line)"
        :headings="heading.children" @jump="$emit('jump',$event)" />
    </template>
  </div>
</template>

<style scoped>
.outline .outline { margin-left:14px; }
.entry { display:flex; align-items:flex-start; }
.arrow { width:20px; flex:none; text-align:center; font-size:11px; color:var(--colour-text-muted); padding:4px 0; }
.jump { flex:1; text-align:left; overflow-wrap:anywhere; padding:3px 4px; min-width:0; }
</style>
