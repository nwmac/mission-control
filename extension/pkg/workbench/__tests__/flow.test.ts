import type {
  Milestone, Move, Project, ProjectFlow, ReleasePlan, WorkflowStatus, WorkIssue
} from '../composables/useBackend';
import { addWorkingDays, forecast, paceFor, SAMPLE_DAYS } from '../utils/flow/forecast';
import {
  cumulative, cycleTimes, decodeFlow, leadTimes, quantile, RawFlowHistory
} from '../utils/flow/history';
import { progress, readiness } from '../utils/flow/readiness';
import {
  allRefs, asMarkdown, health, overLimits, sinceTime, standup, workload
} from '../utils/flow/views';
import { DEFAULT_RULES } from '../utils/reports/history';
import { schedule } from '../utils/schedule';

const statuses: WorkflowStatus[] = [
  {
    id: 'triage', name: 'Triage', kind: 'waiting'
  }, {
    id: 'backlog', name: 'Backlog', kind: 'waiting'
  }, {
    id: 'working', name: 'Working', kind: 'active', limit: 1
  },
  {
    id: 'qa', name: 'QA', kind: 'active'
  }, {
    id: 'done', name: 'Done', kind: 'done'
  },
];
const sec = (s: string) => Date.parse(s.length > 10 ? s : `${ s }T12:00:00Z`) / 1000;
const raw = (more: Partial<RawFlowHistory>): RawFlowHistory => ({
  state: 'ok', statuses, milestones: ['v2.16.0', 'v2.17.0'], openPrs: { 'v2.16.0': 3 }, recordedSince: '2026-11-23T00:00:00Z', days: 365, issues: [], changes: [], notOnBoard: -1, ...more
});
const NOW = sec('2026-11-27'); // a Friday

describe('cumulative flow', () => {
  const h = decodeFlow(raw({
    issues: [
      [1, sec('2026-01-01'), 0, 0, 3, 0], // moves
      [2, sec('2026-01-01'), sec('2026-11-25'), 0, 4, 0], // gets closed
      [3, sec('2026-01-01'), sec('2026-11-01'), 0, 4, 0], // closed before
      [4, sec('2026-11-26'), 0, 0, 0, 0], // no change known, created later
      [5, sec('2026-01-01'), 0, 0, -2, 0], // left out
    ],
    changes: [[1, sec('2026-11-01'), 1], [1, sec('2026-11-24'), 2], [1, sec('2026-11-26'), 3], [2, sec('2026-10-01'), 2]],
  }));

  it('follows every issue', () => expect(cumulative(h, 30, NOW).map((d) => d.counts.join(''))).toStrictEqual(['01100', '00200', '00101', '10011', '10011']));
  it('starts with the window', () => expect(cumulative(h, 1, NOW)).toHaveLength(2));
  it('does not count what was finished before the window', () => expect(cumulative(h, 1, NOW)[1].counts).toStrictEqual([1, 0, 0, 1, 0]));
  it('ends now', () => expect(cumulative(h, 30, NOW)[4].at).toBe(NOW));
  it('is empty without recorded changes', () => expect(cumulative({ ...h, recordedSince: null }, 30, NOW)).toStrictEqual([]));
});

