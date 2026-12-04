import {
  History, isArea, kindOf, LabelRules, round1
} from './history';
import { Minor, minorKey, minors, releaseVersion } from './cycles';

export interface DeliveryOptions {
  /** Count work for the release in its milestone, or the one it was closed before */
  mode: 'milestone' | 'window';
  patches: boolean;
  bots: boolean;
  /** Also not-planned issues and unmerged pull requests */
  unmerged: boolean;
}

export interface Delivery {
  m: Minor;
  issues: number;
  prs: number;
  /** Closed issues per kind, see KINDS */
  kinds: number[];
  authors: [string, number][];
  areas: [string, number][];
  p25: number | null;
  median: number | null;
  p75: number | null;
  contributors: number;
  opened: number;
  closedAll: number;
  net: number;
  noMilestone: number;
  weeks: number | null;
}

export function percentile(sorted: number[], p: number): number | null {
  if (!sorted.length) {
    return null;
  }
  const i = (sorted.length - 1) * p;
  const lo = Math.floor(i);

  return sorted[lo] + (sorted[Math.ceil(i)] - sorted[lo]) * (i - lo);
}

const byCount = (m: Map<string, number>) => [...m].sort((a, b) => b[1] - a[1]);
const bump = (m: Map<string, number>, k: string) => m.set(k, (m.get(k) ?? 0) + 1);

/** The work that went into each minor release, oldest first. */
export function delivery(h: History, o: DeliveryOptions, rules: LabelRules): Delivery[] {
  const all = minors(h, false);
  const index = new Map(all.map((m, i) => [m.key, i]));
  const windowOf = (day: number | null) => (day === null ? -1 : all.findIndex((m) => m.start !== null && day > m.start && day <= m.end));
  const agg = all.map((m) => ({
    m, issues: 0, prs: 0, kinds: [0, 0, 0, 0], authors: new Map<string, number>(), areas: new Map<string, number>(), merge: [] as number[], opened: 0, closedAll: 0, noMilestone: 0
  }));

  h.items.forEach((it) => {
    // The backlog always goes by date: unfinished issues have no release
    if (!it.isPr) {
      const oi = windowOf(it.created);
      const ci = it.status === 'o' ? -1 : windowOf(it.closed);

      if (oi >= 0) {
        agg[oi].opened++;
      }
      if (ci >= 0) {
        agg[ci].closedAll++;
      }
    }
    if (it.isPr && !o.bots && it.bot) {
      return;
    }
    const counted = it.isPr ? it.status === 'm' || (o.unmerged && it.status === 'c') : it.status === 'c' || (o.unmerged && it.status === 'n');

    if (!counted) {
      return;
    }
    let idx: number;

    if (o.mode === 'milestone') {
      const v = releaseVersion(it.milestone);

      if (!v) {
        const w = windowOf(it.closed);

        if (w >= 0) {
          agg[w].noMilestone++;
        }

        return;
      }
      if (v.patch !== 0 && !o.patches) {
        return;
      }
      idx = index.get(minorKey(v)) ?? -1;
    } else {
      // Backports to release branches are not new work
      idx = it.isPr && !it.toDefault ? -1 : windowOf(it.closed);
    }
    if (idx < 0) {
      return;
    }
    const a = agg[idx];

    if (it.isPr) {
      a.prs++;
      if (it.author) {
        bump(a.authors, it.author);
      }
      if (it.mergeDays !== null) {
        a.merge.push(it.mergeDays);
      }
    } else {
      a.issues++;
      a.kinds[kindOf(it.labels, rules)]++;
    }
    it.labels.filter((l) => isArea(l, rules)).forEach((l) => bump(a.areas, l));
  });

  return agg.map((a) => {
    a.merge.sort((x, y) => x - y);

    return {
      ...a,
      authors:      byCount(a.authors),
      areas:        byCount(a.areas),
      p25:          percentile(a.merge, 0.25),
      median:       percentile(a.merge, 0.5),
      p75:          percentile(a.merge, 0.75),
      contributors: a.authors.size,
      net:          a.opened - a.closedAll,
      weeks:        a.m.cycleDays ? a.m.cycleDays / 7 : null,
    };
  });
}

/** Without the early releases nothing was counted for, e.g. from before milestones were used. */
export function withWork(all: Delivery[]): Delivery[] {
  const first = all.findIndex((a) => a.issues + a.prs > 0);

  return first > 0 ? all.slice(first) : all;
}

export const perWeek = (a: Delivery | undefined, n: number) => (a?.weeks ? round1(n / a.weeks) : null);
