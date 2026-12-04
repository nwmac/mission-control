<script setup lang="ts">
/** A project's issues by status of the development workflow. */
import { computed, reactive, ref } from 'vue';
import { useShell } from '@shell/apis';
import Select from '@shell/components/form/Select.vue';
import { Banner } from '@components/Banner';
import { Checkbox } from '@components/Form/Checkbox';
import { RcButton } from '@components/RcButton';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import IssueGroup from '../components/IssueGroup.vue';
import LabelFilter from '../components/LabelFilter.vue';
import PanelCard from '../components/PanelCard.vue';
import ProjectPage from '../components/ProjectPage.vue';
import StatusMappingDialog from '../components/StatusMappingDialog.vue';
import WorkflowBar from '../components/WorkflowBar.vue';
import { ProjectFlow, WorkIssue } from '../composables/useBackend';
import { useProject } from '../composables/useProject';
import { useQuery } from '../composables/useQuery';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import {
  countBy, daysSince, inStatus, isStuck, REASONS, statusColors, STUCK_DAYS
} from '../utils/workflow';

const PAGE = 20;

const t = useTranslation();
const shell = useShell();
const q = useQuery();
const flow = ref<ProjectFlow | null>(null);
const ctx = useProject(async(p) => {
  flow.value = await ctx.backend.getProjectFlow(p.id);
});
const { project } = ctx;

const milestone = q.text('milestone');
const assignee = q.text('assignee');
const label = q.text('label');
const attention = q.flag('attention');
const view = q.choice('view', ['board', 'list'] as const, 'board');
const search = ref('');

const NOBODY = '-';
const statuses = computed(() => flow.value?.statuses ?? []);
const colors = computed(() => statusColors(statuses.value));
const all = computed(() => flow.value?.issues ?? []);
const stuck = (i: WorkIssue) => isStuck(i, statuses.value);

const shown = computed(() => {
  const text = search.value.trim().toLowerCase();

  return all.value.filter((i) => (!milestone.value || i.milestone === milestone.value) &&
    (!assignee.value || (assignee.value === NOBODY ? !i.assignees.length : i.assignees.includes(assignee.value))) &&
    (!label.value || i.labels.includes(label.value)) &&
    (!attention.value || i.mismatch || stuck(i)) &&
    (!text || i.title.toLowerCase().includes(text) || `#${ i.number }`.includes(text)));
});
const counts = computed(() => countBy(shown.value));
const totals = computed(() => countBy(all.value));
// Everything in the workflow, finished work included
const count = computed(() => {
  const placed = shown.value.filter((i) => i.status);

  return {
    total: placed.length, open: placed.filter((i) => i.state === 'open').length, all: all.value.filter((i) => i.status).length
  };
});
const placedAny = computed(() => all.value.some((i) => i.status));

// How many of each column are shown
const more = reactive<Record<string, number>>({});
const columns = computed(() => statuses.value.map((s) => {
  const issues = inStatus(shown.value, s);
  // filters do not change whether the limit is exceeded
  const total = totals.value[s.id] ?? 0;
  const limit = s.kind === 'done' ? 0 : s.limit ?? 0;

  return {
    ...s, issues: issues.slice(0, PAGE + (more[s.id] ?? 0)), count: issues.length, total, limit, over: limit > 0 && total > limit
  };
}));

const outside = computed(() => REASONS.map((reason) => {
  const issues = shown.value.filter((i) => !i.status && i.reason === reason).sort((a, b) => b.number - a.number);

  return {
    reason, count: issues.length, issues: issues.slice(0, PAGE + (more[`-${ reason }`] ?? 0))
  };
}).filter((g) => g.count));
const openOutside = ref('');

const unmapped = computed(() => (flow.value?.options ?? []).filter((o) => !o.source).map((o) => o.name));

const options = (values: string[], any: string, extra: { label: string; value: string }[] = []) => [
  { label: t(any), value: '' }, ...extra, ...[...new Set(values)].filter(Boolean)
    .sort((a, b) => b.localeCompare(a, 'en', { numeric: true })).map((v) => ({ label: v, value: v })),
];
const milestones = computed(() => options([...all.value.map((i) => i.milestone), milestone.value], 'workbench.flow.anyMilestone'));
const people = computed(() => {
  const [any, nobody, ...rest] = options([...all.value.flatMap((i) => i.assignees), assignee.value === NOBODY ? '' : assignee.value], 'workbench.flow.anyone', [{ label: t('workbench.flow.nobody'), value: NOBODY }]);

  return [any, nobody, ...rest.reverse()];
});

