/** Standup, workload and board health: views of the issues of one or more projects. */
import type {
  Move, Project, ProjectFlow, WorkflowStatus, WorkIssue
} from '../../composables/useBackend';
import { daysSince, isStuck, STUCK_DAYS } from '../workflow';

/** An issue and where it belongs. */
export interface Ref {
  project: Project;
  issue: WorkIssue;
  status?: WorkflowStatus;
  stuck: boolean;
  key: string;
}

export function allRefs(projects: Project[], flows: Record<string, ProjectFlow>, now = Date.now()): Ref[] {
  return projects.flatMap((project) => {
    const flow = flows[project.id];
    const byId = new Map((flow?.statuses ?? []).map((s) => [s.id, s]));

    return (flow?.issues ?? []).map((issue) => ({
      project, issue, status: byId.get(issue.status), stuck: isStuck(issue, flow.statuses, now), key: `${ project.id }/${ issue.number }`
    }));
  });
}

// ---- Standup -----------------------------------------------------------------------

export type Since = 'day' | '3' | '7';

/** The last working day's midnight in the viewer's time zone, or some days ago. */
export function sinceTime(since: Since, now = new Date()): number {
  const d = new Date(now.getFullYear(), now.getMonth(), now.getDate());

  if (since !== 'day') {
    d.setDate(d.getDate() - Number(since));
  } else {
    do {
      d.setDate(d.getDate() - 1);
    } while ([0, 6].includes(d.getDay()));
  }

  return d.getTime();
}

export interface StandupItem extends Ref { at: string; from?: WorkflowStatus }
export interface StandupGroup { key: string; status?: WorkflowStatus; items: StandupItem[] }

/** What was finished, what moved where, and what is new. Every issue is in one group only. */
export function standup(refs: Ref[], moves: Move[], statuses: WorkflowStatus[], since: number): StandupGroup[] {
  const byKey = new Map(refs.map((r) => [r.key, r]));
  const byId = new Map(statuses.map((s) => [s.id, s]));
  const used = new Set<string>();
  const latest = (a: StandupItem, b: StandupItem) => Date.parse(b.at) - Date.parse(a.at);
  const finished = refs.filter((r) => r.issue.closedAt && Date.parse(r.issue.closedAt) >= since && r.status)
    .map((r) => ({ ...r, at: r.issue.closedAt as string }));

  finished.forEach((r) => used.add(r.key));

  // Where it came from at the start of the period, and where it is now
  const journeys = new Map<string, { first: Move; last: Move }>();

  [...moves].sort((a, b) => Date.parse(a.at) - Date.parse(b.at)).filter((m) => Date.parse(m.at) >= since).forEach((m) => {
    const key = `${ m.project }/${ m.number }`;

    journeys.set(key, { first: journeys.get(key)?.first ?? m, last: m });
  });
  const moved: StandupItem[] = [];

  journeys.forEach(({ first, last }, key) => {
    const r = byKey.get(key);

    if (r && !used.has(key) && r.issue.status === last.to && first.from !== last.to) {
      used.add(key);
      moved.push({
        ...r, at: last.at, from: byId.get(first.from)
      });
    }
  });
  const fresh = refs.filter((r) => !used.has(r.key) && r.issue.state === 'open' && Date.parse(r.issue.createdAt) >= since)
    .map((r) => ({ ...r, at: r.issue.createdAt }));

  return [
    { key: 'finished', items: finished },
    // closest to done first
    ...[...statuses].reverse().map((status) => ({
      key: `to-${ status.id }`, status, items: moved.filter((m) => m.issue.status === status.id)
    })),
    { key: 'new', items: fresh },
  ].filter((g) => g.items.length).map((g) => ({ ...g, items: g.items.sort(latest) }));
}

// ---- Workload ----------------------------------------------------------------------

export interface Load {
  /** '' for work that nobody is assigned to */
  person: string;
  active: Ref[];
  waiting: Ref[];
  byStatus: Record<string, number>;
  stuck: number;
  finished: number;
  projects: string[];
}

