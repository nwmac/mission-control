<script setup lang="ts">
/** One release: countdown, progress and its journey through its key dates. */
import { computed } from 'vue';
import { RcButton } from '@components/RcButton';
import ProgressRing from './ProgressRing.vue';
import { Milestone } from '../composables/useBackend';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { milestoneSteps } from '../utils/releases';
import {
  nextStep, percentDone, trackProgress, utcDate, workingDaysBetween
} from '../utils/schedule';

const props = defineProps<{
  milestone: Milestone;

  editable?: boolean;
  /** Releases to cycle through with arrows, including this one */
  choices?: Milestone[];
}>();

const emit = defineEmits<{ editDate: []; choose: [milestone: Milestone] }>();

const t = useTranslation();
const today = utcDate(new Date());

const release = computed(() => utcDate(props.milestone.dueOn as string));
const days = computed(() => workingDaysBetween(today, release.value));
const overdue = computed(() => release.value < today);
const percent = computed(() => percentDone(props.milestone));
// Just the release is no journey
const steps = computed(() => {
  const all = milestoneSteps(props.milestone);

  return all.length > 1 ? all : [];
});
const next = computed(() => nextStep(steps.value, today));
const fill = computed(() => trackProgress(steps.value, today) * 100);

const position = computed(() => (props.choices ?? []).findIndex((m) => m.number === props.milestone.number));

function cycle(by: number) {
  const all = props.choices ?? [];

  emit('choose', all[(position.value + by + all.length) % all.length]);
}

function state(date: Date) {
  if (date < today) {
    return date.getTime() === release.value.getTime() ? 'missed' : 'passed';
  }

  return next.value?.date.getTime() === date.getTime() ? 'next' : 'later';
}

const when = (date: Date) => date < today && date.getTime() === release.value.getTime() ? t('workbench.releases.missed') : (date < today ? t('workbench.releases.passed') : t('workbench.releases.inDays', { count: workingDaysBetween(today, date) }));
</script>

<template>
  <section
    class="hero"
    data-testid="workbench-release-hero"
  >
    <div class="top">
      <div class="name">
        <div class="eyebrow">
          <slot name="eyebrow">
            {{ overdue ? t('workbench.releases.overdueRelease') : t('workbench.dash.nextRelease') }}
          </slot>
          <div
            v-if="choices && choices.length > 1"
            class="cycle"
          >
            <RcButton
              variant="ghost"
              size="small"
              :aria-label="t('workbench.releases.previousSameDay')"
              :title="t('workbench.releases.previousSameDay')"
              data-testid="workbench-release-previous"
              @click="cycle(-1)"
            >
              <i class="icon icon-chevron-left" />
            </RcButton>
            <span
              class="text-muted"
              aria-live="polite"
            >{{ t('workbench.releases.position', { n: position + 1, count: choices.length }) }}</span>
            <RcButton
              variant="ghost"
              size="small"
              :aria-label="t('workbench.releases.nextSameDay')"
              :title="t('workbench.releases.nextSameDay')"
              data-testid="workbench-release-next"
              @click="cycle(1)"
            >
              <i class="icon icon-chevron-right" />
            </RcButton>
          </div>
        </div>
        <a
          class="version"
          :href="milestone.htmlUrl"
          target="_blank"
          rel="noopener noreferrer"
        >{{ milestone.title }}</a>
        <div class="date">
          {{ calendarDate(milestone.dueOn) }}
          <RcButton
            v-if="editable"
            variant="link"
            size="small"
            :aria-label="t('workbench.releases.changeDate', { name: milestone.title })"
            :title="milestone.dueSource === 'workbench' ? t('workbench.releases.fromWorkbench') : t('workbench.releases.fromGitHub')"
            @click="emit('editDate')"
          >
            <i class="icon icon-edit" />
          </RcButton>
        </div>
      </div>

      <div
        class="countdown"
        :class="{ overdue }"
      >
        <template v-if="days === 0 && !overdue">
          <strong :class="{ words: release.getTime() === today.getTime() }">{{ release.getTime() === today.getTime() ? t('workbench.releases.releaseDay') : 0 }}</strong>
          <span v-if="release.getTime() !== today.getTime()">{{ t('workbench.releases.daysToGo', { count: 0 }) }}</span>
        </template>
        <template v-else>
          <strong>{{ Math.abs(days) }}</strong>
          <span>{{ t(overdue ? 'workbench.releases.overdue' : 'workbench.releases.daysToGo', { count: Math.abs(days) }) }}</span>
        </template>
      </div>

      <div class="done">
        <ProgressRing
          :percent="percent"
          :size="88"
          :label="t('workbench.releases.done', { percent })"
        />
        <div>
          <strong>{{ t('workbench.releases.open', { count: milestone.openIssues }) }}</strong>
          <div class="text-muted">
            {{ t('workbench.releases.closedOf', { closed: milestone.closedIssues, total: milestone.openIssues + milestone.closedIssues }) }}
          </div>
        </div>
      </div>
    </div>

    <ol
      v-if="steps.length"
      class="journey"
      :style="{ '--n': steps.length, '--fill-n': fill / 100 }"
    >
      <li
        v-for="s in steps"
        :key="s.key"
        :class="state(s.date)"
        :aria-current="state(s.date) === 'next' ? 'step' : undefined"
      >
        <span class="node">
          <i
            v-if="state(s.date) === 'passed'"
            class="icon icon-checkmark"
            aria-hidden="true"
          />
        </span>
        <span class="step">{{ t(`workbench.steps.${ s.key }`) }}</span>
        <span class="step-date">{{ calendarDate(s.date, 'weekday') }}</span>
        <span class="step-when">{{ when(s.date) }}</span>
      </li>
    </ol>
  </section>
