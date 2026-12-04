<script setup lang="ts">
/** The release schedule across all projects. */
import { computed, nextTick, ref } from 'vue';
import { useShell } from '@shell/apis';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import { RcButton } from '@components/RcButton';
import PanelCard from './PanelCard.vue';
import ReleaseDateDialog from './ReleaseDateDialog.vue';
import ReleaseHero from './ReleaseHero.vue';
import ScheduleChart from './ScheduleChart.vue';
import { Milestone, Project } from '../composables/useBackend';
import { useQuery } from '../composables/useQuery';
import { projectRoute } from '../config/nav';
import { useTranslation } from '../utils/i18n';
import { LEAD_DAYS, PHASE_COLORS } from '../utils/phases';
import {
  allReleases, Focus, focusReleases, FOCUSES, gaps, keyDates, MilestonesByProject, weekOf
} from '../utils/releases';
import { axisBetween, timelineAxis, utcDate, workingDaysBefore } from '../utils/schedule';

const UPCOMING = 8;
const GAP_CHIPS = 6;
const DAY = 86400000;
const RANGES: Record<string, number> = {
  '3m': 91, '6m': 182, '1y': 365
};

const props = defineProps<{ projects: Project[]; milestones: MilestonesByProject }>();
const emit = defineEmits<{ changed: []; edit: [project: Project] }>();

const t = useTranslation();
const shell = useShell();
const today = utcDate(new Date());

const q = useQuery();
const focus = q.choice<Focus>('focus', FOCUSES, 'all');
const range = q.choice('range', ['fit', ...Object.keys(RANGES)] as const, 'fit');
const order = q.choice('order', ['project', 'date'] as const, 'project');

const everything = computed(() => allReleases(props.projects, props.milestones));
const shown = computed(() => focusReleases(everything.value, focus.value, today));
const missing = computed(() => gaps(props.projects, props.milestones, shown.value, focus.value));
const dates = computed(() => keyDates(shown.value, today));
const upcoming = computed(() => dates.value.slice(0, UPCOMING));

const focusOptions = computed(() => FOCUSES.map((value) => ({ value, label: `${ t(`workbench.schedulePage.focus.${ value }`) } (${ focusReleases(everything.value, value, today).length })` })));
const rangeOptions = ['fit', ...Object.keys(RANGES)].map((value) => ({ value, label: t(`workbench.schedulePage.range.${ value }`) }));
const orderOptions = ['project', 'date'].map((value) => ({ value, label: t(`workbench.schedulePage.order.${ value }`) }));

// ---- calendar ----

const start = ref(new Date(weekOf(today).getTime() - 14 * DAY));

const axis = computed(() => {
  const days = RANGES[range.value];

  if (days) {
    return axisBetween(start.value, new Date(start.value.getTime() + days * DAY));
  }

  return timelineAxis([today, ...shown.value.flatMap((r) => [...r.steps.map((s) => s.date), ...(r.planned ? [workingDaysBefore(r.steps[0].date, LEAD_DAYS)] : [])])], 7);
});

function pan(direction: 1 | -1) {
  start.value = weekOf(new Date(start.value.getTime() + direction * Math.round(RANGES[range.value] / 2) * DAY));
}

const reveal = (date: Date) => {
  start.value = new Date(weekOf(date).getTime() - 14 * DAY);
};

// ---- selection ----

const selected = ref('');

function select(key: string) {
  selected.value = selected.value === key ? '' : key;
}

async function show(key: string, date: Date) {
  selected.value = key;
  if (RANGES[range.value] && (date < axis.value.start || date > axis.value.end)) {
    reveal(date);
  }
  await nextTick();
  document.querySelector(`[data-release="${ CSS.escape(key) }"]`)?.scrollIntoView({ block: 'center', behavior: 'smooth' });
}

function editDate(project: Project, milestone: Milestone) {
  shell.modal.open(ReleaseDateDialog, {
    props: {
      projectId: project.id,
      milestone,
      onSaved:   () => emit('changed'),
    },
    width: '560px',
  });
}