/** Who works on what. An issue with several assignees counts for each of them. */
export function workload(refs: Ref[]): Load[] {
  const out = new Map<string, Load>();

  refs.forEach((r) => {
    if (!r.status) {
      return;
    }
    const done = r.status.kind === 'done';

    (r.issue.assignees.length ? r.issue.assignees : ['']).forEach((person) => {
      const l = out.get(person) ?? {
        person, active: [], waiting: [], byStatus: {}, stuck: 0, finished: 0, projects: []
      };

      out.set(person, l);
      if (done) {
        l.finished += Number(r.issue.state === 'closed');

        return;
      }
      l[r.status?.kind === 'active' ? 'active' : 'waiting'].push(r);
      l.byStatus[r.issue.status] = (l.byStatus[r.issue.status] ?? 0) + 1;
      l.stuck += Number(r.stuck);
      if (!l.projects.includes(r.project.name)) {
        l.projects.push(r.project.name);
      }
    });
  });

  return [...out.values()].sort((a, b) => Number(!!a.person) - Number(!!b.person) || b.active.length - a.active.length || b.waiting.length - a.waiting.length || a.person.localeCompare(b.person));
}

// ---- Board health ------------------------------------------------------------------

export const HEALTH = ['closedMismatch', 'openMismatch', 'stuck', 'noAssignee', 'noMilestone', 'untriaged', 'unmapped', 'noStatus', 'notOnBoard'] as const;
export type HealthKey = typeof HEALTH[number];

/** What somebody should look at, by kind of problem. Longest first. */
export function health(refs: Ref[], flows: Record<string, ProjectFlow>, now = Date.now()): Record<HealthKey, Ref[]> {
  const active = (r: Ref) => r.status?.kind === 'active' && r.issue.state === 'open';
  // only the first status can be a triage, and only if something else comes before work starts
  const isTriage = (r: Ref) => {
    const list = flows[r.project.id].statuses;

    return list[0].id === r.issue.status && list[0].kind === 'waiting' && list[1].kind === 'waiting';
  };
  const test: Record<HealthKey, (r: Ref) => boolean> = {
    closedMismatch: (r) => r.issue.mismatch === 'closed',
    openMismatch:   (r) => r.issue.mismatch === 'open',
    stuck:          (r) => r.stuck,
    noAssignee:     (r) => active(r) && !r.issue.assignees.length,
    noMilestone:    (r) => active(r) && !r.issue.milestone,
    untriaged:      (r) => isTriage(r) && daysSince(r.issue.since, now) >= STUCK_DAYS,
    unmapped:       (r) => !r.status && r.issue.reason === 'unmapped',
    noStatus:       (r) => !r.status && r.issue.reason === 'noStatus',
    notOnBoard:     (r) => !r.status && r.issue.reason === 'notOnBoard',
  };

  return Object.fromEntries(HEALTH.map((k) => [k, refs.filter(test[k]).sort((a, b) => Date.parse(a.issue.since) - Date.parse(b.issue.since))])) as Record<HealthKey, Ref[]>;
}

export interface OverLimit { project: Project; status: WorkflowStatus; count: number; limit: number }

export function overLimits(projects: Project[], flows: Record<string, ProjectFlow>): OverLimit[] {
  return projects.flatMap((project) => (flows[project.id]?.statuses ?? []).flatMap((status) => {
    const count = flows[project.id].issues.filter((i) => i.status === status.id).length;

    return status.limit && status.kind !== 'done' && count > status.limit ? [{
      project, status, count, limit: status.limit
    }] : [];
  }));
}

/** A list to paste into an issue or a chat. */
export const asMarkdown = (groups: { title: string; refs: Ref[] }[]) => groups.filter((g) => g.refs.length).map((g) => [
  `### ${ g.title } (${ g.refs.length })`, '', ...g.refs.map((r) => `- [ ] [${ r.project.owner }/${ r.project.repo }#${ r.issue.number }](${ r.issue.htmlUrl }) ${ r.issue.title.replace(/([\\`*_[\]<>])/g, '\\$1') }`), '',
].join('\n')).join('\n');

