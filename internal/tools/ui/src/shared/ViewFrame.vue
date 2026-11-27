<script setup>
// a view's states around its content: waiting for the tool's result, or what went wrong instead
import { OcSpinner } from "@opencloud-eu/design-system/components";

defineProps({
  ready: { type: Boolean, required: true },
  error: { type: String, default: "" },
  waiting: { type: String, required: true },
});
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <slot v-else-if="ready" />
  <p v-else class="waiting"><OcSpinner :aria-label="waiting" size="small" /> {{ waiting }}</p>
</template>

<style scoped>
.waiting,
.error {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.75rem 1rem;
  border-radius: 0.5rem;
}

.waiting {
  color: var(--oc-role-on-surface-variant);
}

.error {
  color: var(--oc-role-on-error-container);
  background: var(--oc-role-error-container);
}
</style>
