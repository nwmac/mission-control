import type { Milestone, PlanSchedule, Project, ReleasePlan } from '../composables/useBackend';
import {
  ScheduledStep, STEP_ORDER, StepKey, utcDate, workingDaysBetween
} from './schedule';

export type ReleaseKind = 'major' | 'minor' | 'patch' | 'other';
export type Focus = 'all' | 'next' | 'major' | 'minor' | 'patch';

export const FOCUSES: Focus[] = ['all', 'next', 'major', 'minor', 'patch'];

export type Version = [major: number, minor: number, patch: number];

/**
 * The version in a milestone title. Needs a "v" or a dot, so that "Sprint 12" and "Q3 2027"
 * are not versions.
 */
export function parseVersion(title: string): Version | undefined {
  const m = title.match(/(?:^|[^\w.])v(\d+)(?:\.(\d+))?(?:\.(\d+))?(?![\w.]*\d{4})/i) ?? title.match(/(?:^|[^\w.])(\d+)\.(\d+)(?:\.(\d+))?(?![.\d])/);

  return m ? [Number(m[1]), Number(m[2] ?? 0), Number(m[3] ?? 0)] : undefined;
}

export function releaseKind(title: string): ReleaseKind {
  const v = parseVersion(title);

  if (!v) {
    return 'other';
  }
  if (v[2]) {
    return 'patch';
  }

  return v[1] ? 'minor' : 'major';
}

/** The schedule a plan has for a release: that of its kind, if it has its own. */
export function planFor(plan: ReleasePlan, title: string): PlanSchedule {
  const kind = releaseKind(title);

  return (kind !== 'other' && plan.overrides?.[kind]) || plan;
}

/**
 * The key dates of a milestone, earliest first, and last its release. None if it has no
 * release date.
 */
export function milestoneSteps(m: Pick<Milestone, 'dueOn' | 'steps'>): ScheduledStep[] {
  if (!m.dueOn) {
    return [];
  }
  const release = utcDate(m.dueOn);
  const before = (Object.entries(m.steps ?? {}) as [StepKey, string][]).filter(([, d]) => d).map(([key, d]) => {
    const date = utcDate(d);

    return {
      key, date, daysBefore: Math.max(0, workingDaysBetween(date, release))
    };
  }).sort((a, b) => a.date.getTime() - b.date.getTime() || STEP_ORDER.indexOf(a.key) - STEP_ORDER.indexOf(b.key));

  return [...before, {
    key: 'release', daysBefore: 0, date: release
  }];
}

export interface Release {
  key: string;
  project: Project;
  milestone: Milestone;
  kind: ReleaseKind;
  date: Date;
  /** Its key dates, ending with the release */
  steps: ScheduledStep[];
  /** It has key dates before the release */
  planned: boolean;
}

export type MilestonesByProject = Record<string, Milestone[]>;

/** Every dated open milestone of every project, earliest first; on the same day by project, highest version first. */
export function allReleases(projects: Project[], milestones: MilestonesByProject): Release[] {
  return projects
    .flatMap((project) => (milestones[project.id] ?? []).filter((m) => m.dueOn).map((milestone): Release => {
      const steps = milestoneSteps(milestone);

      return {
        key:     `${ project.id }/${ milestone.number }`,
        project,
        milestone,
        kind:    releaseKind(milestone.title),
        date:    utcDate(milestone.dueOn as string),
        steps,
        planned: steps.length > 1,
      };
    }))
    .sort((a, b) => a.date.getTime() - b.date.getTime() || a.project.name.localeCompare(b.project.name) || highestFirst(a.milestone, b.milestone));
}

/**
 * Which releases compete to be "the next one": one per project, except for patches, where
 * every release line (2.14, 2.15, ...) has its own next patch.
 */
function contest(projectId: string, title: string, focus: Focus): string {
  const v = parseVersion(title);

  return focus === 'patch' && v ? `${ projectId }/${ v[0] }.${ v[1] }` : projectId;
}

const inFocus = (kind: ReleaseKind, focus: Focus) => focus === 'all' || focus === 'next' || kind === focus;

/** The next release of each contest, plus any that are overdue: those are still to come too. */
export function focusReleases(releases: Release[], focus: Focus, today: Date): Release[] {
  if (focus === 'all') {
    return releases;
  }
  const t = utcDate(today);
  const taken = new Set<string>();

  return releases.filter((r) => {
    if (!inFocus(r.kind, focus)) {
      return false;
    }
    if (r.date < t) {
      return true;
    }
    const id = contest(r.project.id, r.milestone.title, focus);
    const first = !taken.has(id);

    taken.add(id);

    return first;
  });
}

const compareVersions = (a: string, b: string) => {
  const [x, y] = [parseVersion(a), parseVersion(b)];

  if (!x || !y) {
    return Number(!x) - Number(!y) || a.localeCompare(b);
  }

  return x[0] - y[0] || x[1] - y[1] || x[2] - y[2];
};

