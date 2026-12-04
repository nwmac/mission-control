import type { Milestone, Project, ReleasePlan } from '../composables/useBackend';
import {
  allReleases, busyWeeks, focusReleases, gaps, horizonEnd, keyDates, milestoneSteps, nextReleases, parseVersion, planFor, releaseKind, weekOf, withinHorizon
} from '../utils/releases';
import { axisBetween } from '../utils/schedule';

const today = new Date('2026-11-30T15:00:00Z'); // a Monday
const project = (id: string, releasePlanId: string | null = null) => ({
  id, name: id, releasePlanId
}) as Project;
let n = 0;
const ms = (title: string, dueOn?: string, steps?: Milestone['steps']) => ({
  number: ++n, title, state: 'open', dueOn: dueOn && `${ dueOn }T00:00:00Z`, openIssues: 1, closedIssues: 0, steps
}) as Milestone;
const plan = {
  id: 'p', mode: 'combined', codeCompleteDays: 10, codeFreezeDays: 5, featureCompleteDays: 0, bugCompleteDays: 0
} as ReleasePlan;
const titles = (rs: { milestone: Milestone }[]) => rs.map((r) => r.milestone.title);

describe('versions', () => {
  it.each([
    ['v2.16.0', 'minor'], ['v2.16.1', 'patch'], ['v3.0.0', 'major'], ['v3', 'major'], ['2.17', 'minor'], ['Rancher v2.15.4', 'patch'], ['v2.16.0-rc1', 'minor'],
    ['dashboard-v2.16.1', 'patch'], ['Sprint 12', 'other'], ['Backlog', 'other'], ['Q3 2027', 'other'], ['2027', 'other'], ['2.x', 'other'],
  ])('%s is %s', (title, kind) => expect(releaseKind(title)).toBe(kind));

  it('reads all parts', () => expect(parseVersion('v2.16.10')).toStrictEqual([2, 16, 10]));
});

describe('the next releases', () => {
  const next = (...list: Milestone[]) => nextReleases(list, today).map((m) => m.title);

  it('are all on the next release day, highest version first', () => expect(next(
    ms('v9.0.0', '2026-11-27'), ms('v2.9.10', '2026-12-02'), ms('Sprint 12', '2026-12-02'), ms('v2.16.0-rc2', '2026-12-02'), ms('v2.16.0-rc10', '2026-12-02'),
    ms('v2.16.0', '2026-12-02'), ms('v2.15.5', '2026-12-02'), ms('v3.0.0', '2026-12-03')
  )).toStrictEqual(['v2.16.0', 'v2.16.0-rc10', 'v2.16.0-rc2', 'v2.15.5', 'v2.9.10', 'Sprint 12']));

  it('includes today', () => expect(next(ms('v1.0.0', '2026-11-30'), ms('v2.0.0', '2026-12-01'))).toStrictEqual(['v1.0.0']));

  it('are those of the latest day if all are overdue', () => expect(next(ms('v1.0.0', '2026-11-01'), ms('v1.1.0', '2026-11-02'), ms('v1.2.0', '2026-11-02'))).toStrictEqual(['v1.2.0', 'v1.1.0']));

  it('can be none', () => expect(next()).toStrictEqual([]));
});

it('the schedule agrees on the next release of a project', () => {
  const all = allReleases([project('a'), project('b')], { a: [ms('v2.14.10', '2026-12-02'), ms('v2.16.0', '2026-12-02'), ms('v2.15.5', '2026-12-02')], b: [ms('v1.0.0', '2026-12-02')] });

  expect(titles(all)).toStrictEqual(['v2.16.0', 'v2.15.5', 'v2.14.10', 'v1.0.0']);
  expect(titles(focusReleases(all, 'next', today))).toStrictEqual(['v2.16.0', 'v1.0.0']);
});

describe('schedules by kind of release', () => {
  const patch = {
    mode: 'combined' as const, codeCompleteDays: 2, codeFreezeDays: 1, featureCompleteDays: 0, bugCompleteDays: 0
  };
  const own = { ...plan, overrides: { patch } };

  it('patches have their own, the rest the default', () => {
    expect(planFor(own, 'v2.15.1')).toBe(patch);
    ['v2.16.0', 'v3.0.0', 'Backlog'].forEach((x) => expect(planFor(own, x)).toBe(own));
    expect(planFor(plan, 'v2.15.1')).toBe(plan);
  });
});

describe('key dates of a milestone', () => {
  it('are in order, and end with the release', () => {
    const m = ms('v1', '2026-12-18', {
      codeFreeze: '2026-12-16T00:00:00Z', featureComplete: '2026-12-04T00:00:00Z', codeComplete: '2026-12-16T00:00:00Z'
    });

    expect(milestoneSteps(m).map((s) => [s.key, s.date.toISOString().slice(0, 10), s.daysBefore])).toStrictEqual([
      ['featureComplete', '2026-12-04', 10], ['codeComplete', '2026-12-16', 2], ['codeFreeze', '2026-12-16', 2], ['release', '2026-12-18', 0],
    ]);
  });
  it('are just the release without others', () => expect(milestoneSteps(ms('v1', '2026-12-18')).map((s) => s.key)).toStrictEqual(['release']));
  it('need a release date', () => expect(milestoneSteps(ms('v1', undefined, { codeFreeze: '2026-12-16' }))).toStrictEqual([]));
  it('make a release planned', () => {
    const rs = allReleases([project('a')], { a: [ms('v1', '2026-12-18', { codeFreeze: '2026-12-16' }), ms('v2', '2026-12-18')] });

    expect(rs.map((r) => [r.planned, r.steps.length])).toStrictEqual([[false, 1], [true, 2]]); // highest version first
  });
});

