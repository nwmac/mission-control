<script setup lang="ts">
/** The readiness of several releases. */
import WorkflowBar from './WorkflowBar.vue';
import type { Milestone, WorkflowStatus } from '../composables/useBackend';
import type { Readiness } from '../utils/flow/readiness';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';

defineProps<{ rows: { milestone: Milestone; readiness: Readiness }[]; statuses: WorkflowStatus[]; selected?: number }>();
const emit = defineEmits<{ select: [milestone: Milestone] }>();

const t = useTranslation();
</script>

<template>
  <div class="scroll">
    <table data-testid="workbench-readiness-table">
      <thead>
        <tr>
          <th scope="col">
            {{ t('workbench.steps.release') }}
          </th>
          <th
            scope="col"
            class="bar"
          >
            {{ t('workbench.flow.byStatus') }}
          </th>
          <th
            v-for="k in ['finished', 'remaining', 'target', 'likely', 'safeShort', 'chanceShort', 'warnings']"
            :key="k"
            scope="col"
            class="number"
          >
            {{ t(`workbench.readiness.${ k }`) }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="{ milestone: m, readiness: r } in rows"
          :key="m.number"
          :class="{ selected: m.number === selected }"
        >
          <th scope="row">
            <button
              type="button"
              :aria-pressed="m.number === selected"
              @click="emit('select', m)"
            >
              {{ m.title }}
            </button>
          </th>
          <td class="bar">
            <WorkflowBar
              v-if="r.progress.total"
              :statuses="statuses"
              :counts="r.progress.counts"
            />
            <span
              v-else
              class="text-muted"
            >{{ t('workbench.releases.noIssues') }}</span>
          </td>
          <td class="number">
            {{ r.progress.total ? `${ Math.floor(r.progress.finished / r.progress.total * 100) }%` : '—' }}
          </td>
          <td class="number">
            {{ num(r.progress.remaining) }}
          </td>
          <td class="number">
            {{ calendarDate(r.target.date) }}
            <div class="text-muted text-small">
              {{ t(`workbench.steps.${ r.target.key }`) }}
            </div>
          </td>
          <td class="number">
            {{ r.forecast && r.progress.remaining ? calendarDate(r.forecast.likely) : '—' }}
          </td>
          <td class="number">
            {{ r.forecast && r.progress.remaining ? calendarDate(r.forecast.safe) : '—' }}
          </td>
          <td class="number">
            {{ r.chance === undefined || !r.progress.remaining ? '—' : `${ r.chance }%` }}
          </td>
          <td class="number">
            <i
              v-if="r.warnings.length"
              class="icon icon-warning text-warning"
            /> {{ r.warnings.length }}
          </td>
        </tr>
      </tbody>
    </table>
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
  padding: 8px 12px;
  border-bottom: var(--border-width) solid var(--border);
  text-align: left;
}

thead th {
  font-weight: 400;
  color: var(--input-label);
}

.selected {
  background: var(--sortable-table-selected-bg);
}

button {
  min-height: 0;
  padding: 0;
  background: none;
  border: 0;
  color: var(--link);
  cursor: pointer;
  font: inherit;
  font-weight: 700;
  line-height: inherit;

  &:focus-visible {
    @include focus-outline;
  }
}

.bar {
  width: 25%;
  min-width: 140px;
}

.number {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
</style>
