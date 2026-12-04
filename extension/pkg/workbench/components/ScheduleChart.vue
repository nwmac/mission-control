<script setup lang="ts">
/** Releases of many projects on one calendar. The selected one expands in place. */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { projectRoute } from '../config/nav';
import { calendarDate, initials } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { LEAD_DAYS, PHASE_COLORS } from '../utils/phases';
import { busyWeeks, Release } from '../utils/releases';
import {
  Axis, nextStep, percentDone, StepKey, utcDate, workingDaysBefore, workingDaysBetween
} from '../utils/schedule';

const props = defineProps<{
  releases: Release[];
  axis: Axis;
  grouped: boolean;
  selected: string;
}>();

const emit = defineEmits<{ select: [key: string]; reveal: [date: Date] }>();

const t = useTranslation();
const today = utcDate(new Date());

// Dates are only drawn where they fit, so the real width matters
const DATE_PX = 46;
const lane = ref<HTMLElement | null>(null);
const laneWidth = ref(800);
const observer = new ResizeObserver(([e]) => {
  laneWidth.value = e.contentRect.width || laneWidth.value;
});
const px = (percent: number) => (percent / 100) * laneWidth.value;

onMounted(() => lane.value && observer.observe(lane.value));
onBeforeUnmount(() => observer.disconnect());

const todayPos = computed(() => (today >= props.axis.start && today <= props.axis.end ? props.axis.pos(today) : undefined));

function row(r: Release) {
  const { pos, start, end } = props.axis;
  const first = r.steps[0].date;
  const from = r.planned ? workingDaysBefore(first, LEAD_DAYS) : r.date;
  const next = nextStep(r.steps, today);
  const overdue = r.date < today;
  // no room right of the flag: its date goes below, where the last step's date would be
  const flagLeft = px(100 - pos(r.date)) < DATE_PX + 14;
  let status = '';

  if (overdue) {
    status = t('workbench.schedulePage.overdue', { count: -workingDaysBetween(today, r.date) });
  } else if (next) {
    status = t('workbench.schedulePage.nextStep', { step: t(`workbench.stepsShort.${ next.key }`), count: workingDaysBetween(today, next.date) });
  }

  return {
    r,
    overdue,
    status,
    percent: r.milestone.openIssues + r.milestone.closedIssues ? `${ percentDone(r.milestone) }%` : '',
    phases:  r.planned ? r.steps.map((s, i) => {
      const left = pos(i ? r.steps[i - 1].date : from);
      const width = pos(s.date) - left;
      const blocked = flagLeft && px(pos(r.date) - pos(s.date)) < DATE_PX;

      return {
        key:   s.key,
        first: i === 0 && from >= start,
        past:  s.date < today,
        left,
        width,
        date:  s.key !== 'release' && s.date >= start && s.date <= end && px(width) >= DATE_PX && !blocked ? calendarDate(s.date, 'day') : '',
        tip:   r.steps.map((x) => `${ t(`workbench.steps.${ x.key }`) }: ${ calendarDate(x.date, 'long') }`).join('\n'),
      };
    }) : [],
    flagLeft,
    flag:   r.date >= start && r.date <= end ? pos(r.date) : undefined,
    before: r.date < start,
    after:  from > end,
  };
}

interface Group { id: string; title: string; rows: ReturnType<typeof row>[] }

const groups = computed<Group[]>(() => {
  if (!props.grouped) {
    return [{
      id: '', title: '', rows: props.releases.map(row)
    }];
  }
  const out = new Map<string, Group>();

  props.releases.forEach((r) => {
    const g = out.get(r.project.id) ?? {
      id: r.project.id, title: r.project.name, rows: []
    };

    g.rows.push(row(r));
    out.set(r.project.id, g);
  });

  return [...out.values()].sort((a, b) => a.title.localeCompare(b.title));
});

const weeks = computed(() => {
  const { pos, start, end } = props.axis;
  const visible = busyWeeks(props.releases).filter((w) => w.end > start && w.start < end);
  const max = Math.max(1, ...visible.map((w) => w.items.length));

  return visible.map((w) => ({
    key:   w.start.getTime(),
    left:  pos(w.start),
    width: pos(w.end) - pos(w.start),
    count: w.items.length,
    level: 0.15 + 0.5 * (w.items.length / max),
    clash: w.releases > 1,
    tip:   [
      t('workbench.schedulePage.week', { date: calendarDate(w.start, 'long') }),
      ...w.items.sort((a, b) => a.step.date.getTime() - b.step.date.getTime()).map(({ release: r, step: s }) => `${ calendarDate(s.date, 'weekday') }: ${ r.project.name } ${ r.milestone.title } ${ t(`workbench.steps.${ s.key }`) }`),
    ].join('\n'),
  }));
});

