<script setup lang="ts">
/** The issues of one status as a table that can be folded up. */
import { ref } from 'vue';
import { RcButton } from '@components/RcButton';
import type { WorkIssue, WorkflowStatus } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { daysSince, STUCK_DAYS } from '../utils/workflow';

defineProps<{
  status: WorkflowStatus;
  color: string;
  /** Those shown so far, and how many there are */
  issues: WorkIssue[];
  count: number;
  /** 0 for none */
  limit: number;
  over: boolean;
  total: number;
  stuck:(i: WorkIssue) => boolean;
}>();

const emit = defineEmits<{ more: [] }>();

const t = useTranslation();
const open = ref(true);
</script>

<template>
  <section
    class="issue-group"
    :style="{ '--status': color }"
    data-testid="workbench-flow-group"
  >
    <h3>
      <button
        type="button"
        :aria-expanded="open"
        @click="open = !open"
      >
        <i
          class="icon"
          :class="open ? 'icon-chevron-down' : 'icon-chevron-right'"
        />
        {{ status.name }}
        <span
          class="text-muted"
          :title="over ? t('workbench.flow.overLimit', { count: num(total), limit: num(limit) }) : undefined"
        ><i
          v-if="over"
          class="icon icon-warning text-warning"
        /> {{ num(count) }}{{ limit ? ` / ${ num(limit) }` : '' }}</span>
      </button>
    </h3>
    <p
      v-if="open && !count"
      class="text-muted none"
    >
      {{ t('workbench.flow.noIssues') }}
    </p>
    <div
      v-else-if="open"
      class="scroll"
    >
      <table>
        <thead>
          <tr>
            <th
              v-for="k in ['issue', 'milestone', 'assignee', 'labels', status.kind === 'done' ? 'finished' : 'inStatus']"
              :key="k"
              scope="col"
              :class="`col-${ k }`"
            >
              {{ t(`workbench.flow.columns.${ k }`) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="i in issues"
            :key="i.number"
          >
            <td>
              <a
                :href="i.htmlUrl"
                target="_blank"
                rel="noopener noreferrer"
              >{{ i.title }}</a>
              <span class="text-muted text-small">&nbsp;#{{ i.number }}</span>
              <div
                v-if="i.mismatch"
                class="text-small"
              >
                <i class="icon icon-warning text-warning" />
                {{ t(`workbench.flow.mismatch.${ i.mismatch }`, { status: i.board }) }}
              </div>
            </td>
            <td>{{ i.milestone }}</td>
            <td>{{ i.assignees.join(', ') }}</td>
            <td class="text-muted text-small">
              {{ i.labels.join(', ') }}
            </td>
            <td class="since">
              <i
                v-if="stuck(i)"
                class="icon icon-warning text-warning"
                :title="t('workbench.flow.stuck', { count: STUCK_DAYS })"
              />
              {{ t(status.kind === 'done' ? 'workbench.flow.ago' : 'workbench.flow.daysShort', { count: daysSince(i.since) }) }}
            </td>
          </tr>
        </tbody>
      </table>
      <RcButton
        v-if="count > issues.length"
        variant="link"
        size="small"
        @click="emit('more')"
      >
        {{ t('workbench.flow.more', { count: count - issues.length }) }}
      </RcButton>
    </div>
  </section>
</template>

<style lang="scss" scoped>
.issue-group {
  border: var(--border-width) solid var(--border);
  border-left: 4px solid var(--status);
  border-radius: var(--border-radius-lg, 8px);
  overflow: hidden;
}

h3 {
  margin: 0;
}

h3 button {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 44px;
  padding: 0 12px;
  background: var(--sortable-table-header-bg);
  border: 0;
  color: var(--body-text);
  cursor: pointer;
  font: inherit;
  text-align: left;

  &:focus-visible {
    @include focus-outline;
    outline-offset: -2px;
  }
}

.none {
  margin: 0;
  padding: 10px 12px;
}

.scroll {
  overflow-x: auto;
}

// The same columns in every group
table {
  width: 100%;
  min-width: 860px;
  border-collapse: collapse;
  table-layout: fixed;
}

th,
td {
  padding: 8px 12px;
  border-top: var(--border-width) solid var(--border);
  overflow-wrap: anywhere;
  text-align: left;
  vertical-align: top;
}

th {
  color: var(--input-label);
  font-weight: 400;
}

.col-milestone {
  width: 100px;
}

.col-assignee {
  width: 170px;
}

.col-labels {
  width: 22%;
}

.col-inStatus,
.col-finished {
  width: 120px;
  text-align: right;
}

.since {
  text-align: right;
  white-space: nowrap;
}
</style>