describe('focus', () => {
  const projects = [project('a'), project('b')];
  const milestones = {
    a: [ms('v2.17.0', '2027-01-27'), ms('v2.18.0', '2027-03-24'), ms('v2.15.5', '2026-12-09'), ms('v2.15.6', '2027-01-13'), ms('v2.14.9', '2026-12-10'), ms('v2.14.10'), ms('v2.13.14'), ms('v2.13.15'), ms('Backlog')],
    b: [ms('v1.0.0', '2026-11-20'), ms('v2.0.0', '2027-02-01'), ms('v1.1.0')],
  };
  const all = allReleases(projects, milestones);
  const f = (focus: Parameters<typeof focusReleases>[1]) => titles(focusReleases(all, focus, today));

  it('shows everything dated, by date', () => expect(f('all')).toStrictEqual(['v1.0.0', 'v2.15.5', 'v2.14.9', 'v2.15.6', 'v2.17.0', 'v2.0.0', 'v2.18.0']));
  it('next: one per project, and overdue ones', () => expect(f('next')).toStrictEqual(['v1.0.0', 'v2.15.5', 'v2.0.0']));
  it('next minor', () => expect(f('minor')).toStrictEqual(['v2.17.0']));
  it('next major keeps the overdue one', () => expect(f('major')).toStrictEqual(['v1.0.0', 'v2.0.0']));
  it('next patch on each line', () => expect(f('patch')).toStrictEqual(['v2.15.5', 'v2.14.9']));

  const g = (focus: Parameters<typeof focusReleases>[1]) => gaps(projects, milestones, focusReleases(all, focus, today), focus).map((x) => [x.project.id, ...x.milestones.map((m) => m.title)]);

  it('finds what is missing', () => {
    expect(g('minor')).toStrictEqual([['b', 'v1.1.0']]);
    expect(g('patch')).toStrictEqual([['a', 'v2.13.14']]); // 2.14 and 2.15 have one; only the first on 2.13
    expect(g('major')).toStrictEqual([]);
    expect(g('next')).toStrictEqual([]);
    expect(g('all')).toStrictEqual([['a', 'v2.13.14', 'v2.13.15', 'v2.14.10', 'Backlog'], ['b', 'v1.1.0']]);
  });

  it('counts a release today as upcoming, not overdue', () => {
    const r = allReleases([project('a')], { a: [ms('v1.1.0', '2026-11-30'), ms('v1.2.0', '2026-12-30')] });

    expect(titles(focusReleases(r, 'next', today))).toStrictEqual(['v1.1.0']);
  });
});

describe('key dates', () => {
  const rs = allReleases([project('a'), project('b')], { a: [ms('v1.1.0', '2026-12-09', { codeComplete: '2026-11-25', codeFreeze: '2026-12-02' })], b: [ms('v9.0.0', '2026-12-11'), ms('v8.0.0', '2026-11-27')] });

  it('lists steps to come and overdue releases', () => {
    // code complete of a was 25 Nov; b has only release dates
    expect(keyDates(rs, today).map((d) => [d.release.milestone.title, d.step.key, d.days])).toStrictEqual([
      ['v8.0.0', 'release', -1], ['v1.1.0', 'codeFreeze', 2], ['v1.1.0', 'release', 7], ['v9.0.0', 'release', 9],
    ]);
  });

  it('finds busy weeks', () => {
    expect(weekOf(new Date('2026-12-06T23:00:00Z')).toISOString().slice(0, 10)).toBe('2026-11-30'); // Sunday
    expect(weekOf(today).toISOString().slice(0, 10)).toBe('2026-11-30');
    expect(busyWeeks(rs).map((w) => [w.start.toISOString().slice(0, 10), w.items.length, w.releases])).toStrictEqual([['2026-11-23', 2, 1], ['2026-11-30', 1, 0], ['2026-12-07', 2, 2]]);
  });

  it('clamps to the visible range', () => {
    const a = axisBetween(new Date('2026-12-01'), new Date('2026-12-31'));

    expect([a.pos(new Date('2026-01-01')), a.pos(new Date('2026-12-16')), a.pos(new Date('2027-05-01'))]).toStrictEqual([0, 50, 100]);
  });
});

describe('horizons', () => {
  const list = [ms('late', '2026-11-20'), ms('soon', '2026-12-15'), ms('edge', '2027-02-28'), ms('march', '2027-03-01'), ms('may', '2027-05-30'), ms('later', '2027-11-30'), ms('far', '2027-12-01')];

  it('ends whole months after today', () => {
    expect(horizonEnd('3', today)?.toISOString().slice(0, 10)).toBe('2027-02-28');
    expect(horizonEnd('12', today)?.toISOString().slice(0, 10)).toBe('2027-11-30');
    expect(horizonEnd('all', today)).toBeUndefined();
  });

  it('keeps overdue releases and those due by the end', () => {
    expect(withinHorizon(list, '3', today).map((m) => m.title)).toStrictEqual(['late', 'soon', 'edge']);
    expect(withinHorizon(list, '6', today).map((m) => m.title)).toStrictEqual(['late', 'soon', 'edge', 'march', 'may']);
    expect(withinHorizon(list, '12', today).map((m) => m.title)).toStrictEqual(['late', 'soon', 'edge', 'march', 'may', 'later']);
    expect(withinHorizon(list, 'all', today)).toHaveLength(7);
  });
});
