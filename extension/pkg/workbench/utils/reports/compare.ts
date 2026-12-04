import { History, isArea, Item, LabelRules } from './history';
import { Minor, minorKey, minors, releaseVersion } from './cycles';

export interface CompareOptions {
  mode: 'milestone' | 'window';
  bots: boolean;
  unmerged: boolean;
}

/** An item counted for a release, with the day of the release's cycle it was closed on. */
export interface Counted { it: Item; day: number }

/** Releases that can be compared: those with a known start. */
export const comparable = (h: History) => minors(h, true).filter((m) => m.start !== null);

export function collect(h: History, m: Minor, o: CompareOptions): Counted[] {
  const start = m.start as number;

  return h.items.filter((it) => {
    if (it.closed === null || (it.isPr && !o.bots && it.bot)) {
      return false;
    }
    if (!(it.isPr ? it.status === 'm' || (o.unmerged && it.status === 'c') : it.status === 'c' || (o.unmerged && it.status === 'n'))) {
      return false;
    }
    if (o.mode === 'milestone') {
      const v = releaseVersion(it.milestone);

      return !!v && v.patch === 0 && minorKey(v) === m.key;
    }

    return !(it.isPr && !it.toDefault) && it.closed > start && it.closed <= m.end;
  })
    // Milestoned work closed before the cycle began counts as day 0
    .map((it) => ({ it, day: Math.max(0, (it.closed as number) - start) }));
}

export interface Metric { id: string; label: string; test: (it: Item) => boolean }

/** Issues, pull requests, and issues with each tracked label. */
export function metrics(rules: LabelRules): Metric[] {
  return [
    {
      id: 'issues', label: '', test: (it) => !it.isPr
    },
    {
      id: 'prs', label: '', test: (it) => it.isPr
    },
    ...rules.trackedLabels.map((label) => ({
      id: `label:${ label }`, label, test: (it: Item) => !it.isPr && it.labels.includes(label)
    })),
  ];
}

export const count = (list: Counted[], test: (it: Item) => boolean, upTo = Infinity) => list.reduce((n, x) => n + (x.day <= upTo && test(x.it) ? 1 : 0), 0);

/** Keeps the charts readable when a few items close long after the release. */
export const lastDayShown = (a: Minor, b: Minor) => Math.max(a.cycleDays as number, b.cycleDays as number) + 28;

/** Running total per day of the cycle; null after the last day with something to show. */
export function burnUp(list: Counted[], m: Minor, metric: Metric, maxDay: number): (number | null)[] {
  const perDay = new Array<number>(maxDay + 1).fill(0);
  let last = 0;

  list.filter((x) => metric.test(x.it)).forEach((x) => {
    last = Math.max(last, x.day);
    if (x.day <= maxDay) {
      perDay[x.day]++;
    }
  });
  const days = m.cycleDays as number;
  const stop = m.inProgress ? days : Math.min(maxDay, Math.max(days, last));
  let run = 0;

  return perDay.map((n, d) => {
    run += n;

    return d > stop ? null : run;
  });
}

export function weekly(list: Counted[], m: Minor, metric: Metric, maxDay: number): (number | null)[] {
  const out = new Array<number>(Math.floor(maxDay / 7) + 1).fill(0);

  list.filter((x) => x.day <= maxDay && metric.test(x.it)).forEach((x) => out[Math.floor(x.day / 7)]++);
  const stop = m.inProgress ? Math.floor(m.end - (m.start as number)) / 7 : Infinity;

  return out.map((n, i) => (i > Math.floor(stop) ? null : n));
}

export interface Change { name: string; b: number; a: number }

/** Areas whose numbers differ most between the two releases. */
export function areaChanges(b: Counted[], a: Counted[], rules: LabelRules): Change[] {
  const rows = new Map<string, Change>();
  const tally = (list: Counted[], side: 'a' | 'b') => list.forEach((x) => x.it.labels.filter((l) => isArea(l, rules)).forEach((name) => {
    const r = rows.get(name) ?? {
      name, a: 0, b: 0
    };

    r[side]++;
    rows.set(name, r);
  }));

  tally(b, 'b');
  tally(a, 'a');

  return [...rows.values()].sort((p, q) => Math.abs(q.b - q.a) - Math.abs(p.b - p.a) || q.b - p.b).slice(0, 10);
}

/** How closed issues with a label split over bugs, enhancements and the rest. */
export function overlap(list: Counted[], label: string, kinds: string[]): { kind: string; with: number; without: number }[] {
  const issues = list.filter((x) => !x.it.isPr);
  const split = (kind: string, items: Counted[]) => {
    const n = items.filter((x) => x.it.labels.includes(label)).length;

    return {
      kind, with: n, without: items.length - n
    };
  };

  return [
    ...kinds.map((k) => split(k, issues.filter((x) => x.it.labels.includes(k)))),
    split('', issues.filter((x) => !kinds.some((k) => x.it.labels.includes(k)))),
    split('*', issues),
  ];
}
