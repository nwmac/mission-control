<script setup lang="ts">
/** Settings: the development workflow. */
import { computed, onMounted, ref } from 'vue';
import { useShell } from '@shell/apis';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import WorkflowDialog from './WorkflowDialog.vue';
import { toBackendError, useBackend, Workflow } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { statusColors } from '../utils/workflow';

const t = useTranslation();
const shell = useShell();
const backend = useBackend();
const workflow = ref<Workflow | null>(null);
const error = ref('');
const colors = computed(() => statusColors(workflow.value?.statuses ?? []));

async function load() {
  try {
    workflow.value = await backend.getWorkflow();
  } catch (e) {
    error.value = toBackendError(e).message;
  }
}

async function edit() {
  error.value = '';
  try {
    // as it is now: someone else may have changed it
    const [current, projects] = await Promise.all([backend.getWorkflow(), backend.listProjects()]);

    workflow.value = current;
    shell.modal.open(WorkflowDialog, {
      props: {
        workflow: current,
        projects,
        onSaved:  (w: Workflow) => {
          workflow.value = w;
        },
      },
      width: '720px',
    });
  } catch (e) {
    error.value = toBackendError(e).message;
  }
}

onMounted(load);
</script>

<template>
  <section
    class="workflow-section"
    data-testid="workbench-workflow-section"
  >
    <header class="masthead">
      <div>
        <h2>{{ t('workbench.workflow.title') }}</h2>
        <p class="text-muted">
          {{ t('workbench.workflow.intro') }}
        </p>
      </div>
      <RcButton
        v-if="workflow"
        variant="secondary"
        data-testid="workbench-edit-workflow"
        @click="edit"
      >
        <i class="icon icon-edit" />
        {{ t('workbench.workflow.edit') }}
      </RcButton>
    </header>
    <Banner
      v-if="error"
      color="error"
      :label="error"
    />
    <ol v-if="workflow">
      <li
        v-for="s in workflow.statuses"
        :key="s.id"
        :style="{ '--status': colors[s.id] }"
      >
        <strong>{{ s.name }}</strong>
        <span class="text-muted text-small">{{ t(`workbench.workflow.kinds.${ s.kind }`) }}{{ s.limit ? ` · ${ t('workbench.workflow.atMost', { count: s.limit }) }` : '' }}</span>
      </li>
    </ol>
    <p
      v-if="workflow && !workflow.generation"
      class="text-muted text-small"
    >
      {{ t('workbench.workflow.isDefault') }}
    </p>
  </section>
</template>

<style lang="scss" scoped>
.workflow-section {
  display: flex;
  flex-direction: column;
  gap: 16px;

  p {
    margin: 0;
  }
}

.masthead {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 16px;

  h2 {
    margin: 0 0 4px;
  }
}

ol {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

li {
  display: flex;
  flex-direction: column;
  padding: 10px 12px;
  background: var(--sortable-table-header-bg);
  border-radius: var(--border-radius);
  border-top: 3px solid var(--status);
}
</style>