describe('times', () => {
  const h = decodeFlow(raw({
    issues: [
      [1, sec('2026-11-01'), sec('2026-11-27'), 0, 4, 0], [2, sec('2026-11-01'), sec('2026-11-27'), 0, 4, 0], [3, sec('2026-11-20'), sec('2026-11-27'), 0, 4, 0],
      [4, sec('2026-11-01'), sec('2026-11-27'), 0, 4, 0], [5, sec('2026-11-24'), sec('2026-11-27'), 0, 4, 0], [6, sec('2026-11-01'), sec('2026-11-27'), 0, -2, 0], [7, sec('2026-11-01'), 0, 0, 2, 0],
    ],
    changes: [
      [1, sec('2026-11-10'), 1], [1, sec('2026-11-24'), 2], [1, sec('2026-11-25'), 3], [1, sec('2026-11-26'), 2], // back from QA
      [2, sec('2026-11-10'), 2], [2, sec('2026-11-25'), 3], // was already being worked on
      [4, sec('2026-11-10'), 1], // straight from the backlog to closed
      [5, sec('2026-11-25'), 2], [5, sec('2026-11-28'), 4], // put on the board later; board updated after closing
      [6, sec('2026-11-25'), 2],
    ],
  }));

  it('cycle time needs a start that was seen', () => expect(cycleTimes(h, 0).map((c) => [c.number, c.days, c.byStatus])).toStrictEqual([[1, 3, [0, 0, 2, 1, 0]], [5, 2, [0, 0, 2, 0, 0]]]));
  it('lead time does not', () => expect(leadTimes(h, 0).map((c) => c.days)).toStrictEqual([26, 26, 7, 26, 3]));
  it('looks at the period', () => expect([...cycleTimes(h, sec('2026-11-28')), ...leadTimes(h, sec('2026-11-28'))]).toStrictEqual([]));
  it('finds quantiles', () => expect([quantile([], 0.5), quantile([3, 1], 0.5), quantile([1, 2, 3, 4, 5], 0.85)]).toStrictEqual([null, 2, 4.4]));
});

describe('forecast', () => {
  const friday = new Date('2026-11-27T15:00:00Z');
  const iso = (d?: Date) => d?.toISOString().slice(0, 10);

  it('is exact when the pace is constant', () => {
    const f = forecast([2], 10, friday);

    expect([iso(f?.likely), iso(f?.safe)]).toStrictEqual(['2026-12-04', '2026-12-04']);
    expect([f?.chanceBy(new Date('2026-12-03')), f?.chanceBy(new Date('2026-12-04'))]).toStrictEqual([0, 100]);
  });
  it('knows the odds', () => {
    // one issue, done on any day with a chance of 1 in 2
    const f = forecast([0, 1], 1, friday);

    expect(Math.abs((f?.chanceBy(new Date('2026-11-30')) ?? 0) - 50)).toBeLessThan(4);
    expect(Math.abs((f?.chanceBy(new Date('2026-12-01')) ?? 0) - 75)).toBeLessThan(4);
    expect(iso(f?.safe)).toBe('2026-12-02'); // 87.5% on the third day
  });
  it('is the same every time', () => expect(iso(forecast([0, 1, 3, 0, 2], 40, friday)?.safe)).toBe(iso(forecast([0, 1, 3, 0, 2], 40, friday)?.safe)));
  it('has none without any progress, or far in the future', () => {
    expect(forecast([0, 0], 5, friday)).toBeUndefined();
    expect(forecast([0, 1], 5000, friday)).toBeUndefined();
  });
  it('is done when nothing is left', () => expect(forecast([], 0, friday)?.chanceBy(friday)).toBe(100));
  it('skips weekends', () => expect([iso(addWorkingDays(friday, 1)), iso(addWorkingDays(new Date('2026-11-28'), 1))]).toStrictEqual(['2026-11-30', '2026-11-30']));

  const closed = (n: number, day: string, milestone = 0): RawFlowHistory['issues'][number] => [n, sec('2026-01-01'), sec(day), milestone, 4, 0];

  it('takes the release\'s own pace', () => {
    const h = decodeFlow(raw({ issues: [...Array.from({ length: 9 }, (_, n) => closed(n, '2026-11-26')), closed(20, '2026-11-22'), closed(21, '2026-11-27'), closed(22, '2026-11-25', 1)] }));
    const p = paceFor(h, 'v2.16.0', friday);

    // 22 November is a Sunday and counts for Friday 20th; today does not count
    expect([p.basis, p.completed, p.perDay.length]).toStrictEqual(['release', 10, 10]);
    expect(p.perDay.slice(-5)).toStrictEqual([1, 0, 0, 0, 9]);
  });
  it('or else the project\'s', () => {
    const p = paceFor(decodeFlow(raw({ issues: [closed(1, '2026-11-26'), closed(2, '2026-11-25', 1), closed(3, '2026-01-25', 1)] })), 'v2.16.0', friday);

    expect([p.basis, p.completed, p.perDay.length]).toStrictEqual(['project', 2, SAMPLE_DAYS]);
  });
  it('works at weekends', () => {
    const h = decodeFlow(raw({ issues: [closed(1, '2026-11-27'), closed(2, '2026-11-28')] }));

    expect(paceFor(h, '', new Date('2026-11-29T10:00:00Z')).completed).toBe(2);
    expect(paceFor(h, '', new Date('2026-11-30T10:00:00Z')).perDay[SAMPLE_DAYS - 1]).toBe(2);
  });
});