function map() {
  shell.modal.open(StatusMappingDialog, {
    props: {
      project: project.value, flow: flow.value, onSaved: () => ctx.load()
    },
    width: '640px',
  });
}
</script>

<template>
  <ProjectPage
    :ctx="ctx"
    :title="t('workbench.nav.workflow')"
  >
    <template v-if="flow">
      <div
        v-if="flow.state !== 'ok' || !placedAny"
        class="empty"
        data-testid="workbench-flow-empty"
      >
        <h3>{{ t(`workbench.flow.emptyTitle.${ flow.state }`) }}</h3>
        <p class="text-muted">
          {{ t(`workbench.flow.emptyBody.${ flow.state }`, { field: flow.field }) }}
        </p>
        <RcButton
          v-if="flow.state === 'noBoard'"
          variant="primary"
          @click="ctx.edit()"
        >
          {{ t('workbench.flow.setBoard') }}
        </RcButton>
        <RcButton
          v-else-if="flow.fields.length"
          variant="primary"
          data-testid="workbench-map"
          @click="map"
        >
          {{ t('workbench.flow.map') }}
        </RcButton>
      </div>

      <template v-else>
        <div
          class="controls"
          role="group"
          :aria-label="t('workbench.reports.controls')"
        >
          <input
            v-model="search"
            type="search"
            class="search"
            :placeholder="t('workbench.flow.search')"
            :aria-label="t('workbench.flow.search')"
            data-testid="workbench-flow-search"
          >
          <Select
            v-model:value="milestone"
            class="select"
            :options="milestones"
            :clearable="false"
            :aria-label="t('workbench.flow.milestone')"
            data-testid="workbench-flow-milestone"
          />
          <Select
            v-model:value="assignee"
            class="select"
            :options="people"
            :clearable="false"
            :aria-label="t('workbench.flow.assignee')"
            data-testid="workbench-flow-assignee"
          />
          <LabelFilter
            v-model:value="label"
            :items="all"
          />
          <Checkbox
            v-model:value="attention"
            :label="t('workbench.flow.attention')"
            :tooltip="t('workbench.flow.attentionHelp', { count: STUCK_DAYS })"
            data-testid="workbench-flow-attention"
          />
        </div>

        <Banner
          v-if="unmapped.length"
          color="warning"
          data-testid="workbench-flow-unmapped"
          :label="t('workbench.flow.unmappedOptions', { names: unmapped.join(', '), count: unmapped.length })"
        />

        <PanelCard :title="t('workbench.flow.byStatus')">
          <template #extra>
            <div class="extra">
              <RcButton
                variant="secondary"
                size="small"
                data-testid="workbench-map"
                @click="map"
              >
                {{ t('workbench.flow.map') }}
              </RcButton>
              <ButtonGroup
                v-model:value="view"
                :options="['board', 'list'].map((value) => ({ value, label: t(`workbench.flow.views.${ value }`) }))"
                size="medium"
                data-testid="workbench-flow-view"
              />
            </div>
          </template>
          <div
            class="total"
            aria-live="polite"
            data-testid="workbench-flow-total"
          >
            <strong>{{ num(count.total) }}</strong>
            <span>{{ t('workbench.flow.totalIssues', { count: count.total }) }}</span>
            <span class="text-muted">{{ t('workbench.flow.totalOpen', { open: num(count.open), done: num(count.total - count.open) }) }}<template v-if="count.total !== count.all"> · {{ t('workbench.flow.totalOf', { all: num(count.all) }) }}</template></span>
          </div>
          <WorkflowBar
            :statuses="statuses"
            :counts="counts"
            :done-days="flow.doneDays"
            :legend="true"
          />
        </PanelCard>

        <div
          v-if="view === 'list'"
          class="groups"
        >
          <IssueGroup
            v-for="c in columns"
            :key="c.id"
            :status="c"
            :color="colors[c.id]"
            :issues="c.issues"
            :count="c.count"
            :limit="c.limit"
            :over="c.over"
            :total="c.total"
            :stuck="stuck"
            @more="more[c.id] = (more[c.id] ?? 0) + 50"
          />
        </div>
        <div
          v-else
          class="columns"
        >
          <section
            v-for="c in columns"
            :key="c.id"
            class="column"
            :style="{ '--status': colors[c.id] }"
            data-testid="workbench-flow-column"
          >
            <header>
              <h3>{{ c.name }}</h3>
              <span
                :class="{ 'text-muted': !c.over }"
                :title="c.over ? t('workbench.flow.overLimit', { count: num(c.total), limit: num(c.limit) }) : undefined"
                data-testid="workbench-flow-count"
              ><i
                v-if="c.over"
                class="icon icon-warning text-warning"
              /> {{ num(c.count) }}{{ c.limit ? ` / ${ num(c.limit) }` : '' }}</span>
            </header>
            <ul>
              <li
                v-for="i in c.issues"
                :key="i.number"
                class="issue"
              >
                <a
                  :href="i.htmlUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                >{{ i.title }}</a>
                <div class="text-muted text-small">
                  #{{ i.number }}<template v-if="i.milestone">
                    · {{ i.milestone }}
                  </template><template v-if="i.assignees.length">
                    · {{ i.assignees.join(', ') }}
                  </template>
                </div>
                <div class="text-small">
                  <i
                    v-if="stuck(i)"
                    class="icon icon-warning text-warning"
                    :title="t('workbench.flow.stuck', { count: STUCK_DAYS })"
                  />
                  {{ t(c.kind === 'done' ? 'workbench.flow.ago' : 'workbench.flow.days', { count: daysSince(i.since) }) }}
                </div>
                <div
                  v-if="i.mismatch"
                  class="text-small"
                >
                  <i class="icon icon-warning text-warning" />
                  {{ t(`workbench.flow.mismatch.${ i.mismatch }`, { status: i.board }) }}
                </div>
              </li>
            </ul>
            <RcButton
              v-if="c.count > c.issues.length"
              variant="link"
              size="small"
              @click="more[c.id] = (more[c.id] ?? 0) + 50"
            >
              {{ t('workbench.flow.more', { count: c.count - c.issues.length }) }}
            </RcButton>
          </section>
        </div>

        <PanelCard
          v-if="outside.length"
          :title="t('workbench.flow.outsideTitle')"
        >
          <div
            v-for="g in outside"
            :key="g.reason"
            class="outside"
          >
            <button
              type="button"
              :aria-expanded="openOutside === g.reason"
              data-testid="workbench-flow-outside"
              @click="openOutside = openOutside === g.reason ? '' : g.reason"
            >
              <i
                class="icon"
                :class="openOutside === g.reason ? 'icon-chevron-down' : 'icon-chevron-right'"
              />
              {{ t(`workbench.flow.reasons.${ g.reason }`) }}
              <strong>{{ num(g.count) }}</strong>
            </button>
            <ul v-if="openOutside === g.reason">
              <li
                v-for="i in g.issues"
                :key="i.number"
              >
                <span class="text-muted">#{{ i.number }}</span>
                <a
                  :href="i.htmlUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                >{{ i.title }}</a>
                <span
                  v-if="i.board"
                  class="text-muted"
                >{{ i.board }}</span>
              </li>
              <li v-if="g.count > g.issues.length">
                <RcButton
                  variant="link"
                  size="small"
                  @click="more[`-${ g.reason }`] = (more[`-${ g.reason }`] ?? 0) + 50"
                >
                  {{ t('workbench.flow.more', { count: g.count - g.issues.length }) }}
                </RcButton>
              </li>
            </ul>
          </div>
        </PanelCard>
      </template>
    </template>
  </ProjectPage>