const when = (days: number) => {
  if (days < 0) {
    return t('workbench.schedulePage.overdue', { count: -days });
  }

  return t('workbench.releases.inDays', { count: days });
};
</script>

<template>
  <div class="schedule-view">
    <div class="toolbar">
      <div
        role="group"
        :aria-label="t('workbench.schedulePage.focusLabel')"
      >
        <ButtonGroup
          v-model:value="focus"
          :options="focusOptions"
          size="medium"
          data-testid="workbench-focus"
        />
      </div>
      <span class="text-muted">{{ t(`workbench.schedulePage.focusHelp.${ focus }`) }}</span>
    </div>

    <section
      v-if="upcoming.length"
      :aria-label="t('workbench.schedulePage.upcoming')"
    >
      <h3>{{ t('workbench.schedulePage.upcoming') }}</h3>
      <div class="upcoming">
        <button
          v-for="d in upcoming"
          :key="`${ d.release.key }/${ d.step.key }`"
          type="button"
          class="event"
          :class="{ overdue: d.days < 0 || d.step.date < today, now: d.step.date.getTime() === today.getTime() }"
          :style="{ '--phase': PHASE_COLORS[d.step.key] }"
          data-testid="workbench-upcoming"
          @click="show(d.release.key, d.step.date)"
        >
          <span class="event-day">
            <span>{{ d.step.date.toLocaleDateString(undefined, { timeZone: 'UTC', month: 'short' }) }}</span>
            <strong>{{ d.step.date.getUTCDate() }}</strong>
            <span>{{ d.step.date.toLocaleDateString(undefined, { timeZone: 'UTC', weekday: 'short' }) }}</span>
          </span>
          <span class="event-text">
            <strong>{{ t(`workbench.steps.${ d.step.key }`) }}</strong>
            <span
              class="event-release"
              :title="`${ d.release.project.name } ${ d.release.milestone.title }`"
            >
              <span class="clip">{{ d.release.project.name }}</span>
              <span class="event-version">{{ d.release.milestone.title }}</span>
            </span>
            <span class="event-when">{{ d.step.date < today ? when(Math.min(d.days, -1)) : when(d.days) }}</span>
          </span>
        </button>
      </div>
      <p
        v-if="dates.length > upcoming.length"
        class="text-muted text-small"
      >
        {{ t('workbench.schedulePage.more', { count: dates.length - upcoming.length }) }}
      </p>
    </section>

    <PanelCard
      v-if="shown.length"
      :title="t('workbench.schedulePage.calendar')"
      :count="shown.length"
    >
      <template #extra>
        <div class="chart-controls">
          <template v-if="range !== 'fit'">
            <RcButton
              variant="tertiary"
              size="small"
              :aria-label="t('workbench.schedulePage.earlier')"
              @click="pan(-1)"
            >
              <i class="icon icon-chevron-left" />
            </RcButton>
            <RcButton
              variant="tertiary"
              size="small"
              @click="reveal(today)"
            >
              {{ t('workbench.releases.today') }}
            </RcButton>
            <RcButton
              variant="tertiary"
              size="small"
              :aria-label="t('workbench.schedulePage.later')"
              data-testid="workbench-later"
              @click="pan(1)"
            >
              <i class="icon icon-chevron-right" />
            </RcButton>
          </template>
          <ButtonGroup
            v-model:value="range"
            :options="rangeOptions"
            size="small"
            data-testid="workbench-range"
          />
          <ButtonGroup
            v-model:value="order"
            :options="orderOptions"
            size="small"
            data-testid="workbench-order"
          />
        </div>
      </template>

      <ScheduleChart
        :releases="shown"
        :axis="axis"
        :grouped="order === 'project'"
        :selected="selected"
        @select="select"
        @reveal="reveal"
      >
        <template #detail="{ release }">
          <ReleaseHero
            :milestone="release.milestone"
            :editable="true"
            @edit-date="editDate(release.project, release.milestone)"
          >
            <template #eyebrow>
              <router-link :to="projectRoute(release.project.id, 'releases')">
                {{ release.project.name }}
              </router-link>
            </template>
          </ReleaseHero>
        </template>
      </ScheduleChart>
    </PanelCard>
    <div
      v-else
      class="empty"
    >
      <h3>{{ t(everything.length ? 'workbench.schedulePage.noneInFocus' : 'workbench.releases.emptyTitle') }}</h3>
      <p class="text-muted">
        {{ missing.length ? t('workbench.schedulePage.emptyBody') : t('workbench.schedulePage.emptyNoMilestones') }}
      </p>
    </div>

    <PanelCard
      v-if="missing.length"
      :title="t('workbench.schedulePage.gaps')"
    >
      <p class="text-muted">
        {{ t('workbench.schedulePage.gapsHelp') }}
      </p>
      <ul
        class="gaps"
        data-testid="workbench-gaps"
      >
        <li
          v-for="g in missing"
          :key="g.project.id"
        >
          <router-link
            class="clip"
            :to="projectRoute(g.project.id, 'releases')"
          >
            {{ g.project.name }}
          </router-link>
          <span class="chips">
            <RcButton
              v-for="m in g.milestones.slice(0, GAP_CHIPS)"
              :key="m.number"
              variant="secondary"
              size="small"
              :aria-label="t('workbench.releases.changeDate', { name: `${ g.project.name } ${ m.title }` })"
              @click="editDate(g.project, m)"
            >
              <i class="icon icon-plus" />&nbsp;{{ m.title }}
            </RcButton>
            <router-link
              v-if="g.milestones.length > GAP_CHIPS"
              :to="projectRoute(g.project.id, 'releases')"
            >
              {{ t('workbench.schedulePage.moreGaps', { count: g.milestones.length - GAP_CHIPS }) }}
            </router-link>
          </span>
        </li>
      </ul>
    </PanelCard>
  </div>
