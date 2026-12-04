<script setup lang="ts">
/** Every scheduled release on one calendar, as coloured phases between its key dates. */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { Milestone } from '../composables/useBackend';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { milestoneSteps } from '../utils/releases';
import { LEAD_DAYS, PHASE_COLORS } from '../utils/phases';
import {
  StepKey, timelineAxis, utcDate, workingDaysBefore, workingDaysBetween
} from '../utils/schedule';

const props = defineProps<{
  milestones: Milestone[];
  selected?: number;
  /** The calendar runs at least to this day, to show the whole of a chosen period */
  until?: Date;
}>();

const emit = defineEmits<{ select: [milestone: Milestone] }>();

const t = useTranslation();
const today = utcDate(new Date());

const raw = computed(() => props.milestones.map((m) => {
  const steps = milestoneSteps(m);

  return {
    m, steps, lead: workingDaysBefore(steps[0].date, LEAD_DAYS)
  };
}));

const axis = computed(() => timelineAxis([today, ...(props.until ? [props.until] : []), ...raw.value.flatMap((r) => [r.lead, ...r.steps.map((s) => s.date)])]));

const rows = computed(() => raw.value.map(({ m, steps, lead }) => {
  const { pos } = axis.value;

  return {
    m,
    phases: steps.map((s, i) => {
      const from = i ? steps[i - 1].date : lead;

      return {
        key:   s.key,
        first: i === 0,
        left:  pos(from),
        width: pos(s.date) - pos(from),
        tip:   `${ t(`workbench.steps.${ s.key }`) }: ${ calendarDate(s.date, 'weekday') }`,
      };
    }),
    end:   pos(steps[steps.length - 1].date),
    // for the card that shows all of its dates
    dates: steps.map((s) => ({
      key:  s.key,
      date: calendarDate(s.date, 'long'),
      past: s.date < today,
      when: s.date.getTime() === today.getTime() ? t('workbench.releases.today') : (s.date > today ? t('workbench.list.inDays', { count: workingDaysBetween(today, s.date) }) : ''),
    })),
  };
}));

type Row = typeof rows.value[number];

/** The card with all of a release's dates, by its marker or its title */
const CARD_WIDTH = 300;
const peek = ref<{ row: Row; left: number; top: number; above: boolean } | null>(null);

function show(row: Row, e: Event) {
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
  const above = r.bottom + 240 > window.innerHeight;
  const left = Math.min(Math.max(r.left + r.width / 2 - CARD_WIDTH / 2, 8), window.innerWidth - CARD_WIDTH - 8);

  peek.value = {
    row, left, top: above ? r.top - 8 : r.bottom + 8, above
  };
}

function hide() {
  peek.value = null;
}

// It is placed on the window, so it would stay behind on scrolling
onMounted(() => window.addEventListener('scroll', hide, true));
onBeforeUnmount(() => window.removeEventListener('scroll', hide, true));

// Releases of different kinds can have different steps
const legend = computed(() => {
  const used = new Set(raw.value.flatMap((r) => r.steps.map((s) => s.key)));

  return (['featureComplete', 'bugComplete', 'codeComplete', 'codeFreeze', 'release'] as StepKey[]).filter((k) => used.has(k));
});
const todayPos = computed(() => axis.value.pos(today));
const monthLabel = (d: Date, width: number) => d.toLocaleDateString(undefined, { timeZone: 'UTC', month: width > 12 ? 'long' : 'short' });
</script>

