<script setup lang="ts">
/** Views of the workflow across all projects. */
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import HealthView from './HealthView.vue';
import StandupView from './StandupView.vue';
import WorkflowOverview from './WorkflowOverview.vue';
import WorkloadView from './WorkloadView.vue';
import type { Project } from '../composables/useBackend';
import { useQuery } from '../composables/useQuery';
import { useTranslation } from '../utils/i18n';

defineProps<{ projects: Project[] }>();

const VIEWS = ['overview', 'standup', 'workload', 'health'] as const;
const t = useTranslation();
const view = useQuery().choice('view', VIEWS, 'overview');
const components = {
  overview: WorkflowOverview, standup: StandupView, workload: WorkloadView, health: HealthView
};
</script>

<template>
  <div class="workflow-tab">
    <ButtonGroup
      v-model:value="view"
      class="switch"
      :options="VIEWS.map((value) => ({ value, label: t(`workbench.nav.${ value }`) }))"
      size="medium"
      data-testid="workbench-workflow-view"
    />
    <component
      :is="components[view]"
      :projects="projects"
    />
  </div>
</template>

<style lang="scss" scoped>
.workflow-tab {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.switch {
  align-self: flex-start;
}
</style>