</template>

<style lang="scss" scoped>
.hero {
  position: relative;
  padding: 20px 24px;
  overflow: hidden;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-lg, 8px);
}

.top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 24px 48px;
}

.name {
  flex: 1;
  min-width: 180px;
}

.eyebrow {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;
  color: var(--input-label);
}

.version {
  display: block;
  margin: 2px 0;
  color: var(--body-text);
  font-size: 28px;
  font-weight: 700;
  line-height: 1.15;
  overflow-wrap: anywhere;
}

.cycle {
  display: flex;
  align-items: center;
  white-space: nowrap;
}

.date {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: 28px;
}

.countdown {
  display: flex;
  align-items: center;
  gap: 12px;

  strong {
    color: var(--primary);
    font-size: 36px;
    line-height: 1;

    // a phrase rather than a number
    &.words {
      font-size: 24px;
    }
  }

  span {
    max-width: 90px;
    line-height: 1.3;
  }

  &.overdue strong {
    color: var(--error);
  }
}

.done {
  display: flex;
  align-items: center;
  gap: 16px;
}

.journey {
  position: relative;
  display: grid;
  grid-template-columns: repeat(var(--n), minmax(0, 1fr));
  margin: 24px 0 0;
  padding: 0;
  list-style: none;

  // Rail and its filled part run between the centres of the first and last step
  &::before,
  &::after {
    content: '';
    position: absolute;
    top: 11px;
    left: calc(50% / var(--n));
    height: 6px;
    border-radius: 3px;
  }

  &::before {
    width: calc(100% - 100% / var(--n));
    background: var(--border);
  }

  &::after {
    width: calc((100% - 100% / var(--n)) * var(--fill-n, 0));
    background: var(--success);
  }

  li {
    z-index: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 2px;
    text-align: center;
  }
}

.node {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  margin-bottom: 8px;
  background: var(--body-bg);
  border: 4px solid var(--border);
  border-radius: 50%;

  .passed & {
    background: var(--success);
    border-color: var(--success);
    color: var(--success-text);
  }

  .missed & {
    border-color: var(--error);
  }

  .next & {
    border-color: var(--primary);
    box-shadow: 0 0 0 6px var(--primary-banner-bg, var(--info-banner-bg));
  }
}

.step {
  font-weight: 700;
}

.step-when {
  color: var(--input-label);
  font-size: 12px;

  .next & {
    color: var(--primary);
    font-weight: 700;
  }

  .missed & {
    color: var(--error);
    font-weight: 700;
  }
}
</style>