<template>
  <div class="timeline">
    <div class="track months">
      <div />
      <div class="lane">
        <span
          v-for="m in axis.months"
          :key="m.date.getTime()"
          class="month"
          :style="{ left: `${ m.left }%`, width: `${ m.width }%` }"
        >{{ m.width > 4 ? monthLabel(m.date, m.width) : '' }}</span>
        <span
          class="today-label"
          :style="{ left: `${ todayPos }%` }"
        >{{ t('workbench.releases.today') }}</span>
      </div>
    </div>

    <button
      v-for="r in rows"
      :key="r.m.number"
      type="button"
      class="track release"
      :class="{ selected: r.m.number === selected }"
      :aria-pressed="r.m.number === selected"
      data-testid="workbench-timeline-row"
      @click="emit('select', r.m)"
      @focus="show(r, $event)"
      @blur="hide"
    >
      <span
        class="track-label"
        @mouseenter="show(r, $event)"
        @mouseleave="hide"
      >
        <strong>{{ r.m.title }}</strong>
        <span class="text-muted">{{ calendarDate(r.m.dueOn) }}</span>
      </span>
      <span class="lane">
        <span
          v-for="m in axis.months"
          :key="m.date.getTime()"
          class="gridline"
          :style="{ left: `${ m.left }%` }"
        />
        <span
          v-for="p in r.phases"
          :key="p.key"
          class="phase"
          :class="{ first: p.first }"
          :style="{ left: `${ p.left }%`, width: `${ p.width }%`, '--phase': PHASE_COLORS[p.key] }"
          :title="p.tip"
        />
        <span
          class="flag"
          :style="{ left: `${ r.end }%` }"
          @mouseenter="show(r, $event)"
          @mouseleave="hide"
        />
        <span
          class="today"
          :style="{ left: `${ todayPos }%` }"
        />
      </span>
    </button>

    <Teleport to="body">
      <div
        v-if="peek"
        class="release-card"
        :class="{ above: peek.above }"
        :style="{ left: `${ peek.left }px`, top: `${ peek.top }px`, width: `${ CARD_WIDTH }px` }"
        role="tooltip"
        data-testid="workbench-timeline-card"
      >
        <div class="card-head">
          <strong>{{ peek.row.m.title }}</strong>
          <span class="text-muted">{{ t('workbench.releases.closedOf', { closed: peek.row.m.closedIssues, total: peek.row.m.openIssues + peek.row.m.closedIssues }) }}</span>
        </div>
        <ol>
          <li
            v-for="d in peek.row.dates"
            :key="d.key"
            :class="{ past: d.past, release: d.key === 'release' }"
          >
            <span class="step"><i
              class="swatch"
              :style="{ background: PHASE_COLORS[d.key] }"
            />{{ t(`workbench.steps.${ d.key }`) }}</span>
            <span class="date"><i
              v-if="d.past"
              class="icon icon-checkmark"
            />{{ d.date }}</span>
            <span
              v-if="d.when"
              class="when text-muted"
            >{{ d.when }}</span>
          </li>
        </ol>
      </div>
    </Teleport>

    <div
      v-if="legend.length > 1"
      class="legend text-muted"
    >
      <span
        v-for="key in legend"
        :key="key"
      >
        <i
          class="swatch"
          :style="{ background: PHASE_COLORS[key] }"
        />{{ t('workbench.releases.until', { step: t(`workbench.steps.${ key }`) }) }}
      </span>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.track {
  display: grid;
  grid-template-columns: 140px minmax(0, 1fr);
  align-items: center;
  gap: 16px;
  width: 100%;
  padding: 0 12px;
}

.lane {
  position: relative;
  display: block;
  height: 100%;
}

.months {
  height: 44px;
}

.month {
  position: absolute;
  bottom: 4px;
  padding-left: 6px;
  overflow: hidden;
  color: var(--input-label);
  font-size: 12px;
  white-space: nowrap;
}

.today-label {
  position: absolute;
  top: 0;
  padding: 1px 8px;
  background: var(--primary);
  border-radius: 10px;
  color: var(--primary-text);
  font-size: 12px;
  transform: translateX(-50%);
}

.release {
  height: 64px;
  background: transparent;
  border: 0;
  border-radius: var(--border-radius-md);
  color: var(--body-text);
  cursor: pointer;
  font: inherit;
  line-height: 1.4;
  text-align: left;

  &:hover {
    background: var(--sortable-table-hover-bg);
  }

  &.selected {
    background: var(--sortable-table-selected-bg);
  }

  &:focus-visible {
    @include focus-outline;
  }
}

.track-label {
  display: flex;
  flex-direction: column;
  min-width: 0;

  strong {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.gridline,
.today {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 1px;
  background: var(--border);
}

.today {
  width: 2px;
  margin-left: -1px;
  background: var(--primary);
}

.phase {
  position: absolute;
  top: 20px;
  height: 24px;
  background: var(--phase);
  border-right: 2px solid var(--body-bg);

  &.first {
    border-radius: 12px 0 0 12px;
    mask-image: linear-gradient(to right, transparent, black 70%);
  }
}

.flag {
  position: absolute;
  cursor: default;
  top: 24px;
  width: 16px;
  height: 16px;
  margin-left: -8px;
  background: var(--body-bg);
  border: 4px solid var(--body-text);
  transform: rotate(45deg);
}

.track-label {
  cursor: default;
}

// On the page, over everything but dialogs
.release-card {
  position: fixed;
  z-index: 50;
  padding: 12px 14px;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-md);
  box-shadow: 0 6px 20px var(--shadow, rgba(0, 0, 0, 0.18));
  color: var(--body-text);
  font-size: 13px;
  pointer-events: none;

  &.above {
    transform: translateY(-100%);
  }

  .card-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 8px;
    font-size: 14px;

    .text-muted {
      font-size: 12px;
    }
  }

  ol {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 6px 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: contents;

    &.past .step,
    &.past .date {
      color: var(--input-label);
    }

    &.release .step,
    &.release .date {
      font-weight: 600;
    }
  }

  .step {
    display: flex;
    align-items: center;
  }

  .date {
    text-align: right;
    white-space: nowrap;
  }

  .when {
    grid-column: 1 / 3;
    margin-top: -4px;
    padding-left: 18px;
    font-size: 12px;
  }

  .date .icon {
    margin-right: 6px;
    font-size: 11px;
  }
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 24px;
  margin-top: 16px;
  padding: 0 12px;
  font-size: 12px;
}

.swatch {
  display: inline-block;
  width: 12px;
  height: 12px;
  margin-right: 6px;
  border-radius: 3px;
  vertical-align: -1px;
}
</style>
