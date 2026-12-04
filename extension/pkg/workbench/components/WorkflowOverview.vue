<script setup lang="ts">
/** Every project's issues by status, whatever its own board calls them. */
import { computed, ref, watch } from 'vue';
import { Banner } from '@components/Banner';
import WorkflowBar from './WorkflowBar.vue';
import { Project, toBackendError, useBackend, WorkflowSummary } from '../composables/useBackend';
import { projectRoute } from '../config/nav';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { statusColors } from '../utils/workflow';

const props = defineProps<{ projects: Project[] }>();

const t = useTranslation();
const backend = useBackend();
const summary = ref<WorkflowSummary | null>(null);
const error = ref('');

const statuses = computed(() => summary.value?.statuses ?? []);
const colors = computed(() => statusColors(statuses.value));
const rows = computed(() => props.projects.flatMap((project) => {
  const flow = summary.value?.projects[project.id];

  if (!flow) {
    return [];
  }
  const placed = Object.values(flow.counts).reduce((a, b) => a + b, 0);
  const problem = flow.state !== 'ok' ? `state.${ flow.state }` : !placed ? 'state.unmapped' : '';

  return [{
    project,
    flow,
    problem: problem ? t(`workbench.flow.${ problem }`) : '',
    outside: ['unmapped', 'noStatus', 'notOnBoard'].reduce((n, k) => n + (flow.outside[k] ?? 0), 0),
  }];
}));
const over = (f: WorkflowSummary['projects'][string], id: string) => statuses.value.some((s) => s.id === id && s.kind !== 'done') && f.limits[id] > 0 && (f.counts[id] ?? 0) > f.limits[id];
const totals = computed(() => {
  const out: Record<string, number> = {};

  rows.value.forEach((r) => Object.entries(r.flow.counts).forEach(([k, n]) => {
    out[k] = (out[k] ?? 0) + n;
  }));

  return out;
});

async function load() {
  try {
    summary.value = await backend.getWorkflowSummary();
    error.value = '';
  } catch (e) {
    error.value = toBackendError(e).message;
  }
}

// The projects are polled; their issues only change with a sync
watch(() => props.projects.map((p) => [p.id, p.generation, p.sync.finishedAt].join()).join('|'), load, { immediate: true });
</script>

<template>
  <div class="workflow-overview">
    <Banner
      v-if="error"
      color="error"
      :label="error"
    />
    <div
      v-if="summary && !rows.length"
      class="text-muted"
    >
      {{ t('workbench.projects.emptyTitle') }}
    </div>
    <div
      v-else-if="summary"
      class="scroll"
    >
      <table data-testid="workbench-workflow-overview">
        <thead>
          <tr>
            <th scope="col">
              {{ t('workbench.flow.project') }}
            </th>
            <th
              v-for="s in statuses"
              :key="s.id"
              scope="col"
              class="number"
            >
              <i
                class="dot"
                :style="{ background: colors[s.id] }"
              />{{ s.name }}
              <div
                v-if="s.kind === 'done'"
                class="text-muted text-small"
              >
                {{ t('workbench.flow.lastDays', { count: summary.doneDays }) }}
              </div>
            </th>
            <th
              scope="col"
              class="number"
              :title="t('workbench.flow.outsideHelp')"
            >
              {{ t('workbench.flow.outside') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in rows"
            :key="r.project.id"
          >
            <th scope="row">
              <router-link :to="projectRoute(r.project.id, 'workflow')">
                {{ r.project.name }}
              </router-link>
              <WorkflowBar
                v-if="!r.problem"
                :statuses="statuses"
                :counts="r.flow.counts"
              />
              <div
                v-if="!r.problem && r.flow.mismatch"
                class="text-small"
              >
                <i class="icon icon-warning text-warning" />
                {{ t('workbench.flow.mismatches', { count: r.flow.mismatch }) }}
              </div>
            </th>
            <td
              v-if="r.problem"
              class="text-muted"
              :colspan="statuses.length + 1"
            >
              {{ r.problem }}
            </td>
            <template v-else>
              <td
                v-for="s in statuses"
                :key="s.id"
                class="number"
              >
                <i
                  v-if="over(r.flow, s.id)"
                  class="icon icon-warning text-warning"
                  :title="t('workbench.flow.overLimit', { count: num(r.flow.counts[s.id]), limit: num(r.flow.limits[s.id]) })"
                />
                {{ num(r.flow.counts[s.id] ?? 0) }}
                <div
                  v-if="over(r.flow, s.id)"
                  class="text-muted text-small"
                >
                  {{ t('workbench.workflow.atMost', { count: r.flow.limits[s.id] }) }}
                </div>
              </td>
              <td class="number">
                {{ num(r.outside) }}
              </td>
            </template>
          </tr>
        </tbody>
        <tfoot v-if="rows.length > 1">
          <tr>
            <th scope="row">
              {{ t('workbench.flow.total') }}
              <WorkflowBar
                :statuses="statuses"
                :counts="totals"
              />
            </th>
            <td
              v-for="s in statuses"
              :key="s.id"
              class="number"
            >
              {{ num(totals[s.id] ?? 0) }}
            </td>
            <td class="number">
              {{ num(rows.reduce((n, r) => n + r.outside, 0)) }}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.scroll {
  overflow-x: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th,
td {
  padding: 12px;
  border-bottom: var(--border-width) solid var(--border);
  text-align: left;
  vertical-align: top;
}

thead th {
  background: var(--sortable-table-header-bg);
  font-weight: 400;
  white-space: nowrap;
}

tbody th,
tfoot th {
  min-width: 260px;
  font-weight: 700;

  :deep(.workflow-bar) {
    margin-top: 8px;
  }

  .text-small {
    margin-top: 6px;
    font-weight: 400;
  }
}

tfoot td {
  font-weight: 700;
}

.number {
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.dot {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-right: 6px;
  border-radius: 50%;
}
</style>