</template>

<style lang="scss" scoped>
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 48px 16px;
  border: var(--border-width) dashed var(--border);
  border-radius: 12px;
  text-align: center;

  h3,
  p {
    margin: 0;
  }
}

.controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.search {
  flex: 0 1 200px;
  width: 200px;
  height: 40px;
}

.select {
  width: 170px;
}

.extra {
  display: flex;
  align-items: center;
  gap: 12px;
}

.total {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-bottom: 12px;

  strong {
    font-size: 32px;
    line-height: 1.1;
  }
}

.groups {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.columns {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  overflow-x: auto;
}

.column {
  flex: 1 0 150px;
  min-width: 0;
  padding: 10px;
  background: var(--sortable-table-header-bg);
  border-radius: var(--border-radius-lg, 8px);
  border-top: 3px solid var(--status);

  header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 8px;
  }

  h3 {
    margin: 0;
  }

  ul {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
}

.issue {
  padding: 10px 12px;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius);
  overflow-wrap: anywhere;
}

.outside {
  & + & {
    border-top: var(--border-width) solid var(--border);
  }

  > button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: 40px;
    padding: 0;
    background: transparent;
    border: 0;
    color: var(--body-text);
    cursor: pointer;
    font: inherit;
    text-align: left;

    strong {
      margin-left: auto;
    }

    &:focus-visible {
      @include focus-outline;
    }
  }

  ul {
    padding: 0 0 12px 24px;
  }

  li {
    display: flex;
    gap: 8px;
    padding: 3px 0;

    a {
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }
}
</style>
