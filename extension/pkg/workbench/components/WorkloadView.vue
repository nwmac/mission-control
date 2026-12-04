<script setup lang="ts">
/** Who works on what, and what nobody is assigned to. */
import { computed, ref } from 'vue';
import IssueList from './IssueList.vue';
import ViewNotice from './ViewNotice.vue';
import WorkflowBar from './WorkflowBar.vue';
import type { Project } from '../composables/useBackend';
import { useFlows } from '../composables/useFlows';
import { allRefs, workload } from '../utils/flow/views';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { STUCK_DAYS } from '../utils/workflow';

const props = defineProps<{ projects: Project[]; single?: boolean }>();

const t = useTranslation();
const { flows, error } = useFlows(() => props.projects);
const search = ref('');
const opened = ref<string | null>(null);

const statuses = computed(() => Object.values(flows.value ?? {})[0]?.statuses ?? []);
const doneDays = computed(() => Object.values(flows.value ?? {})[0]?.doneDays ?? 0);
const active = computed(() => statuses.value.filter((s) => s.kind === 'active'));
const rows = computed(() => workload(allRefs(props.projects, flows.value ?? {}))
  .filter((l) => l.person.toLowerCase().includes(search.value.trim().toLowerCase()) && (l.active.length || l.waiting.length || l.finished))
  .map((l) => ({ ...l, max: Object.fromEntries(active.value.map((s) => [s.id, l.byStatus[s.id] ?? 0])) })));
const widest = computed(() => Math.max(1, ...rows.value.filter((r) => r.person).map((r) => r.active.length)));
</script>

<template>
  <div class="workload">
    <ViewNotice
      :projects="projects"
      :flows="flows"
      :error="error"
    />
    <template v-if="flows">
      <input
        v-model="search"
        type="search"
        class="search"
        :placeholder="t('workbench.views.findPerson')"
        :aria-label="t('workbench.views.findPerson')"
        data-testid="workbench-workload-search"
      >
      <div class="scroll">
        <table data-testid="workbench-workload">
          <thead>
            <tr>
              <th scope="col">
                {{ t('workbench.views.person') }}
              </th>
              <th
                scope="col"
                class="bar"
              >
                {{ t('workbench.workflow.kinds.active') }}
              </th>
              <th
                v-for="s in active"
                :key="s.id"
                scope="col"
                class="number"
              >
                {{ s.name }}
              </th>
              <th
                scope="col"
                class="number"
                :title="t('workbench.flow.stuck', { count: STUCK_DAYS })"
              >
                {{ t('workbench.views.stuckShort') }}
              </th>
              <th
                scope="col"
                class="number"
              >
                {{ t('workbench.workflow.kinds.waiting') }}
              </th>
              <th
                scope="col"
                class="number"
              >
                {{ t('workbench.workflow.kinds.done') }}
                <div class="text-muted text-small">
                  {{ t('workbench.flow.lastDays', { count: doneDays }) }}
                </div>
              </th>
            </tr>
          </thead>
          <tbody
            v-for="r in rows"
            :key="r.person"
          >
            <tr>
              <th scope="row">
                <button
                  type="button"
                  :aria-expanded="opened === r.person"
                  data-testid="workbench-workload-person"
                  @click="opened = opened === r.person ? null : r.person"
                >
                  <i
                    class="icon"
                    :class="opened === r.person ? 'icon-chevron-down' : 'icon-chevron-right'"
                  />
                  <span>
                    {{ r.person || t('workbench.flow.nobody') }}
                    <span
                      v-if="!single && r.person"
                      class="text-muted text-small projects"
                    >{{ r.projects.join(', ') }}</span>
                  </span>
                </button>
              </th>
              <td class="bar">
                <div
                  v-if="r.active.length"
                  :style="{ width: `${ Math.min(100, r.active.length / widest * 100) }%` }"
                >
                  <WorkflowBar
                    :statuses="statuses"
                    :counts="r.max"
                  />
                </div>
              </td>
              <td
                v-for="s in active"
                :key="s.id"
                class="number"
              >
                {{ num(r.byStatus[s.id] ?? 0) }}
              </td>
              <td class="number">
                <i
                  v-if="r.stuck"
                  class="icon icon-warning text-warning"
                /> {{ num(r.stuck) }}
              </td>
              <td class="number">
                {{ num(r.waiting.length) }}
              </td>
              <td class="number">
                {{ num(r.finished) }}
              </td>
            </tr>
            <tr v-if="opened === r.person">
              <td :colspan="active.length + 5">
                <IssueList
                  :refs="[...r.active, ...r.waiting]"
                  :statuses="statuses"
                  :projects="!single"
                  :status="true"
                  :limit="20"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="text-muted text-small">
        {{ t('workbench.views.workloadHelp') }}
      </p>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.workload {
  display: flex;
  flex-direction: column;
  gap: 16px;

  p {
    margin: 0;
  }
}

.search {
  max-width: 240px;
  height: 40px;
}

.scroll {
  overflow-x: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th,
td {
  padding: 8px 12px;
  border-bottom: var(--border-width) solid var(--border);
  text-align: left;
}

thead th {
  background: var(--sortable-table-header-bg);
  font-weight: 400;
  vertical-align: top;
  white-space: nowrap;
}

tbody th {
  min-width: 180px;

  button {
    display: flex;
    align-items: baseline;
    gap: 6px;
    min-height: 0;
    padding: 0;
    background: none;
    border: 0;
    color: var(--body-text);
    cursor: pointer;
    font: inherit;
    font-weight: 700;
    line-height: 1.3;
    text-align: left;

    &:focus-visible {
      @include focus-outline;
    }
  }
}

.projects {
  display: block;
  font-weight: 400;
}

.bar {
  width: 30%;
  min-width: 160px;
}

.number {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
</style>