const issue = (number: number, status: string, more: Partial<WorkIssue> = {}): WorkIssue => ({
  number, title: `issue ${ number }`, state: 'open', author: 'a', assignees: [], labels: [], milestone: 'v2.16.0', htmlUrl: `u${ number }`, status, since: '2026-11-25T00:00:00Z', createdAt: '2026-01-01T00:00:00Z', ...more
});

describe('readiness', () => {
  const plan = {
    mode: 'separate', featureCompleteDays: 10, bugCompleteDays: 5, codeCompleteDays: 0, codeFreezeDays: 2, overrides: {}
  } as unknown as ReleasePlan;
  const ms = (dueOn: string) => ({ title: 'v2.16.0', dueOn: `${ dueOn }T00:00:00Z` }) as Milestone;
  const h = decodeFlow(raw({ issues: [[1, 0, 0, 0, 1, 0], [2, 0, 0, 0, 2, 0], [3, 0, sec('2026-11-01'), 0, 4, 0], [4, 0, 0, 0, 4, 1], [5, 0, 0, 0, -1, 0], [6, 0, 0, 0, -2, 0], [7, 0, 0, 1, 1, 0]] }));
  const now = new Date('2026-11-27T10:00:00Z');
  // a milestone whose key dates the plan filled in
  const planned = (due: string, p?: ReleasePlan) => ({ ...ms(due), steps: p ? Object.fromEntries(schedule(p, `${ due }T00:00:00Z`).filter((x) => x.key !== 'release').map((x) => [x.key, x.date.toISOString()])) : undefined }) as Milestone;
  const keys = (due: string, open: WorkIssue[], p?: ReleasePlan) => readiness(h, open, planned(due, p), DEFAULT_RULES, now).warnings.map((w) => `${ w.key }:${ w.step ?? '' }:${ w.count }`);

  it('counts', () => expect(progress(h, 'v2.16.0')).toStrictEqual({
    counts: {
      backlog: 1, working: 1, done: 2
    },
    outside:    1,
    total:      5,
    finished:   2,
    remaining:  3,
    notStarted: 1,
    stillOpen:  1,
    openPrs:    3
  }));
  it('warns about features, then bugs, then everything that has not started', () => {
    const open = [issue(1, 'backlog', { labels: ['kind/bug'] }), issue(2, 'triage', { labels: ['kind/enhancement'] }), issue(3, 'working')];

    expect(keys('2027-02-01', open, plan)).not.toContain('stepPassed:featureComplete:1');
    expect(keys('2026-12-09', open, plan)).toEqual(expect.arrayContaining(['stepPassed:featureComplete:1', 'stepSoon:bugComplete:1']));
    expect(keys('2026-12-03', open, plan)).toEqual(expect.arrayContaining(['stepPassed:bugComplete:1', 'stepSoon:codeFreeze:2']));
  });
  it('warns about the rest', () => {
    const open = [issue(2, 'working', { since: '2026-11-01T00:00:00Z' }), issue(4, 'done', { mismatch: 'open' }), issue(5, '', { reason: 'noStatus' }), issue(6, '', { reason: 'leftOut' }), issue(8, '', { reason: 'noStatus', milestone: 'v2.17.0' })];

    expect(keys('2027-02-01', open)).toStrictEqual(['stuck::1', 'outside::1', 'stillOpen::1']);
    expect(keys('2026-11-20', [])).toStrictEqual(['overdue::3']);
  });
  it('compares the forecast with code freeze until that has passed', () => {
    const r = (due: string) => readiness(h, [], planned(due, plan), DEFAULT_RULES, now);

    expect([r('2026-12-04').target.key, r('2026-11-30').target.key]).toStrictEqual(['codeFreeze', 'release']);
  });
});

