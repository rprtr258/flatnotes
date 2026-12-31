<script setup lang="ts">
defineProps<{count?: number}>();
</script>
<template>
  <footer>
    <span><kbd>↑</kbd><kbd>↓</kbd> Navigate</span>
    <span><kbd>Enter</kbd> Open</span>
    <span><kbd>Esc</kbd> Close</span>
    <span class="ms-auto" aria-live="polite">{{ count == null ? "" : count + (count === 1 ? " result" : " results") }}</span>
    <slot />
  </footer>
</template>
<style scoped>
footer, span { display:flex; align-items:center; gap:4px; }
footer {
  padding:10px 14px; gap:13px; flex-wrap:wrap; border-top:1px solid var(--colour-border);
  color:var(--colour-text-muted); font-size:12px; background:var(--colour-background-tint);
}
kbd {
  color:var(--colour-text); font:500 12px/19px system-ui; padding:0 6px; min-width:23px;
  text-align:center; border-bottom-width:2px; background:color-mix(in srgb,var(--colour-text) 12%,var(--colour-background));
}
</style>
