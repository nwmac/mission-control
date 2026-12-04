<script setup lang="ts">
/** How many issues have which status, as one bar. */
import { computed } from 'vue';
import type { WorkflowStatus } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { statusColors } from '../utils/workflow';

const props = defineProps<{
  statuses: WorkflowStatus[];
  counts: Record<string, number>;
  /** Days that finished work is counted for: named in the legend */
  doneDays?: number;
  legend?: boolean;
}>();

const t = useTranslation();
const parts = computed(() => {
  const colors = statusColors(props.statuses);

  return props.statuses.map((s) => ({
    ...s, count: props.counts[s.id] ?? 0, color: colors[s.id]
  }));
});
const summary = computed(() => parts.value.map((p) => `${ p.name }: ${ num(p.count) }`).join(', '));
</script>

<template>
  <div class="workflow-bar">
    <div
      class="bar"
      role="img"
      :aria-label="summary"
    >
      <span
        v-for="p in parts.filter((x) => x.count)"
        :key="p.id"
        :style="{ flexGrow: p.count, background: p.color }"
        :title="`${ p.name }: ${ num(p.count) }`"
      />
    </div>
    <ul v-if="legend">
      <li
        v-for="p in parts"
        :key="p.id"
      >
        <i
          class="dot"
          :style="{ background: p.color }"
        />{{ p.name }} <strong>{{ num(p.count) }}</strong>
        <span
          v-if="p.kind === 'done' && doneDays"
          class="text-muted text-small"
        >{{ t('workbench.flow.lastDays', { count: doneDays }) }}</span>
      </li>
    </ul>
  </div>
</template>

<style lang="scss" scoped>
.bar {
  display: flex;
  gap: 2px;
  height: 16px;
  overflow: hidden;
  background: var(--body-bg);
  border-radius: 4px;

  span {
    flex-basis: 0;
    min-width: 4px;
  }

  &:empty {
    background: var(--border);
  }
}

ul {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 24px;
  margin: 12px 0 0;
  padding: 0;
  list-style: none;
}

.dot {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-right: 6px;
  border-radius: 50%;
}
</style>
