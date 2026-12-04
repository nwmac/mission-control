import { PlanMode, PlanSchedule } from '../composables/useBackend';

/** Schedule steps, in the order they normally happen. */
export type StepKey = 'featureComplete' | 'bugComplete' | 'codeComplete' | 'codeFreeze' | 'release';
/** The dates before a release */
export type KeyStep = Exclude<StepKey, 'release'>;

/** In the order they normally come */
export const STEP_ORDER: StepKey[] = ['featureComplete', 'bugComplete', 'codeComplete', 'codeFreeze', 'release'];

export interface PlanStep {
  key: StepKey;
  /** working days before the release (0 for the release itself) */
  daysBefore: number;
}

export interface ScheduledStep extends PlanStep {
  date: Date;
}

/** The steps a plan defines, latest-first by days before release (release last). */
export function planSteps(plan: PlanSchedule): PlanStep[] {
  const steps: PlanStep[] = plan.mode === 'combined' ? [{ key: 'codeComplete', daysBefore: plan.codeCompleteDays }] : [
    { key: 'featureComplete', daysBefore: plan.featureCompleteDays },
    { key: 'bugComplete', daysBefore: plan.bugCompleteDays },
  ];

  steps.push({ key: 'codeFreeze', daysBefore: plan.codeFreezeDays }, { key: 'release', daysBefore: 0 });

  // Stable sort: most working days before release first.
  return steps
    .map((s, i) => ({ s, i }))
    .sort((a, b) => b.s.daysBefore - a.s.daysBefore || a.i - b.i)
    .map(({ s }) => s);
}

const isWeekend = (d: Date) => d.getUTCDay() === 0 || d.getUTCDay() === 6;

/** Calendar date (UTC midnight) of an ISO timestamp or Date. */
export function utcDate(d: string | Date): Date {
  const x = new Date(d);

  return new Date(Date.UTC(x.getUTCFullYear(), x.getUTCMonth(), x.getUTCDate()));
}

/**
 * The date `n` working days (Mon-Fri) before `release`. 0 returns the release
 * date itself. Public holidays are not taken into account.
 */
export function workingDaysBefore(release: Date, n: number): Date {
  const d = utcDate(release);
  let left = n;

  while (left > 0) {
    d.setUTCDate(d.getUTCDate() - 1);
    if (!isWeekend(d)) {
      left--;
    }
  }

  return d;
}

/** Working days from `from` (exclusive) to `to` (inclusive); negative if `to` is earlier. */
export function workingDaysBetween(from: Date, to: Date): number {
  const a = utcDate(from);
  const b = utcDate(to);
  const sign = b >= a ? 1 : -1;
  const [start, end] = sign > 0 ? [a, b] : [b, a];
  const days = Math.round((end.getTime() - start.getTime()) / 86400000);
  let count = 0;

  for (let i = 1; i <= days; i++) {
    const d = new Date(start);

    d.setUTCDate(d.getUTCDate() + i);
    if (!isWeekend(d)) {
      count++;
    }
  }

  return sign * count;
}

export function schedule(plan: PlanSchedule, release: string | Date): ScheduledStep[] {
  const rel = utcDate(release);

  return planSteps(plan).map((s) => ({ ...s, date: workingDaysBefore(rel, s.daysBefore) }));
}

/** The first step on or after today, or undefined once the release has passed. */
export function nextStep(steps: ScheduledStep[], today: Date = new Date()): ScheduledStep | undefined {
  const t = utcDate(today);

  return steps.find((s) => s.date >= t);
}

export const MODES: PlanMode[] = ['separate', 'combined'];

const DAY_MS = 86400000;

/** Share of a milestone's issues that are closed, 0-100. Rounded down, so 100 means all of them. */
export function percentDone(m: { openIssues: number; closedIssues: number }): number {
  const total = m.openIssues + m.closedIssues;

  return total ? Math.floor((m.closedIssues / total) * 100) : 0;
}

/**
 * How far along an evenly spaced track of steps `today` is, 0-1. Moves in step with the
 * calendar between one step and the next.
 */
export function trackProgress(steps: ScheduledStep[], today: Date): number {
  const t = utcDate(today).getTime();
  const at = steps.map((s) => s.date.getTime());
  const last = at.length - 1;

  if (last < 1 || t <= at[0]) {
    return 0;
  }
  if (t >= at[last]) {
    return 1;
  }
  const i = at.findIndex((x, n) => n < last && t >= x && t < at[n + 1]);

  return (i + (t - at[i]) / (at[i + 1] - at[i])) / last;
}

export interface Axis {
  start: Date;
  end: Date;
  months: { date: Date; left: number; width: number }[];
  /** Position of a date on the axis, 0-100, clamped to it */
  pos: (d: Date) => number;
}

export function axisBetween(start: Date, end: Date): Axis {
  const span = end.getTime() - start.getTime();
  const pos = (d: Date) => Math.min(100, Math.max(0, ((d.getTime() - start.getTime()) / span) * 100));
  const months: Axis['months'] = [];

  for (let m = new Date(Date.UTC(start.getUTCFullYear(), start.getUTCMonth(), 1)); m < end;) {
    const next = new Date(Date.UTC(m.getUTCFullYear(), m.getUTCMonth() + 1, 1));

    months.push({
      date: m, left: pos(m), width: pos(next) - pos(m)
    });
    m = next;
  }

  return {
    start, end, months, pos
  };
}

/** A calendar axis covering all dates, padded on both sides. */
export function timelineAxis(dates: Date[], padDays = 10): Axis {
  const ms = dates.map((d) => utcDate(d).getTime());

  return axisBetween(new Date(Math.min(...ms) - padDays * DAY_MS), new Date(Math.max(...ms) + padDays * DAY_MS));
}