const legend = computed(() => {
  const used = new Set(props.releases.filter((r) => r.planned).flatMap((r) => r.steps.map((s) => s.key)));

  return (['featureComplete', 'bugComplete', 'codeComplete', 'codeFreeze', 'release'] as StepKey[]).filter((k) => used.has(k));
});

const monthLabel = (d: Date, width: number, i: number) => d.toLocaleDateString(undefined, {
  timeZone: 'UTC', month: width >= 90 ? 'long' : 'short', ...(width >= 120 && (i === 0 || d.getUTCMonth() === 0) ? { year: 'numeric' } : {})
});
</script>

<template>
  <div
    class="chart"
    :class="{ wide: !grouped }"
  >
    <div class="line months">
      <div />
      <div
        ref="lane"
        class="lane"
      >
        <span
          v-for="(m, i) in axis.months"
          :key="m.date.getTime()"
          class="month"
          :style="{ left: `${ m.left }%`, width: `${ m.width }%` }"
        >{{ px(m.width) >= 40 ? monthLabel(m.date, px(m.width), i) : '' }}</span>
        <span
          v-if="todayPos !== undefined"
          class="today-label"
          :style="{ left: `${ todayPos }%` }"
        >{{ t('workbench.releases.today') }}</span>
      </div>
    </div>

    <div
      v-if="releases.length > 1"
      class="line weeks"
      data-testid="workbench-busy-weeks"
    >
      <div
        class="text-muted text-small"
        :title="t('workbench.schedulePage.busyHelp')"
      >
        {{ t('workbench.schedulePage.busy') }}
      </div>
      <div class="lane">
        <span
          v-for="w in weeks"
          :key="w.key"
          class="week"
          :class="{ clash: w.clash }"
          :style="{ left: `${ w.left }%`, width: `${ w.width }%`, '--level': w.level }"
          :title="w.tip"
        ><span>{{ px(w.width) >= 14 && w.count > 1 ? w.count : '' }}</span></span>
        <span
          v-if="todayPos !== undefined"
          class="today"
          :style="{ left: `${ todayPos }%` }"
        />
      </div>
    </div>

    <section
      v-for="g in groups"
      :key="g.id"
      class="group"
    >
      <div
        v-if="g.title"
        class="line group-head"
      >
        <router-link
          class="group-name"
          :to="projectRoute(g.id, 'releases')"
        >
          <span
            class="group-badge"
            aria-hidden="true"
          >{{ initials(g.title) }}</span>
          <span class="clip">{{ g.title }}</span>
        </router-link>
        <div class="lane">
          <span
            v-if="todayPos !== undefined"
            class="today"
            :style="{ left: `${ todayPos }%` }"
          />
        </div>
      </div>

      <div
        v-for="x in g.rows"
        :key="x.r.key"
        :data-release="x.r.key"
        class="entry"
        :class="{ selected: x.r.key === selected }"
      >
        <button
          type="button"
          class="line release-line"
          :aria-expanded="x.r.key === selected"
          data-testid="workbench-schedule-row"
          @click="emit('select', x.r.key)"
        >
          <span class="release-label">
            <span class="release-title">
              <strong
                v-if="!grouped"
                class="clip"
                :title="x.r.project.name"
              >{{ x.r.project.name }}</strong>
              <strong :class="grouped ? 'clip' : 'version'">{{ x.r.milestone.title }}</strong>
              <span
                v-if="x.r.kind !== 'other'"
                class="kind"
                :class="x.r.kind"
              >{{ t(`workbench.schedulePage.kinds.${ x.r.kind }`) }}</span>
            </span>
            <span
              class="text-small clip"
              :class="x.overdue ? 'text-error' : 'text-muted'"
            >{{ x.status }}</span>
          </span>

          <span class="lane">
            <span
              v-for="m in axis.months"
              :key="m.date.getTime()"
              class="gridline"
              :style="{ left: `${ m.left }%` }"
            />
            <template
              v-for="p in x.phases"
              :key="p.key"
            >
              <span
                v-if="p.width > 0"
                class="phase"
                :class="{ first: p.first, past: p.past }"
                :style="{ left: `${ p.left }%`, width: `${ p.width }%`, '--phase': PHASE_COLORS[p.key] }"
                :title="p.tip"
              />
              <span
                v-if="p.date"
                class="step-date"
                :style="{ left: `${ p.left }%`, width: `${ p.width }%` }"
              ><span>{{ p.date }}</span></span>
            </template>
            <span
              v-if="todayPos !== undefined"
              class="today"
              :style="{ left: `${ todayPos }%` }"
            />
            <template v-if="x.flag !== undefined">
              <span
                class="flag"
                :class="{ overdue: x.overdue }"
                :style="{ left: `${ x.flag }%` }"
                :title="`${ t('workbench.steps.release') }: ${ calendarDate(x.r.date, 'long') }`"
              />
              <span
                class="flag-date"
                :class="{ left: x.flagLeft }"
                :style="{ left: `${ x.flag }%` }"
              >{{ calendarDate(x.r.date, 'day') }}</span>
            </template>
            <span
              v-if="x.before || x.after"
              class="offscreen"
              :class="{ after: x.after }"
              @click.stop="emit('reveal', x.r.steps[0].date)"
            >
              <i
                class="icon"
                :class="x.before ? 'icon-chevron-left' : 'icon-chevron-right'"
              />
              {{ calendarDate(x.r.date) }}
            </span>
          </span>

          <span
            class="percent text-muted"
            :title="t('workbench.releases.open', { count: x.r.milestone.openIssues })"
          >{{ x.percent }}</span>
        </button>
        <div
          v-if="x.r.key === selected"
          class="detail"
        >
          <slot
            name="detail"
            :release="x.r"
          />
        </div>
      </div>
    </section>

    <div
      v-if="legend.length"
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
      <span><i class="swatch diamond" />{{ t('workbench.steps.release') }}</span>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.chart.wide {
  --label: 300px;
}

