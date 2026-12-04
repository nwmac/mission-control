<script setup lang="ts">
/**
 * The projects as rows, and under each the releases coming up: the next major, the next minor
 * and the next patch of each release line, and those that are overdue.
 */
import { computed, ref, watch } from 'vue';
import { RcButton } from '@components/RcButton';
import ProjectAvatar from './ProjectAvatar.vue';
import WorkflowBar from './WorkflowBar.vue';
import { Milestone, Project, useBackend, WorkflowStatus } from '../composables/useBackend';
import { projectRoute } from '../config/nav';
import { calendarDate, compactNumber } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { releaseStatus, syncStatus } from '../utils/projectStatus';
import {
  allReleases, Focus, focusReleases, MilestonesByProject, Release
} from '../utils/releases';
import { num } from '../utils/reports/history';
import { percentDone, utcDate } from '../utils/schedule';
import { statusColors } from '../utils/workflow';

const props = defineProps<{ projects: Project[]; milestones: MilestonesByProject }>();
const emit = defineEmits<{ edit: [project: Project]; sync: [project: Project]; remove: [project: Project] }>();

/** Working days before a release from which it is close */
const SOON = 10;
const KINDS: Focus[] = ['major', 'minor', 'patch'];

type Sort = 'name' | 'release' | 'issues' | 'prs';

const t = useTranslation();
const backend = useBackend();

// Issues of each release by status, for the projects whose board is mapped to the workflow
const flow = ref<{ statuses: WorkflowStatus[]; projects: Record<string, Record<string, Record<string, number>>> } | null>(null);
const colors = computed(() => statusColors(flow.value?.statuses ?? []));

watch(() => props.projects.map((p) => [p.id, p.generation, p.sync.finishedAt].join()).join('|'), async() => {
  flow.value = await backend.getWorkflowReleases().catch(() => flow.value);
}, { immediate: true });

/** The statuses that have issues, with how many: shown beside the bar */
function readiness(projectId: string, milestone: string) {
  const counts = flow.value?.projects[projectId]?.[milestone];

  if (!counts || !flow.value) {
    return undefined;
  }
  const total = Object.values(counts).reduce((a, b) => a + b, 0);
  const parts = flow.value.statuses.filter((st) => counts[st.id]).map((st) => ({ ...st, count: counts[st.id] }));

  return total ? {
    counts, total, parts
  } : undefined;
}
const sort = ref<Sort>('release');
const down = ref(false);

/** What is coming up next of each kind, soonest first */
function upcoming(releases: Release[]): Release[] {
  const today = utcDate(new Date());
  const keys = new Set(KINDS.flatMap((k) => focusReleases(releases, k, today).map((r) => r.key)));
  // Releases without a version: only the next one, and those overdue
  const other = releases.filter((r) => r.kind === 'other');
  const nextOther = other.find((r) => r.date >= today);

  other.filter((r) => r.date < today || r === nextOther).forEach((r) => keys.add(r.key));

  return releases.filter((r) => keys.has(r.key));
}

function releaseRow(r: Release) {
  const m: Milestone = r.milestone;
  const status = releaseStatus(m, t);
  const total = m.openIssues + m.closedIssues;

  return {
    r,
    m,
    status,
    total,
    progress: total ? percentDone(m) : null,
    flow:     readiness(r.project.id, m.title),
    kind:     r.kind === 'other' ? t('workbench.steps.release') : t(`workbench.schedulePage.kinds.${ r.kind }`),
    // Nothing open: on time or not, there is nothing to do for it
    urgency:  !m.openIssues ? 'clear' : status.days < 0 ? 'overdue' : status.days <= SOON ? 'soon' : '',
    when:     (m.openIssues ? '' : `${ t(total ? 'workbench.list.allDone' : 'workbench.list.nothingToDo') } · `) + (status.days < 0 ? t('workbench.schedulePage.overdue', { count: -status.days }) : status.days === 0 ? t('workbench.releases.releaseDay') : t('workbench.list.inDays', { count: status.days })),
  };
}

const groups = computed(() => {
  const all = allReleases(props.projects, props.milestones);

  return props.projects.map((p) => {
    const releases = upcoming(all.filter((r) => r.project.id === p.id)).map(releaseRow);
    const sync = syncStatus(p, t);

    return {
      p, releases, first: releases[0], trouble: sync.icon.includes('warning') ? sync.text : ''
    };
  }).sort((a, b) => {
    const key = (g: typeof a): number | string => {
      switch (sort.value) {
      case 'release': return g.first ? g.first.r.date.getTime() : Infinity;
      case 'issues': return g.p.summary.openIssues;
      case 'prs': return g.p.summary.openPrs;
      default: return g.p.name.toLowerCase();
      }
    };
    const [x, y] = [key(a), key(b)];
    const c = typeof x === 'string' ? x.localeCompare(y as string) : ((x as number) - (y as number)) || 0;

    return (down.value ? -c : c) || a.p.name.localeCompare(b.p.name);
  });
});

