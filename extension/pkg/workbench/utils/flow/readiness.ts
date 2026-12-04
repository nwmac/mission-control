/** How far a release is, from the statuses of its issues and the steps of its plan. */
import type { Milestone, WorkIssue } from '../../composables/useBackend';
import { milestoneSteps } from '../releases';
import { kindOf, LabelRules } from '../reports/history';
import { ScheduledStep, StepKey, utcDate, workingDaysBetween } from '../schedule';
import { isStuck } from '../workflow';
import {
  Forecast, forecast, MIN_FORECAST, Pace, paceFor
} from './forecast';
import { FlowHistory, LEFT_OUT_POSITION, NONE } from './history';

export interface Progress {
  counts: Record<string, number>;
  /** Open issues without a status */
  outside: number;
  total: number;
  finished: number;
  remaining: number;
  notStarted: number;
  /** Done on the board but open, so not really finished */
  stillOpen: number;
  openPrs: number;
}

export function progress(h: FlowHistory, milestone: string): Progress {
  const out: Progress = {
    counts: {}, outside: 0, total: 0, finished: 0, remaining: 0, notStarted: 0, stillOpen: 0, openPrs: h.openPrs[milestone] ?? 0
  };

  h.issues.forEach((i) => {
    if (i.milestone !== milestone || i.status === LEFT_OUT_POSITION) {
      return;
    }
    const s = i.status === NONE ? undefined : h.statuses[i.status];

    out.total++;
    if (s) {
      out.counts[s.id] = (out.counts[s.id] ?? 0) + 1;
    } else {
      out.outside++;
    }
    if (s?.kind === 'done') {
      out.finished++;
      out.stillOpen += Number(i.closed === null);
    } else if (s?.kind === 'waiting') {
      out.notStarted++;
    }
  });
  out.remaining = out.total - out.finished;

  return out;
}

/** Working days before a step in which unstarted work is worth a warning */
export const SOON_DAYS = 5;
/** A forecast below this chance is worth a warning */
export const LOW_CHANCE = 50;

export interface Warning {
  key: 'overdue' | 'stepPassed' | 'stepSoon' | 'chance' | 'outside' | 'stuck' | 'stillOpen';
  count: number;
  step?: StepKey;
  days?: number;
  /** Numbers of the issues, if they are known */
  issues?: number[];
}

export interface Readiness {
  progress: Progress;
  steps: ScheduledStep[];
  pace: Pace;
  forecast?: Forecast;
  /** What the forecast is compared with: code freeze, or the release if that has passed */
  target: ScheduledStep;
  chance?: number;
  warnings: Warning[];
}

/** Which unstarted work a step is too late for. */
function tooLate(step: StepKey, issues: WorkIssue[], rules: LabelRules): WorkIssue[] {
  const bug = (i: WorkIssue) => kindOf(i.labels, rules) === 0;

  switch (step) {
  case 'featureComplete': return issues.filter((i) => !bug(i));
  case 'bugComplete': return issues.filter(bug);
  default: return issues;
  }
}

/** `open`: the project's open issues. */
export function readiness(h: FlowHistory, open: WorkIssue[], milestone: Milestone, rules: LabelRules, now = new Date()): Readiness {
  const today = utcDate(now);
  const date = utcDate(milestone.dueOn as string);
  const steps: ScheduledStep[] = milestoneSteps(milestone);
  const release = steps[steps.length - 1];
  const freeze = steps.find((s) => s.key === 'codeFreeze');
  const target = freeze && freeze.date >= today ? freeze : release;
  const p = progress(h, milestone.title);
  const pace = paceFor(h, milestone.title, now);
  const f = p.remaining && pace.completed < MIN_FORECAST ? undefined : forecast(pace.perDay, p.remaining, now);
  const mine = open.filter((i) => i.milestone === milestone.title && i.state === 'open');
  const kinds = new Map(h.statuses.map((s) => [s.id, s.kind]));
  const waiting = mine.filter((i) => kinds.get(i.status) === 'waiting');
  const warnings: Warning[] = [];

  if (date < today && p.remaining) {
    warnings.push({
      key: 'overdue', count: p.remaining, days: Math.abs(workingDaysBetween(today, date))
    });
  }
  // The latest step that passed, and the next one
  const late = [...steps].reverse().filter((s) => s.key !== 'release' && s.date < today)
    .map((step) => ({ step, issues: tooLate(step.key, waiting, rules) })).find((x) => x.issues.length);
  const next = steps.find((s) => s.date >= today);

  if (late && date >= today) {
    warnings.push({
      key: 'stepPassed', step: late.step.key, count: late.issues.length, issues: late.issues.map((i) => i.number)
    });
  }
  if (next) {
    const days = workingDaysBetween(today, next.date);
    const issues = tooLate(next.key, waiting, rules);

    if (days <= SOON_DAYS && issues.length) {
      warnings.push({
        key: 'stepSoon', step: next.key, days, count: issues.length, issues: issues.map((i) => i.number)
      });
    }
  }
  const chance = f && date >= today ? f.chanceBy(target.date) : undefined;

  if (p.remaining && date >= today && chance !== undefined && chance < LOW_CHANCE) {
    warnings.push({
      key: 'chance', count: chance, step: target.key
    });
  }
  const list = (key: Warning['key'], issues: WorkIssue[]) => {
    if (issues.length) {
      warnings.push({
        key, count: issues.length, issues: issues.map((i) => i.number)
      });
    }
  };

  list('stuck', mine.filter((i) => isStuck(i, h.statuses, now.getTime())));
  list('outside', mine.filter((i) => !i.status && i.reason !== 'leftOut'));
  list('stillOpen', mine.filter((i) => kinds.get(i.status) === 'done'));

  return {
    progress: p, steps, pace, forecast: f, target, chance, warnings
  };
}