describe('views', () => {
  const project = (id: string) => ({
    id, name: id.toUpperCase(), owner: 'acme', repo: id
  }) as Project;
  const projects = [project('a'), project('b')];
  const at = (s: string) => `${ s }T12:00:00Z`;
  const now = Date.parse(at('2026-11-27'));
  const flow = (issues: WorkIssue[]) => ({ statuses, issues }) as unknown as ProjectFlow;
  const flows = {
    a: flow([
      issue(1, 'working', { assignees: ['ann', 'bob'] }), issue(2, 'working', { since: at('2026-11-01'), assignees: ['ann'] }), issue(3, 'triage', { since: at('2026-01-01') }),
      issue(4, 'done', {
        state: 'closed', closedAt: at('2026-11-26'), assignees: ['ann']
      }), issue(5, 'done', { mismatch: 'open' }), issue(6, '', { reason: 'notOnBoard', createdAt: at('2026-11-26') }),
    ]),
    b: flow([issue(1, 'qa', { milestone: '' }), issue(2, '', { reason: 'leftOut' }), issue(3, 'done', {
      state: 'closed', closedAt: at('2026-11-20'), mismatch: 'closed'
    })]),
  };
  const refs = allRefs(projects, flows, now);
  const move = (p: string, number: number, from: string, to: string, when: string): Move => ({
    project: p, number, from, to, board: '', at: when
  });

  it('standup puts every issue in one place', () => {
    const groups = standup(refs, [
      move('b', 1, 'working', 'qa', at('2026-11-26')), move('b', 1, 'backlog', 'working', at('2026-11-25')), // out of order, and two steps
      move('a', 4, 'qa', 'done', at('2026-11-26')), // closed: already under finished
      move('a', 1, 'working', 'qa', at('2026-11-25')), move('a', 1, 'qa', 'working', at('2026-11-26')), // there and back
      move('a', 2, 'backlog', 'working', at('2026-11-01')), // too long ago
    ], statuses, Date.parse(at('2026-11-24')));

    expect(groups.map((g) => [g.key, g.items.map((i) => i.key), g.items[0].from?.id])).toStrictEqual([['finished', ['a/4'], undefined], ['to-qa', ['b/1'], 'backlog'], ['new', ['a/6'], undefined]]);
  });
  it('a standup on Monday goes back to Friday', () => {
    expect(new Date(sinceTime('day', new Date(2026, 10, 30, 9))).getDate()).toBe(27);
    expect(new Date(sinceTime('day', new Date(2026, 10, 27, 9))).getDate()).toBe(26);
    expect(new Date(sinceTime('7', new Date(2026, 10, 27, 9))).getDate()).toBe(20);
  });
  it('workload', () => expect(workload(refs).map((l) => [l.person, l.active.map((r) => r.key), l.waiting.length, l.stuck, l.finished])).toStrictEqual([
    ['', ['b/1'], 1, 0, 1], ['ann', ['a/1', 'a/2'], 0, 1, 1], ['bob', ['a/1'], 0, 0, 0],
  ]));
  it('health', () => {
    const found = health(refs, flows, now);

    expect(Object.fromEntries(Object.entries(found).map(([k, l]) => [k, l.map((r) => r.key).join()]))).toStrictEqual({
      closedMismatch: 'b/3', openMismatch: 'a/5', stuck: 'a/2', noAssignee: 'b/1', noMilestone: 'b/1', untriaged: 'a/3', unmapped: '', noStatus: '', notOnBoard: 'a/6'
    });
  });
  it('limits', () => expect(overLimits(projects, flows).map((o) => [o.project.id, o.status.id, o.count, o.limit])).toStrictEqual([['a', 'working', 2, 1]]));
  it('markdown', () => {
    const r = { ...refs[0], issue: { ...refs[0].issue, title: 'a [b](c) <d>' } };

    expect(asMarkdown([{ title: 'T', refs: [r] }, { title: 'none', refs: [] }])).toBe('### T (1)\n\n- [ ] [acme/a#1](u1) a \\[b\\](c) \\<d\\>\n');
  });
});