const headers: { key: Sort | ''; label: string; numeric?: boolean }[] = [
  { key: 'name', label: 'workbench.list.project' },
  { key: 'release', label: 'workbench.card.nextRelease' },
  {
    key: 'issues', label: 'workbench.card.openIssues', numeric: true
  },
  {
    key: 'prs', label: 'workbench.card.openPrs', numeric: true
  },
];

function sortBy(key: Sort) {
  down.value = sort.value === key ? !down.value : key !== 'name' && key !== 'release';
  sort.value = key;
}

const ariaSort = (key: Sort | '') => (key && sort.value === key ? (down.value ? 'descending' : 'ascending') : undefined);
</script>

<template>
  <div
    class="project-list"
    role="table"
    :aria-label="t('workbench.projects.title')"
    data-testid="workbench-project-list"
  >
    <div
      class="list-row list-head"
      role="row"
    >
      <div
        v-for="h in headers"
        :key="h.label"
        role="columnheader"
        :aria-sort="ariaSort(h.key)"
        :class="{ numeric: h.numeric }"
      >
        <button
          v-if="h.key"
          type="button"
          class="sort"
          @click="sortBy(h.key)"
        >
          {{ t(h.label) }}
          <i
            v-if="sort === h.key"
            class="icon"
            :class="down ? 'icon-sort-down' : 'icon-sort-up'"
          />
        </button>
        <span v-else>{{ t(h.label) }}</span>
      </div>
      <div role="columnheader">
        <span class="sr-only">{{ t('workbench.list.actions') }}</span>
      </div>
    </div>

    <template
      v-for="g in groups"
      :key="g.p.id"
    >
      <div
        class="list-row project-row"
        role="row"
        data-testid="workbench-project-row"
      >
        <div
          class="list-cell project"
          role="cell"
        >
          <ProjectAvatar
            :name="g.p.name"
            :src="g.p.github.avatarUrl"
            :size="36"
          />
          <div class="names">
            <span class="name-line">
              <router-link
                class="name"
                :to="projectRoute(g.p.id)"
              >
                {{ g.p.name }}
              </router-link>
              <i
                v-if="g.trouble"
                class="icon icon-warning text-warning"
                :title="g.p.sync.message || g.trouble"
                :aria-label="g.trouble"
              />
            </span>
          </div>
        </div>
        <div
          class="list-cell text-muted"
          role="cell"
        >
          <template v-if="!g.releases.length">
            {{ t('workbench.card.noMilestone') }}
          </template>
        </div>
        <div
          class="list-cell numeric"
          role="cell"
        >
          <strong>{{ compactNumber(g.p.summary.openIssues) }}</strong>
        </div>
        <div
          class="list-cell numeric"
          role="cell"
        >
          <strong>{{ compactNumber(g.p.summary.openPrs) }}</strong>
        </div>
        <div
          class="list-cell actions"
          role="cell"
        >
          <a
            v-if="g.p.boardUrl"
            class="btn btn-sm role-tertiary"
            :href="g.p.boardUrl"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('workbench.card.board')"
            :title="t('workbench.card.board')"
          ><i class="icon icon-external-link" /></a>
          <RcButton
            variant="tertiary"
            size="small"
            :aria-label="t('workbench.card.edit', { name: g.p.name })"
            :title="t('workbench.card.edit', { name: g.p.name })"
            @click="emit('edit', g.p)"
          >
            <i class="icon icon-edit" />
          </RcButton>
          <RcButton
            variant="tertiary"
            size="small"
            :disabled="g.p.sync.status === 'running'"
            :aria-label="t('workbench.card.sync', { name: g.p.name })"
            :title="t('workbench.card.sync', { name: g.p.name })"
            @click="emit('sync', g.p)"
          >
            <i
              class="icon"
              :class="g.p.sync.status === 'running' ? 'icon-spinner icon-spin' : 'icon-refresh'"
            />
          </RcButton>
          <RcButton
            variant="tertiary"
            size="small"
            :aria-label="t('workbench.card.delete', { name: g.p.name })"
            :title="t('workbench.card.delete', { name: g.p.name })"
            @click="emit('remove', g.p)"
          >
            <i class="icon icon-trash" />
          </RcButton>
        </div>
      </div>

      <div
        v-for="x in g.releases"
        :key="x.r.key"
        class="list-row release-row"
        role="row"
        data-testid="workbench-release-row"
      >
        <div
          class="list-cell kind"
          role="cell"
        >
          <span class="kind-chip">{{ x.kind }}</span>
        </div>
        <div
          class="list-cell release"
          role="cell"
        >
          <div>
            <router-link
              class="version"
              :to="projectRoute(g.p.id, 'releases')"
            >
              {{ x.m.title }}
            </router-link>
            <span class="text-muted"> {{ calendarDate(x.m.dueOn) }}</span>
          </div>
          <span
            v-if="x.status.nextText"
            class="text-small next"
          >{{ x.status.nextText }}</span>
        </div>
        <div
          class="list-cell"
          role="cell"
        >
          <span
            class="countdown"
            :class="x.urgency"
            :title="x.when"
            :aria-label="x.when"
            data-testid="workbench-countdown"
          >
            <i
              class="icon"
              :class="x.urgency === 'clear' ? 'icon-checkmark' : x.urgency === 'overdue' ? 'icon-warning' : 'icon-history'"
              aria-hidden="true"
            />
            {{ t('workbench.list.days', { count: Math.abs(x.status.days) }) }}
          </span>
        </div>
        <div
          class="list-cell"
          role="cell"
        >
          <div
            v-if="x.progress !== null"
            class="progress-cell"
            :title="t('workbench.card.milestoneProgress', { closed: x.m.closedIssues, total: x.total })"
          >
            <span
              class="bar"
              role="progressbar"
              :aria-valuenow="x.progress"
              aria-valuemin="0"
              aria-valuemax="100"
              :aria-label="t('workbench.list.progress')"
            ><span :style="{ width: `${ x.progress }%` }" /></span>
            <strong>{{ x.progress }}%</strong>
            <span class="text-muted text-small">{{ t('workbench.releases.open', { count: x.m.openIssues }) }}</span>
          </div>
          <span
            v-else
            class="text-small clear-text"
          ><i class="icon icon-checkmark" /> {{ t('workbench.list.nothingToDo') }}</span>
        </div>
        <div
          class="list-cell"
          role="cell"
        >
          <div
            v-if="x.flow && flow"
            class="readiness"
            data-testid="workbench-release-readiness"
          >
            <WorkflowBar
              :statuses="flow.statuses"
              :counts="x.flow.counts"
            />
            <span class="text-small parts">
              <span
                v-for="part in x.flow.parts"
                :key="part.id"
              ><i
                class="dot"
                :style="{ background: colors[part.id] }"
              />{{ part.name }} {{ num(part.count) }}</span>
            </span>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.project-list {
  overflow-x: auto;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-md);
}

