<script setup lang="ts">
/** Edits the statuses of the development workflow. Opened through the shell modal API. */
import { computed, ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { LabeledInput } from '@components/Form/LabeledInput';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import LabeledSelect from '@shell/components/form/LabeledSelect.vue';
import {
  Project, toBackendError, useBackend, Workflow, WorkflowStatus
} from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import {
  KINDS, MAX_LIMIT, MAX_STATUSES, statusColors, statusId, workflowProblem
} from '../utils/workflow';

defineOptions({ inheritAttrs: false });

const props = defineProps<{ workflow: Workflow; projects: Project[]; onSaved:(w: Workflow) => void }>();
const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const backend = useBackend();

interface Row extends WorkflowStatus { key: number; isNew?: boolean }
let next = 0;
const toRow = (s: WorkflowStatus): Row => ({ ...s, key: next++ });

const rows = ref<Row[]>(props.workflow.statuses.map(toRow));
const error = ref('');
const kinds = computed(() => KINDS.map((value) => ({ value, label: t(`workbench.workflow.kinds.${ value }`) })));
const colors = computed(() => statusColors(rows.value.map((r) => ({ ...r, id: String(r.key) }))));
const problem = computed(() => workflowProblem(rows.value));

// Projects whose board is mapped to a status that is about to go
const affected = computed(() => {
  const kept = new Set(rows.value.filter((r) => !r.isNew).map((r) => r.id));

  return props.workflow.statuses.filter((s) => !kept.has(s.id)).map((s) => ({
    name:     s.name,
    projects: props.projects.filter((p) => {
      const w = p.workflow;

      return w && (w.noStatus === s.id || w.notOnBoard === s.id || w.statuses?.some((x) => x.status === s.id));
    }).map((p) => p.name),
  })).filter((x) => x.projects.length);
});

function move(i: number, by: number) {
  const [r] = rows.value.splice(i, 1);

  rows.value.splice(i + by, 0, r);
}

function setLimit(r: Row, v: unknown) {
  const n = parseInt(String(v), 10);

  r.limit = n > 0 ? Math.min(n, MAX_LIMIT) : undefined;
}

function add() {
  const firstDone = rows.value.findIndex((r) => r.kind === 'done');

  rows.value.splice(firstDone < 0 ? rows.value.length : firstDone, 0, {
    id: '', name: '', kind: 'active', key: next++, isNew: true
  });
}

async function save(done: (ok: boolean) => void) {
  error.value = '';
  // IDs of removed statuses are not used again: projects may still refer to them
  const taken = [...props.workflow.statuses, ...rows.value].map((s) => s.id);
  const statuses = rows.value.map(({
    id, name, kind, isNew, limit
  }) => {
    const use = isNew ? statusId(name, taken) : id;

    taken.push(use);

    return {
      id: use, name: name.trim(), kind, ...(limit && kind !== 'done' ? { limit } : {})
    };
  });

  try {
    const saved = await backend.saveWorkflow(statuses);

    done(true);
    props.onSaved(saved);
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}
</script>

<template>
  <Card
    class="workflow-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ t('workbench.workflow.editTitle') }}
      </h4>
    </template>
    <template #body>
      <div class="fields">
        <p class="text-muted">
          {{ t('workbench.workflow.editHelp') }}
        </p>
        <div
          v-for="(r, i) in rows"
          :key="r.key"
          class="status-row"
          data-testid="workbench-status-row"
        >
          <i
            class="dot"
            :style="{ background: colors[r.key] }"
          />
          <LabeledInput
            v-model:value="r.name"
            :label="t('workbench.workflow.name')"
            :maxlength="30"
          />
          <LabeledSelect
            v-model:value="r.kind"
            :label="t('workbench.workflow.kind')"
            :options="kinds"
            :append-to-body="true"
            :searchable="false"
          />
          <LabeledInput
            v-if="r.kind !== 'done'"
            :value="r.limit ? String(r.limit) : ''"
            type="number"
            min="1"
            :label="t('workbench.workflow.limit')"
            :placeholder="t('workbench.workflow.noLimit')"
            data-testid="workbench-status-limit"
            @update:value="setLimit(r, $event)"
          />
          <span v-else />
          <div class="row-actions">
            <RcButton
              variant="tertiary"
              size="small"
              :disabled="i === 0"
              :aria-label="t('workbench.workflow.up', { name: r.name })"
              @click="move(i, -1)"
            >
              <i class="icon icon-chevron-up" />
            </RcButton>
            <RcButton
              variant="tertiary"
              size="small"
              :disabled="i === rows.length - 1"
              :aria-label="t('workbench.workflow.down', { name: r.name })"
              @click="move(i, 1)"
            >
              <i class="icon icon-chevron-down" />
            </RcButton>
            <RcButton
              variant="tertiary"
              size="small"
              :disabled="rows.length <= 2"
              :aria-label="t('workbench.workflow.remove', { name: r.name })"
              @click="rows.splice(i, 1)"
            >
              <i class="icon icon-trash" />
            </RcButton>
          </div>
        </div>
        <RcButton
          class="add"
          variant="secondary"
          :disabled="rows.length >= MAX_STATUSES"
          data-testid="workbench-add-status"
          @click="add"
        >
          <i class="icon icon-plus" />
          {{ t('workbench.workflow.add') }}
        </RcButton>
        <Banner
          v-for="a in affected"
          :key="a.name"
          color="warning"
          :label="t('workbench.workflow.removed', { name: a.name, projects: a.projects.join(', ') })"
        />
        <Banner
          v-if="problem || error"
          color="error"
          :label="problem ? t(`workbench.workflow.problems.${ problem }`) : error"
        />
      </div>
    </template>
    <template #actions>
      <div class="buttons">
        <RcButton
          class="reset"
          variant="link"
          @click="rows = workflow.defaults.map(toRow)"
        >
          {{ t('workbench.workflow.defaults') }}
        </RcButton>
        <RcButton
          variant="secondary"
          @click="emit('close')"
        >
          {{ t('workbench.dialog.cancel') }}
        </RcButton>
        <AsyncButton
          :disabled="!!problem"
          :action-label="t('workbench.dialog.save')"
          :waiting-label="t('workbench.dialog.saving')"
          data-testid="workbench-workflow-save"
          @click="save"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.workflow-dialog {
  margin: 0;
}

.fields {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: 100%;

  p {
    margin: 0;
  }
}

.status-row {
  display: grid;
  grid-template-columns: 12px minmax(0, 1fr) 160px 120px auto;
  align-items: center;
  gap: 12px;
}

.dot {
  width: 12px;
  height: 12px;
  border-radius: 50%;
}

.row-actions {
  display: flex;
  gap: 4px;
}

.add {
  align-self: flex-start;
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  width: 100%;
}

.reset {
  margin-right: auto;
}
</style>
