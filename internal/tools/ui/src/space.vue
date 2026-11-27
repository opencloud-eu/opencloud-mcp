<script setup>
// a space from the structuredContent of get_space, laid out like a space's header and details in
// OpenCloud's web UI
import { OcButton, OcCard, OcProgress, OcTag } from "@opencloud-eu/design-system/components";
import { computed } from "vue";
import ViewFrame from "./shared/ViewFrame.vue";
import { useView } from "./shared/view.js";

const { app, result: space, error } = useView("space");

// in OpenCloud's units, which count in thousands
const bytes = (n) => {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000;
    i++;
  }
  return `${i === 0 ? n : Number(n.toFixed(1))} ${units[i]}`;
};

const kind = computed(() => {
  const t = space.value.type;
  return t ? t[0].toUpperCase() + t.slice(1) : "";
});

const share = computed(() => {
  const q = space.value.quota;
  return q.total > 0 ? Math.min(1, q.used / q.total) : 0;
});

const usage = computed(() => {
  const q = space.value.quota;
  return q.total > 0
    ? `${bytes(q.used)} of ${bytes(q.total)} used (${Math.round(share.value * 100)}%)`
    : `${bytes(q.used)} used, no limit`;
});

// a space nine tenths full is about to refuse uploads
const fill = computed(() => (share.value >= 0.9 ? "var(--oc-role-error)" : undefined));

const details = computed(() =>
  [
    ["Readme", space.value.readme],
    ["Image", space.value.image],
  ].filter(([, path]) => path),
);

const open = () => app.openLink({ url: space.value.link });
</script>

<template>
  <ViewFrame :ready="!!space" :error="error" waiting="Waiting for the space...">
    <OcCard>
      <template #header>
        <div class="head">
          <div class="image" aria-hidden="true"><span v-for="i in 4" :key="i" /></div>
          <div class="title">
            <h2>{{ space.name }}</h2>
            <p v-if="space.description">{{ space.description }}</p>
          </div>
          <OcTag v-if="kind" size="small" rounded>{{ kind }}</OcTag>
        </div>
      </template>

      <p v-if="space.disabled" class="disabled" role="status">
        Disabled: its members have no access until it is restored.
      </p>

      <dl>
        <template v-if="space.quota">
          <dt>Quota</dt>
          <dd>
            <OcProgress :value="share" :max="1" size="small" :color="fill" />
            {{ usage }}
          </dd>
        </template>
        <template v-for="[term, path] in details" :key="term">
          <dt>{{ term }}</dt>
          <dd class="path">{{ path }}</dd>
        </template>
      </dl>

      <template v-if="space.link" #footer>
        <div class="actions">
          <OcButton appearance="filled" @click="open">Open in OpenCloud</OcButton>
        </div>
      </template>
    </OcCard>
  </ViewFrame>
</template>

<style scoped>
/* everything leans to the top and the outer edges */
.head {
  display: flex;
  width: 100%;
  align-items: flex-start;
  gap: 1rem;
}

/* OpenCloud's picture of a space without an image of its own: four tiles on a soft gradient */
.image {
  display: grid;
  flex: none;
  grid-template-columns: repeat(2, 1.25rem);
  gap: 0.25rem;
  place-content: center;
  width: 6rem;
  height: 4rem;
  border-radius: 0.5rem;
  background: linear-gradient(135deg, var(--oc-role-surface-container-lowest), var(--oc-role-tertiary-container));
}

.image span {
  height: 1.25rem;
  border-radius: 0.25rem;
  background: color-mix(in srgb, var(--oc-role-primary) 55%, var(--oc-role-tertiary));
}

.image span:nth-child(2),
.image span:nth-child(4) {
  background: color-mix(in srgb, var(--oc-role-primary) 80%, var(--oc-role-tertiary));
}

.image span:nth-child(3) {
  background: color-mix(in srgb, var(--oc-role-primary) 30%, var(--oc-role-tertiary));
}

.title {
  flex: 1;
  min-width: 0;
}

.title h2 {
  margin: 0;
  font-size: 1.25rem;
  font-weight: 600;
}

.title p {
  margin: 0.25rem 0 0;
  color: var(--oc-role-on-surface-variant);
}

.disabled {
  margin: 0 0 1rem;
  padding: 0.5rem 0.75rem;
  border-radius: 0.5rem;
  color: var(--oc-role-on-error-container);
  background: var(--oc-role-error-container);
}

dl {
  display: grid;
  gap: 0.75rem;
  margin: 0;
}

dt {
  font-size: 0.75rem;
  color: var(--oc-role-on-surface-variant);
}

dd {
  display: grid;
  gap: 0.25rem;
  margin: -0.5rem 0 0;
  font-weight: 600;
}

.path {
  font-family: ui-monospace, monospace;
  font-weight: 400;
}

.actions {
  display: flex;
  width: 100%;
  justify-content: flex-end;
}
</style>