.list-row {
  display: grid;
  grid-template-columns: minmax(240px, 1.6fr) minmax(200px, 2fr) 64px 64px 136px;
  align-items: center;
  min-width: 900px;

  & + & {
    border-top: var(--border-width) solid var(--border);
  }

  // A project's releases belong to it: no line between them
  & + &.release-row {
    border-top-color: transparent;
  }

  &:not(.head):hover {
    background: var(--sortable-table-hover-bg);
  }

  // How close the next release is, along the row's edge

  > div {
    min-width: 0;
    padding: 12px;
  }
}

.list-head {
  background: var(--sortable-table-header-bg);
  color: var(--input-label);
  font-size: 12px;

  > div {
    padding-top: 8px;
    padding-bottom: 8px;
  }
}

.sort {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0;
  background: none;
  border: 0;
  color: inherit;
  cursor: pointer;
  font: inherit;

  &:hover {
    color: var(--body-text);
  }

  &:focus-visible {
    @include focus-outline;
  }
}

.numeric {
  justify-content: flex-end;
  text-align: right;
  font-variant-numeric: tabular-nums;

  strong {
    font-size: 18px;
  }
}

.project {
  display: flex;
  align-items: center;
  gap: 12px;
}

.names {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.name {
  overflow: hidden;
  color: var(--body-text);
  font-size: 16px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.release {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}

.version {
  font-size: 16px;
  font-weight: 700;
}

.countdown {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 8px;
  cursor: default;
  font-variant-numeric: tabular-nums;
  background: var(--sortable-table-header-bg);
  border-radius: 10px;
  font-size: 12px;
  white-space: nowrap;

  &.soon {
    background: var(--warning-banner-bg);
    color: var(--body-text);
  }

  &.clear {
    background: var(--success-banner-bg);
    color: var(--success);
  }

  &.overdue {
    background: var(--error-banner-bg);
    color: var(--error);
    font-weight: 700;
  }
}

.clear-text {
  color: var(--success);
}

.progress-cell {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  gap: 2px 8px;

  .text-small {
    grid-column: 1 / -1;
  }
}

.bar {
  display: block;
  height: 6px;
  overflow: hidden;
  background: var(--border);
  border-radius: 3px;

  span {
    display: block;
    height: 100%;
    background: var(--success);
  }
}

.next {
  color: var(--primary);
}

.readiness {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.parts {
  display: flex;
  flex-wrap: wrap;
  gap: 0 10px;
  color: var(--input-label);

  .dot {
    display: inline-block;
    width: 8px;
    height: 8px;
    margin-right: 4px;
    border-radius: 50%;
  }
}

// A project's releases come below it, indented, and use the whole width
.release-row {
  grid-template-columns: 112px minmax(190px, 1fr) 100px minmax(170px, 0.9fr) minmax(260px, 2.2fr);
}

.release-row > div {
  padding-top: 6px;
  padding-bottom: 6px;
}

.release-row:last-child > div,
.release-row:has(+ .project-row) > div {
  padding-bottom: 12px;
}

.kind {
  padding-left: 40px !important;
}

.kind-chip {
  padding: 1px 8px;
  border: var(--border-width) solid var(--border);
  border-radius: 10px;
  color: var(--input-label);
  font-size: 12px;
}

.name-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.actions {
  display: flex;
  justify-content: flex-end;
  gap: 4px;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
}
</style>
