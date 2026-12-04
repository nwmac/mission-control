import {
  decodeHistory, kindOf, labelRules, RawHistory, toCsv
} from '../utils/reports/history';
import { minors } from '../utils/reports/cycles';
import { delivery } from '../utils/reports/delivery';
import { burnUp, collect, comparable, metrics } from '../utils/reports/compare';
import { backlog, bucketStart, flow } from '../utils/reports/trends';
import { people } from '../utils/reports/people';

const MON = 20454;
const R = 20000;
// 1.0 ships on day R, 1.1 on R+100, 1.2 is being worked on
const raw: RawHistory = {
  today:         R + 150,
  defaultBranch: 'main',
  releases:      [['v1.0.0', R], ['v1.1.0', R + 100], ['v1.1.1', R + 120]],
  labels:        ['kind/bug', 'area/x', 'kind/feature'],
  people:        ['ann', 'bob'],
  milestones:    ['v1.1.0', 'v1.1.1', 'v1.2.0'],
  items:         [
    [0, 1, R + 1, R + 10, 'c', 0, [0, 1], 0, 0, -1, null, 0, 'bug in 1.1'],
    [0, 2, R + 1, R + 110, 'c', 1, [2], 0, 0, -1, null, 1, 'patch work'],
    [0, 3, R + 2, R + 12, 'n', 0, [], 0, 0, -1, null, 1, 'not planned'],
    [0, 4, R + 2, null, 'o', 2, [], 1, 0, -1, null, -1, 'open'],
    [0, 5, R + 3, R + 130, 'c', 2, [2], 1, 0, -1, null, 1, 'in 1.2'],
    [1, 6, R + 5, R + 7, 'm', 0, [], 0, 0, 1, 2, -1, 'merged'],
    [1, 7, R + 5, R + 8, 'm', 0, [], 1, 1, 1, 3, -1, 'bot'],
    [1, 8, R + 5, R + 9, 'm', 0, [], 1, 0, 0, 4, -1, 'backport'],
    [1, 9, R + 5, R + 9, 'c', 0, [], 1, 0, 1, null, -1, 'closed'],
  ],
};
const h = decodeHistory(raw);
const rules = labelRules();
const options = {
  mode: 'milestone' as const, patches: false, bots: false, unmerged: false
};
const at = (o = {}) => delivery(h, { ...options, ...o }, rules).find((a) => a.m.key === '1.1');

describe('report data', () => {
  it('finds the release cycles, with the one in progress', () => {
    expect(minors(h, false).map((m) => [m.key, m.cycleDays, m.inProgress])).toStrictEqual([['1.0', null, false], ['1.1', 100, false], ['1.2', 50, true]]);
  });

  it('counts by milestone', () => {
    expect(at()).toMatchObject({
      issues: 1, prs: 2, kinds: [1, 0, 0, 0], contributors: 2, areas: [['area/x', 1]], median: 3
    });
    expect(at({ patches: true })).toMatchObject({ issues: 2 });
    expect(at({ bots: true })).toMatchObject({ prs: 3 });
    expect(at({ unmerged: true })).toMatchObject({ issues: 2, prs: 3 });
  });

  it('counts by close date, without backports', () => {
    expect(at({ mode: 'window' })).toMatchObject({
      issues: 1, prs: 1, opened: 5, closedAll: 2
    });
  });

  it('adds up day by day and stops at today', () => {
    const m = comparable(h).find((x) => x.inProgress);

    expect(m).toBeDefined();
    const line = m ? burnUp(collect(h, m, options), m, metrics(rules)[0], 60) : [];

    expect([line[29], line[30], line[50], line[51]]).toStrictEqual([0, 1, 1, null]);
  });

  it('follows the backlog', () => {
    const issues = h.items.filter((i) => !i.isPr);
    const open = backlog(issues, R, h.today).map((x) => x.open);

    expect([open[0], open[3], open[10], open[150]]).toStrictEqual([0, 5, 4, 1]);
    expect(flow(issues, 'month', R, h.today).reduce((n, f) => n + f.net, 0)).toBe(1);
  });

  it('starts weeks on Monday', () => {
    expect(new Date(bucketStart(MON, 'week') * 86400000).getUTCDay()).toBe(1);
  });

  it('tells who closed what people opened', () => {
    expect(people(h.items, 0)).toMatchObject([
      {
        login: 'ann', opened: 3, closedBySelf: 1, closedByOthers: 2, open: 0, underHalf: true
      },
      {
        login: 'bob', opened: 2, closedBySelf: 1, closedByOthers: 0, open: 1, underHalf: false
      },
    ]);
  });

  it('reads labels the way the project says', () => {
    expect(kindOf(['defect'], rules)).toBe(3);
    expect(kindOf(['defect'], labelRules({ bugLabels: ['defect'] }))).toBe(0);
    expect(labelRules({ bugLabels: [] }).bugLabels).toStrictEqual(rules.bugLabels);
  });

  it('writes CSV that spreadsheets do not run', () => {
    expect(toCsv([['=1+1', -5, 'a,"b"', null]])).toBe(`'=1+1,-5,"a,""b""",`);
  });
});
