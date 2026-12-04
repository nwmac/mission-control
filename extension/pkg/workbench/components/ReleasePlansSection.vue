<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useShell } from '@shell/apis';
import Loading from '@shell/components/Loading.vue';
import SortableTable from '@shell/components/SortableTable/index.vue';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import ReleasePlanDialog from './ReleasePlanDialog.vue';
import ConfirmDialog from './ConfirmDialog.vue';
import {
  BackendError, PlanSchedule, ReleasePlan, toBackendError, useBackend
} from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { PLAN_KINDS } from '../utils/resources';
import { planSteps } from '../utils/schedule';

const t = useTranslation();
const shell = useShell();
const backend = useBackend();

const loading = ref(true);
const plans = ref<ReleasePlan[]>([]);
const error = ref<BackendError | null>(null);

const headers = computed(() => [
  {
    name: 'name', labelKey: 'workbench.plans.name', value: 'name', sort: ['name'],
  },
  {
    name: 'schedule', labelKey: 'workbench.plans.schedule', value: 'id',
  },

  {
    name: 'actions', label: '', value: 'id', width: 110,
  },
]);

async function load() {
  try {
    plans.value = await backend.listReleasePlans();
    error.value = null;
  } catch (e) {
    error.value = toBackendError(e);
  } finally {
    loading.value = false;
  }
}

/** The default schedule and those that differ from it. */
function schedules(p: ReleasePlan): { kind: string; schedule: PlanSchedule }[] {
  const own = PLAN_KINDS.flatMap((kind) => {
    const schedule = p.overrides?.[kind];

    return schedule ? [{ kind, schedule }] : [];
  });

  return [{ kind: 'default', schedule: p }, ...own];
}

function upsert(p: ReleasePlan) {
  const i = plans.value.findIndex((x) => x.id === p.id);

  if (i >= 0) {
    plans.value.splice(i, 1, p);
  } else {
    plans.value.push(p);
  }
}

function openAdd() {
  shell.modal.open(ReleasePlanDialog, { props: { onSaved: upsert }, width: '640px' });
}

function openEdit(plan: ReleasePlan) {
  shell.modal.open(ReleasePlanDialog, { props: { plan, onSaved: upsert }, width: '640px' });
}

function openDelete(plan: ReleasePlan) {
  shell.modal.open(ConfirmDialog, {
    props: {
      title:        t('workbench.plans.deleteTitle'),
      body:         t('workbench.plans.deleteBody', { name: plan.name }),
      confirmLabel: t('workbench.delete.confirm'),
      waitingLabel: t('workbench.delete.deleting'),
      onConfirm:    async() => {
        await backend.deleteReleasePlan(plan.id);
        plans.value = plans.value.filter((x) => x.id !== plan.id);
      },
    },
    width: '480px',
  });
}

onMounted(load);
</script>

<template>
  <Loading v-if="loading" />
  <section
    v-else
    class="plans-section"
  >
    <header class="masthead">
      <div>
        <h2>{{ t('workbench.plans.title') }}</h2>
        <p class="text-muted">
          {{ t('workbench.plans.intro') }}
        </p>
      </div>
      <RcButton
        variant="primary"
        data-testid="workbench-add-plan"
        @click="openAdd"
      >
        <i class="icon icon-plus" />
        {{ t('workbench.plans.add') }}
      </RcButton>
    </header>

    <Banner
      v-if="error"
      color="error"
      :label="error.message"
      :closable="true"
      @close="error = null"
    />

    <div
      v-if="!plans.length && !error"
      class="empty"
    >
      <h3>{{ t('workbench.plans.emptyTitle') }}</h3>
      <p class="text-muted">
        {{ t('workbench.plans.emptyBody') }}
      </p>
      <RcButton
        variant="primary"
        @click="openAdd"
      >
        {{ t('workbench.plans.add') }}
      </RcButton>
    </div>

    <SortableTable
      v-else
      :rows="plans"
      :headers="headers"
      key-field="id"
      :table-actions="false"
      :row-actions="false"
      :search="false"
      :paging="false"
      default-sort-by="name"
    >
      <template #col:name="{ row }">
        <td>
          <div class="plan-name">
            {{ row.name }}
          </div>
          <div
            v-if="row.description"
            class="text-muted text-small"
          >
            {{ row.description }}
          </div>
        </td>
      </template>
      <template #col:schedule="{ row }">
        <td>
          <div
            v-for="x in schedules(row)"
            :key="x.kind"
            class="schedule-row"
          >
            <span
              v-if="Object.keys(row.overrides ?? {}).length"
              class="kind"
            >{{ t(`workbench.plans.kinds.${ x.kind }`) }}</span>
            <ol class="schedule">
              <li
                v-for="s in planSteps(x.schedule)"
                :key="s.key"
              >
                <span class="text-muted">{{ t(`workbench.stepsShort.${s.key}`) }}</span>
                <strong>{{ s.daysBefore ? `-${s.daysBefore}` : t('workbench.plans.day0') }}</strong>
              </li>
            </ol>
          </div>
        </td>
      </template>
      <template #col:actions="{ row }">
        <td class="text-right">
          <RcButton
            variant="tertiary"
            size="small"
            :aria-label="t('workbench.plans.edit', { name: row.name })"
            @click="openEdit(row)"
          >
            <i class="icon icon-edit" />
          </RcButton>
          <RcButton
            variant="tertiary"
            size="small"
            :aria-label="t('workbench.plans.delete', { name: row.name })"
            @click="openDelete(row)"
          >
            <i class="icon icon-trash" />
          </RcButton>
        </td>
      </template>
    </SortableTable>
    <p
      v-if="plans.length"
      class="text-muted text-small"
    >
      {{ t('workbench.plans.footnote') }}
    </p>
  </section>
</template>

<style lang="scss" scoped>
.plans-section {
  display: flex;
  flex-direction: column;
  gap: var(--gap-lg, 24px);
}

.masthead {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--gap-md, 16px);
  flex-wrap: wrap;

  h2 {
    margin: 0 0 4px;
  }

  p {
    margin: 0;
  }
}

.plan-name {
  font-weight: 700;
}

.schedule-row {
  display: flex;
  gap: 16px;
  min-height: 24px;
}

.kind {
  flex: 0 0 60px;
}

.schedule {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin: 0;
  padding: 0;
  list-style: none;

  li {
    display: inline-flex;
    gap: 6px;
  }
}

.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--gap, 8px);
  padding: 48px 16px;
  text-align: center;
  border: var(--border-width) dashed var(--border);
  border-radius: var(--border-radius-md);

  h3, p {
    margin: 0;
  }
}
</style>
