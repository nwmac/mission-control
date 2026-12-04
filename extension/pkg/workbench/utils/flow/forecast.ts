/** When will it be done? Replays the recent past at random, many times (Monte Carlo). */
import { utcDate, workingDaysBefore, workingDaysBetween } from '../schedule';
import { DAY_S, FlowHistory, LEFT_OUT_POSITION } from './history';

/** Working days of the past that are used */
export const SAMPLE_DAYS = 40;
const MIN_SAMPLE_DAYS = 10;

/** With fewer completed issues than this, a release's own pace says too little */
export const MIN_COMPLETED = 10;
/** With fewer than this there is no forecast at all */
export const MIN_FORECAST = 5;
const RUNS = 4000;
const HORIZON = 520;

export interface Pace {
  /** Issues completed on each working day, oldest first */
  perDay: number[];
  completed: number;
  /** release: only its own issues. project: all, as if everyone worked on this release */
  basis: 'release' | 'project';
}

function paceOf(h: FlowHistory, today: Date, milestone?: string): Omit<Pace, 'basis'> {
  const perDay = new Array(SAMPLE_DAYS).fill(0);

  h.issues.forEach((i) => {
    if (i.closed === null || i.status === LEFT_OUT_POSITION || (milestone !== undefined && i.milestone !== milestone)) {
      return;
    }
    let day = utcDate(new Date(i.closed * 1000));

    // what was finished at a weekend counts for the Friday before
    while ([0, 6].includes(day.getUTCDay())) {
      day = new Date(day.getTime() - DAY_S * 1000);
    }
    // today is not over: it would look like a slow day
    const ago = workingDaysBetween(day, today);

    if (day < today && ago >= 1 && ago <= SAMPLE_DAYS) {
      perDay[SAMPLE_DAYS - ago]++;
    }
  });

  return { perDay, completed: perDay.reduce((a, b) => a + b, 0) };
}

/** How fast the issues of a release have been completed lately. */
export function paceFor(h: FlowHistory, milestone: string, now: Date): Pace {
  // at a weekend, Friday was the last working day
  let today = utcDate(now);

  while ([0, 6].includes(today.getUTCDay())) {
    today = new Date(today.getTime() + DAY_S * 1000);
  }
  const own = paceOf(h, today, milestone);

  if (own.completed >= MIN_COMPLETED) {
    // the days before work on it began say nothing about its pace
    const first = own.perDay.findIndex((n) => n > 0);

    return {
      ...own, perDay: own.perDay.slice(Math.min(first, SAMPLE_DAYS - MIN_SAMPLE_DAYS)), basis: 'release'
    };
  }

  return { ...paceOf(h, today), basis: 'project' };
}

export interface Forecast {
  /** As likely before as after */
  likely: Date;
  /** Done by then in 85 of 100 runs */
  safe: Date;
  /** Share of the runs, 0-100, that are done by the end of a day */
  chanceBy: (date: Date) => number;
}

/** The same numbers give the same forecast every time. */
function random(seed: number) {
  let a = seed;

  return () => {
    a = (a + 0x6D2B79F5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);

    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;

    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export function addWorkingDays(from: Date, n: number): Date {
  let d = utcDate(from);

  for (let left = n; left > 0;) {
    d = new Date(d.getTime() + DAY_S * 1000);
    if (workingDaysBefore(d, 0) && ![0, 6].includes(d.getUTCDay())) {
      left--;
    }
  }

  return d;
}

/**
 * Assumes that no work is added, and that the pace stays the same. Undefined if nothing was
 * completed, or if it would take more than two years.
 */
export function forecast(perDay: number[], remaining: number, now: Date): Forecast | undefined {
  const today = utcDate(now);

  if (remaining <= 0) {
    return {
      likely: today, safe: today, chanceBy: () => 100
    };
  }
  const total = perDay.reduce((a, b) => a + b, 0);

  if (!total || remaining / (total / perDay.length) > HORIZON) {
    return undefined;
  }
  const next = random(remaining * 7919 + total);
  const runs: number[] = [];

  for (let r = 0; r < RUNS; r++) {
    let left = remaining;
    let days = 0;

    while (left > 0 && days < HORIZON * 2) {
      left -= perDay[Math.floor(next() * perDay.length)];
      days++;
    }
    runs.push(days);
  }
  runs.sort((a, b) => a - b);
  const at = (p: number) => addWorkingDays(today, runs[Math.ceil(p * RUNS) - 1]);

  return {
    likely:   at(0.5),
    safe:     at(0.85),
    chanceBy: (date) => {
      const days = workingDaysBetween(today, date);

      return Math.round(runs.filter((d) => d <= days).length / RUNS * 100);
    },
  };
}