/** The highest version first, pre-releases below their release, titles without a version last. */
function highestFirst(a: Milestone, b: Milestone): number {
  const [x, y] = [parseVersion(a.title), parseVersion(b.title)];
  const pre = (title: string) => title.match(/\d-([\w.-]+)/)?.[1];
  const [p, q] = [pre(a.title), pre(b.title)];

  if (!x || !y) {
    return Number(!x) - Number(!y) || a.number - b.number;
  }

  return y[0] - x[0] || y[1] - x[1] || y[2] - x[2] ||
    Number(!!p) - Number(!!q) || (q ?? '').localeCompare(p ?? '', 'en', { numeric: true }) || a.number - b.number;
}

/**
 * The releases on the next release day, highest version first. If every release is overdue,
 * those of the latest day. `scheduled` is sorted by date.
 */
export function nextReleases(scheduled: Milestone[], today: Date): Milestone[] {
  const t = utcDate(today);
  const day = (m: Milestone) => utcDate(m.dueOn as string).getTime();
  const first = scheduled.find((m) => day(m) >= t.getTime()) ?? scheduled[scheduled.length - 1];

  return first ? scheduled.filter((m) => day(m) === day(first)).sort(highestFirst) : [];
}

/** How far ahead the schedule of a project's releases looks */
export type Horizon = 'all' | '3' | '6' | '12';

export const HORIZONS: Horizon[] = ['all', '3', '6', '12'];

/** The last day a horizon covers, or none for all of them. */
export function horizonEnd(horizon: Horizon, today: Date): Date | undefined {
  if (horizon === 'all') {
    return undefined;
  }
  const t = utcDate(today);
  const month = t.getUTCMonth() + Number(horizon);
  // 30 November and 3 months is the end of February
  const last = new Date(Date.UTC(t.getUTCFullYear(), month + 1, 0)).getUTCDate();

  return new Date(Date.UTC(t.getUTCFullYear(), month, Math.min(t.getUTCDate(), last)));
}

/** The dated releases due by the end of the horizon. Overdue ones always stay. */
export function withinHorizon(scheduled: Milestone[], horizon: Horizon, today: Date): Milestone[] {
  const end = horizonEnd(horizon, today);

  return end ? scheduled.filter((m) => m.dueOn && utcDate(m.dueOn) <= end) : scheduled;
}

export interface Gap {
  project: Project;
  milestones: Milestone[];
}

/** Undated milestones that would be on the schedule in this focus if they had a date. */
export function gaps(projects: Project[], milestones: MilestonesByProject, shown: Release[], focus: Focus): Gap[] {
  const covered = new Set(shown.map((r) => contest(r.project.id, r.milestone.title, focus)));

  return projects.map((project) => {
    const taken = new Set<string>();
    const undated = (milestones[project.id] ?? [])
      .filter((m) => !m.dueOn && inFocus(releaseKind(m.title), focus))
      .sort((a, b) => compareVersions(a.title, b.title))
      .filter((m) => {
        const id = contest(project.id, m.title, focus);

        if (focus === 'all') {
          return true;
        }
        if (covered.has(id) || (focus === 'patch' && taken.has(id))) {
          return false;
        }
        taken.add(id);

        return true;
      });

    return { project, milestones: undated };
  }).filter((g) => g.milestones.length);
}

export interface KeyDate {
  release: Release;
  step: ScheduledStep;
  /** Working days from today; negative for an overdue release */
  days: number;
}

/** Steps that are still to come, and overdue releases, earliest first. */
export function keyDates(releases: Release[], today: Date): KeyDate[] {
  const t = utcDate(today);

  return releases
    .flatMap((release) => release.steps
      .filter((s) => s.date >= t || s.key === 'release')
      .map((step) => ({
        release, step, days: workingDaysBetween(t, step.date)
      })))
    .sort((a, b) => a.step.date.getTime() - b.step.date.getTime() || a.release.project.name.localeCompare(b.release.project.name));
}

/** Monday of the week a date is in. */
export function weekOf(d: Date): Date {
  const x = utcDate(d);

  x.setUTCDate(x.getUTCDate() - ((x.getUTCDay() + 6) % 7));

  return x;
}

export interface Week {
  start: Date;
  end: Date;
  items: { release: Release; step: ScheduledStep }[];
  releases: number;
}

/** Weeks that have key dates (past ones too), to show where they pile up. */
export function busyWeeks(releases: Release[]): Week[] {
  const weeks = new Map<number, Week>();

  releases.forEach((release) => release.steps.forEach((step) => {
    const start = weekOf(step.date);
    const w = weeks.get(start.getTime()) ?? {
      start, end: new Date(start.getTime() + 7 * 86400000), items: [], releases: 0
    };

    w.items.push({ release, step });
    w.releases += Number(step.key === 'release');
    weeks.set(start.getTime(), w);
  }));

  return [...weeks.values()].sort((a, b) => a.start.getTime() - b.start.getTime());
}
