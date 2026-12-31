<script setup lang="ts">
import {toasts, removeToast} from "../composables/useToast.js";
</script>

<template>
  <Teleport to="body">
    <div class="fn-toast-host">
      <div
        v-for="t in toasts"
        :key="t.id"
        class="fn-toast"
        :class="`fn-toast-${t.variant}`"
        @click="removeToast(t.id)"
      >
        {{ t.message }}
        <button v-if="t.undo" class="bttn" @click="t.undo()">Undo</button>
      </div>
    </div>
  </Teleport>
</template>

<style lang="scss" scoped>
@use "../colours";

.fn-toast-host {
  position: fixed;
  bottom: 1rem;
  right: 1rem;
  z-index: 1100;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  align-items: flex-end;
}

.fn-toast {
  min-width: 200px;
  max-width: 350px;
  padding: 0.75rem 1rem;
  border-radius: 0.25rem;
  background:var(--colour-background-elevated);
  border:1px solid var(--colour-border);
  color:var(--colour-text);
  cursor:pointer;
  box-shadow:0 6px 24px #0003;
  text-align:center;
  button { color:var(--colour-brand); margin-left:12px; }
}
.fn-toast-danger { color:var(--colour-danger); }
</style>
