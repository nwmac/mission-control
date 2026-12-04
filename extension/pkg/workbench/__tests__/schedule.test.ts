import {
  nextStep, percentDone, planSteps, schedule, timelineAxis, trackProgress, workingDaysBefore, workingDaysBetween
} from '../utils/schedule';

const iso = (d: Date) => d.toISOString().slice(0, 10);

describe('working days', () => {
  // Friday 4 Dec 2026
  const fri = new Date('2026-12-04T00:00:00Z');

  it('skips weekends going backwards', () => {
    expect(iso(workingDaysBefore(fri, 0))).toBe('2026-12-04');
    expect(iso(workingDaysBefore(fri, 1))).toBe('2026-12-03');
    expect(iso(workingDaysBefore(fri, 5))).toBe('2026-11-27'); // previous Friday
    expect(iso(workingDaysBefore(new Date('2026-12-07T00:00:00Z'), 1))).toBe('2026-12-04'); // Mon -> Fri
  });

  it('counts working days between dates', () => {
    expect(workingDaysBetween(new Date('2026-11-27T00:00:00Z'), fri)).toBe(5);
    expect(workingDaysBetween(fri, new Date('2026-11-27T00:00:00Z'))).toBe(-5);
    expect(workingDaysBetween(fri, fri)).toBe(0);
  });
});

describe('release plan steps', () => {
  const separate = {
    mode: 'separate' as const, featureCompleteDays: 20, bugCompleteDays: 10, codeCompleteDays: 0, codeFreezeDays: 5
  };
  const combined = {
    mode: 'combined' as const, featureCompleteDays: 0, bugCompleteDays: 0, codeCompleteDays: 10, codeFreezeDays: 3
  };

  it('orders separate steps by days before release', () => {
    expect(planSteps(separate).map((s) => s.key)).toStrictEqual(['featureComplete', 'bugComplete', 'codeFreeze', 'release']);
    expect(planSteps({ ...separate, bugCompleteDays: 30 }).map((s) => s.key)).toStrictEqual(['bugComplete', 'featureComplete', 'codeFreeze', 'release']);
  });

  it('uses a single code complete step in combined mode', () => {
    expect(planSteps(combined).map((s) => s.key)).toStrictEqual(['codeComplete', 'codeFreeze', 'release']);
  });

  it('computes dates and the next step', () => {
    const steps = schedule(separate, '2026-12-04T08:00:00Z'); // GitHub due_on carries a time

    expect(steps.map((s) => iso(s.date))).toStrictEqual(['2026-11-06', '2026-11-20', '2026-11-27', '2026-12-04']);
    expect(nextStep(steps, new Date('2026-11-20T15:00:00Z'))?.key).toBe('bugComplete'); // due today
    expect(nextStep(steps, new Date('2026-11-21T00:00:00Z'))?.key).toBe('codeFreeze');
    expect(nextStep(steps, new Date('2026-12-05T00:00:00Z'))).toBeUndefined();
  });
});

describe('release visuals', () => {
  const step = (d: string) => ({
    key: 'release' as const, daysBefore: 0, date: new Date(`${ d }T00:00:00Z`)
  });
  const steps = [step('2026-11-01'), step('2026-11-11'), step('2026-11-21')];

  it('moves along the track with the calendar', () => {
    expect(trackProgress(steps, new Date('2026-10-01'))).toBe(0);
    expect(trackProgress(steps, new Date('2026-11-06'))).toBeCloseTo(0.25);
    expect(trackProgress(steps, new Date('2026-11-11'))).toBeCloseTo(0.5);
    expect(trackProgress(steps, new Date('2027-01-01'))).toBe(1);
    expect(trackProgress([steps[0], steps[0], steps[2]], new Date('2026-11-01'))).toBe(0);
  });

  it('never rounds unfinished work up to 100%', () => {
    expect(percentDone({ openIssues: 1, closedIssues: 999 })).toBe(99);
    expect(percentDone({ openIssues: 0, closedIssues: 0 })).toBe(0);
  });

  it('covers all dates and months', () => {
    const axis = timelineAxis([new Date('2026-11-20'), new Date('2027-01-10')], 5);

    expect(axis.months.map((m) => m.date.getUTCMonth())).toStrictEqual([10, 11, 0]);
    expect(axis.pos(axis.start)).toBe(0);
    expect(axis.pos(axis.end)).toBe(100);
  });
});