</template>

<style lang="scss" scoped>
.schedule-view {
  display: flex;
  flex-direction: column;
  gap: var(--gap-lg, 24px);

  h3 {
    margin: 0 0 8px;
  }

  p {
    margin: 8px 0 0;
  }
}

.toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.clip {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.upcoming {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
  gap: 12px;
}

.event {
  display: flex;
  gap: 12px;
  min-width: 0;
  padding: 10px 12px;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-left: 4px solid var(--phase);
  border-radius: var(--border-radius-md);
  color: var(--body-text);
  cursor: pointer;
  font: inherit;
  line-height: 1.35;
  text-align: left;

  &:hover {
    background: var(--sortable-table-hover-bg);
  }

  &:focus-visible {
    @include focus-outline;
  }

  &.overdue {
    border-left-color: var(--error);

    .event-when {
      color: var(--error);
      font-weight: 700;
    }
  }

  &.now .event-when {
    color: var(--primary);
    font-weight: 700;
  }
}

.event-day {
  display: flex;
  flex: 0 0 40px;
  flex-direction: column;
  align-items: center;
  color: var(--input-label);
  font-size: 12px;

  strong {
    color: var(--body-text);
    font-size: 20px;
    line-height: 1.1;
  }
}

.event-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.event-release {
  display: flex;
  gap: 5px;
  min-width: 0;
}

.event-version {
  flex: 0 0 auto;
  max-width: 60%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.event-when {
  color: var(--input-label);
  font-size: 12px;
}

.chart-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.empty {
  padding: 48px 16px;
  border: var(--border-width) dashed var(--border);
  border-radius: var(--border-radius-md);
  text-align: center;
}

.gaps {
  margin: 12px 0 0;
  padding: 0;
  list-style: none;

  li {
    display: grid;
    grid-template-columns: 200px 1fr;
    align-items: center;
    gap: 12px;
    padding: 6px 0;
  }
}

.chips {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
