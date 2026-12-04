/** What a project's card and its row in the list both show. */
import type { Milestone, Project } from '../composables/useBackend';
import type { Translate } from './i18n';
import { relativeTime } from './format';
import { milestoneSteps } from './releases';
import { nextStep, ScheduledStep, utcDate, workingDaysBetween } from './schedule';

export function syncStatus(project: Project, t: Translate): { text: string; icon: string } {
  const s = project.sync;
  let text: string;

  if (!project.tokenOk) {
    text = t('workbench.sync.noToken');
  } else if (s.status === 'running') {
    text = project.cache.complete ? t('workbench.sync.running') : t('workbench.sync.first', { percent: project.cache.progress });
  } else if (s.status === 'never') {
    text = t('workbench.sync.never');
  } else if (s.status === 'error' || s.status === 'partial') {
    text = t('workbench.sync.incomplete');
  } else {
    text = t('workbench.sync.ok', { when: relativeTime(s.finishedAt) });
  }
  let icon = s.message ? 'icon-info text-info' : 'icon-checkmark text-success';

  if (s.status === 'running') {
    icon = 'icon-spinner icon-spin';
  } else if (s.status === 'error' || s.status === 'partial' || !project.tokenOk) {
    icon = 'icon-warning text-warning';
  }

  return { text, icon };
}

export type StepState = 'done' | 'next' | 'later';

export interface ReleaseStatus {
  /** Key dates before the release and the release; none if it only has a release date */
  steps: (ScheduledStep & { state: StepState })[];
  next?: ScheduledStep;
  /** "Code Freeze in 3 working days" */
  nextText: string;
  /** Working days to the release; negative when it is overdue */
  days: number;
}

export function releaseStatus(m: Milestone, t: Translate, now = new Date()): ReleaseStatus {
  const today = utcDate(now);
  const all = milestoneSteps(m);
  const steps = all.length > 1 ? all : [];
  const next = nextStep(steps, today);
  const state = (d: Date): StepState => (d < today ? 'done' : next && d.getTime() === next.date.getTime() ? 'next' : 'later');
  let nextText = '';

  if (next) {
    const days = workingDaysBetween(today, next.date);
    const step = t(`workbench.steps.${ next.key }`);

    nextText = days === 0 ? t('workbench.schedule.today', { step }) : t('workbench.schedule.inDays', { step, count: days });
  }

  return {
    steps: steps.map((s) => ({ ...s, state: state(s.date) })), next, nextText, days: m.dueOn ? workingDaysBetween(today, utcDate(m.dueOn)) : 0
  };
}
