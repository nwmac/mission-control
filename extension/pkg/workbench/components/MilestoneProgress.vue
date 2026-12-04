<script setup lang="ts">
import { computed } from 'vue';
import { Milestone } from '../composables/useBackend';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { percentDone } from '../utils/schedule';

const props = defineProps<{ milestone: Milestone }>();
const t = useTranslation();
const total = computed(() => props.milestone.openIssues + props.milestone.closedIssues);
const percent = computed(() => percentDone(props.milestone));
</script>

<template>
  <div class="milestone">
    <a
      class="name"
      :href="milestone.htmlUrl"
      target="_blank"
      rel="noopener noreferrer"
      :title="milestone.title"
      :aria-label="t('workbench.releases.openOnGitHub', { name: milestone.title })"
    >{{ milestone.title }}</a>
    <div
      class="bar"
      role="progressbar"
      :aria-label="milestone.title"
      :aria-valuenow="percent"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <div :style="{ width: `${ percent }%` }" />
    </div>
    <span class="percent">{{ total ? `${ percent }%` : '' }}</span>
    <span class="text-muted meta">{{ total ? t('workbench.releases.open', { count: milestone.openIssues }) : t('workbench.releases.noIssues') }}</span>
    <span class="end">
      <slot><span class="text-muted">{{ calendarDate(milestone.dueOn) }}</span></slot>
    </span>
  </div>
</template>

<style lang="scss" scoped>
.milestone {
  display: grid;
  grid-template-columns: minmax(80px, 130px) minmax(60px, 1fr) 44px 120px minmax(84px, auto);
  align-items: center;
  gap: 16px;
  min-height: 44px;
}

.name {
  overflow: hidden;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bar {
  height: 8px;
  overflow: hidden;
  background: var(--border);
  border-radius: 4px;

  div {
    height: 100%;
    background: var(--success);
    border-radius: 4px;
  }
}

.percent,
.end {
  text-align: right;
}

.meta {
  white-space: nowrap;
}
</style>
