<script setup lang="ts">
defineProps<{file?: boolean}>();
</script>
<template>
  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path v-if="file" d="M5 10V4a2 2 0 0 1 2-2h7l6 6v12a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-1M14 2v6h6M2 14h11m-4-4 4 4-4 4" />
    <g v-else>
      <path d="M3 4h17M3 9h8M3 14h5M3 19h5" />
      <circle cx="15.5" cy="14" r="4.5" />
      <path d="m19 17.5 4 4" />
    </g>
  </svg>
</template>
