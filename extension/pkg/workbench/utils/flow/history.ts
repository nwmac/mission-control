/** A project's issues and their recorded changes of status: what charts and forecasts use. */
import type { FlowState, WorkflowStatus } from '../../composables/useBackend';

/** As sent by the backend; see internal/api/workflow_history.go */
export interface RawFlowHistory {
  state: FlowState;
  statuses: WorkflowStatus[];
  milestones: string[];
  openPrs: Record<string, number>;
  recordedSince: string | null;
  days: number;
  issues: [number, number, number, number, number, number][];
  changes: [number, number, number][];
  notOnBoard: number;
}

export interface FlowIssue {
  number: number;
  /** Unix seconds */
  created: number;
  closed: number | null;
  milestone: string;
  /** Position in the list of statuses: NONE or LEFT_OUT if it is not in the workflow */
  status: number;
  mismatch: boolean;
}

export interface FlowHistory extends Pick<RawFlowHistory, 'state' | 'statuses' | 'openPrs' | 'notOnBoard' | 'days'> {
  issues: FlowIssue[];
  changes: Map<number, { at: number; status: number }[]>;
  /** Since when all changes are known; before that only when issues got their then current status */
  recordedSince: number | null;
}

export const NONE = -1;
export const LEFT_OUT_POSITION = -2;
export const DAY_S = 86400;

export function decodeFlow(raw: RawFlowHistory): FlowHistory {
  const changes: FlowHistory['changes'] = new Map();

  raw.changes.forEach(([n, at, status]) => {
    const list = changes.get(n);

    if (list) {
      list.push({ at, status });
    } else {
      changes.set(n, [{ at, status }]);
    }
  });

  return {
    state:         raw.state,
    statuses:      raw.statuses,
    openPrs:       raw.openPrs,
    notOnBoard:    raw.notOnBoard,
    days:          raw.days,
    recordedSince: raw.recordedSince ? Math.floor(Date.parse(raw.recordedSince) / 1000) : null,
    changes,
    issues:        raw.issues.map(([number, created, closed, milestone, status, mismatch]) => ({
      number, created, closed: closed || null, milestone: raw.milestones[milestone] ?? '', status, mismatch: mismatch === 1
    })),
  };
}

export const kindAt = (h: FlowHistory, position: number) => h.statuses[position]?.kind;

/** The middle value, or any other quantile. */
export function quantile(values: number[], p: number): number | null {
  if (!values.length) {
    return null;
  }
  const s = [...values].sort((a, b) => a - b);
  const i = (s.length - 1) * p;

  return s[Math.floor(i)] + (s[Math.ceil(i)] - s[Math.floor(i)]) * (i % 1);
}

/** What status an issue had from when on. */
export function timeline(h: FlowHistory, i: FlowIssue): { at: number; status: number }[] {
  const done = h.statuses.findIndex((s) => s.kind === 'done');
  const changes = h.changes.get(i.number);
  const steps = changes ? [{ at: i.created, status: h.notOnBoard }, ...changes] : [{ at: i.created, status: i.closed ? h.notOnBoard : i.status }];
  const open = i.closed === null ? steps : steps.filter((s) => s.at < (i.closed as number));

  return i.closed === null || i.status === LEFT_OUT_POSITION ? steps : [...open, { at: i.closed, status: done }];
}

export interface FlowDay {
  /** Unix seconds, the end of the day or now */
  at: number;
  counts: number[];
}

/**
 * How many issues had which status at the end of each day, oldest first. Goes back to when
 * changes were first recorded, at most. Finished work counts if it was finished since then.
 */
export function cumulative(h: FlowHistory, days: number, now = Math.floor(Date.now() / 1000)): FlowDay[] {
  if (h.recordedSince === null) {
    return [];
  }
  const today = Math.floor(now / DAY_S);
  const first = Math.max(today - days, Math.floor(h.recordedSince / DAY_S));
  const out: FlowDay[] = [];

  for (let d = first; d <= today; d++) {
    out.push({ at: Math.min((d + 1) * DAY_S - 1, now), counts: h.statuses.map(() => 0) });
  }
  h.issues.forEach((i) => {
    if (i.closed !== null && i.closed < first * DAY_S) {
      return;
    }
    const steps = timeline(h, i);
    let n = -1;

    out.forEach((day) => {
      while (n + 1 < steps.length && steps[n + 1].at <= day.at) {
        n++;
      }
      const status = steps[n]?.status ?? NONE;

      if (status >= 0) {
        day.counts[status]++;
      }
    });
  });

  return out;
}

export interface Finished {
  number: number;
  /** Unix seconds */
  at: number;
  days: number;
  /** Days with each status, by position; only for cycle time */
  byStatus: number[];
}

/** Days from created to closed. */
export function leadTimes(h: FlowHistory, since: number): Finished[] {
  return h.issues.filter((i) => i.closed !== null && i.closed >= since && i.status !== LEFT_OUT_POSITION).map((i) => ({
    number: i.number, at: i.closed as number, days: ((i.closed as number) - i.created) / DAY_S, byStatus: []
  }));
}

/**
 * Days from when work began to closed. Only issues whose start was seen: what was already
 * being worked on when recording began may have been started long before.
 */
export function cycleTimes(h: FlowHistory, since: number): Finished[] {
  return h.issues.flatMap((i) => {
    const changes = h.changes.get(i.number);

    if (i.closed === null || i.closed < since || i.status === LEFT_OUT_POSITION || !changes || h.recordedSince === null) {
      return [];
    }
    const closed = i.closed;
    const before = kindAt(h, changes[0].status);

    if (changes[0].at < h.recordedSince && before !== 'waiting' && before !== undefined) {
      return [];
    }
    const from = changes.findIndex((c) => kindAt(h, c.status) === 'active' && c.at < closed);

    if (from < 0) {
      return [];
    }
    const steps = changes.slice(from).filter((c) => c.at < closed);
    const byStatus = h.statuses.map(() => 0);

    steps.forEach((c, n) => {
      if (c.status >= 0) {
        byStatus[c.status] += ((steps[n + 1]?.at ?? closed) - c.at) / DAY_S;
      }
    });

    return [{
      number: i.number, at: closed, days: (closed - steps[0].at) / DAY_S, byStatus
    }];
  });
}