.line {
  display: grid;
  grid-template-columns: var(--label, 220px) minmax(0, 1fr) 44px;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 0 8px;
}

.lane {
  position: relative;
  display: block;
  height: 100%;
}

.clip {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
  pointer-events: none;
}

.weeks {
  height: 28px;
}

.week {
  position: absolute;
  top: 4px;
  bottom: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 3px;
  font-size: 11px;

  &::before {
    content: '';
    position: absolute;
    inset: 0 1px;
    background: var(--primary);
    border-radius: 3px;
    opacity: var(--level);
  }

  // more than one release in the same week
  &.clash::before {
    background: var(--warning);
    opacity: 0.75;
  }

  span {
    position: relative;
    font-weight: 700;
  }
}

.group + .group {
  border-top: var(--border-width) solid var(--border);
}

.group-head {
  height: 44px;
}

.group-name {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  color: var(--body-text);
  font-size: 16px;
}

.group-badge {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  background: var(--primary);
  border-radius: var(--border-radius);
  color: var(--primary-text);
  font-size: 12px;
  font-weight: 700;
}

.entry.selected {
  background: var(--sortable-table-selected-bg);
  border-radius: var(--border-radius-md);
}

.release-line {
  height: 56px;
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

  &:focus-visible {
    @include focus-outline;
  }
}

.release-label {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.release-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.kind {
  flex: 0 0 auto;
  padding: 0 7px;
  border: var(--border-width) solid var(--border);
  border-radius: 10px;
  color: var(--input-label);
  font-size: 11px;
  line-height: 16px;

  &.major {
    background: var(--primary);
    border-color: var(--primary);
    color: var(--primary-text);
  }

  &.minor {
    border-color: var(--primary);
    color: var(--primary);
  }
}

.phase {
  position: absolute;
  top: 12px;
  height: 18px;
  background: var(--phase);
  border-right: 2px solid var(--body-bg);

  &.first {
    border-radius: 9px 0 0 9px;
    mask-image: linear-gradient(to right, transparent, black 70%);
  }

  &.past {
    opacity: 0.4;
  }
}

.step-date,
.flag-date {
  position: absolute;
  z-index: 1;
  top: 33px;
  overflow: hidden;
  color: var(--input-label);
  font-size: 11px;
  line-height: 14px;
  text-align: right;
  white-space: nowrap;
}

.step-date span {
  // keeps the date readable where the today line crosses it
  position: relative;
  z-index: 1;
  padding: 0 2px;
  background: var(--body-bg);
  border-radius: 3px;
}

.version {
  flex: 0 0 auto;
  white-space: nowrap;
}

.flag-date {
  top: 14px;
  margin-left: 14px;
  color: var(--body-text);
  font-weight: 700;

  &.left {
    top: 33px;
    margin-left: 0;
    transform: translateX(-100%);
  }
}

.flag {
  position: absolute;
  top: 14px;
  width: 14px;
  height: 14px;
  margin-left: -7px;
  background: var(--body-bg);
  border: 4px solid var(--body-text);
  transform: rotate(45deg);

  &.overdue {
    border-color: var(--error);
  }
}

.offscreen {
  position: absolute;
  top: 10px;
  left: 4px;
  padding: 1px 8px;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: 10px;
  color: var(--link);
  font-size: 12px;

  &.after {
    right: 4px;
    left: auto;
  }
}

.percent {
  text-align: right;
}

.detail {
  padding: 0 8px 8px;
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 24px;
  margin-top: 16px;
  padding: 0 8px;
  font-size: 12px;
}

.swatch {
  display: inline-block;
  width: 12px;
  height: 12px;
  margin-right: 6px;
  border-radius: 3px;
  vertical-align: -1px;

  &.diamond {
    width: 10px;
    height: 10px;
    border: 3px solid var(--body-text);
    border-radius: 0;
    transform: rotate(45deg);
  }
}
</style>
