import type { ProjectFlow, WorkflowStatus, WorkIssue } from '../composables/useBackend';

export const KINDS: WorkflowStatus['kind'][] = ['waiting', 'active', 'done'];
export const MAX_STATUSES = 8;
export const MAX_LIMIT = 9999;
/** Days without a change of status after which active work needs attention */
export const STUCK_DAYS = 14;
/** Select value of board statuses that are deliberately not part of the workflow */
export const LEFT_OUT = '-';

export const REASONS = ['unmapped', 'noStatus', 'notOnBoard', 'leftOut'] as const;

// In this order, neighbours can also be told apart with colour blindness, whatever the
// number of statuses. "Done" always has the colour closed issues have in the reports.
const HUES = [3, 6, 4, 2, 0, 1, 7];
const DONE = 5;

/** A theme colour for every status, by ID: for charts. */
export function statusTokens(statuses: WorkflowStatus[]): Record<string, string> {
  let n = 0;

  return Object.fromEntries(statuses.map((s) => [s.id, `sizzle-${ s.kind === 'done' ? DONE : HUES[n++ % HUES.length] }`]));
}

/** A CSS colour for every status, by ID. */
export const statusColors = (statuses: WorkflowStatus[]): Record<string, string> => Object.fromEntries(Object.entries(statusTokens(statuses)).map(([id, token]) => [id, `rgb(var(--${ token }))`]));

export const daysSince = (iso: string, now = Date.now()) => Math.max(0, Math.floor((now - new Date(iso).getTime()) / 86400000));

export function isStuck(i: WorkIssue, statuses: WorkflowStatus[], now = Date.now()): boolean {
  return i.state === 'open' && statuses.find((s) => s.id === i.status)?.kind === 'active' && daysSince(i.since, now) >= STUCK_DAYS;
}

export function countBy(issues: WorkIssue[]): Record<string, number> {
  const out: Record<string, number> = {};

  issues.forEach((i) => {
    if (i.status) {
      out[i.status] = (out[i.status] ?? 0) + 1;
    }
  });

  return out;
}

/** Longest in the status first, or for finished work the latest first. */
export function inStatus(issues: WorkIssue[], s: WorkflowStatus): WorkIssue[] {
  const sign = s.kind === 'done' ? -1 : 1;

  return issues.filter((i) => i.status === s.id).sort((a, b) => sign * (Date.parse(a.since) - Date.parse(b.since)) || a.number - b.number);
}

// What boards call these, most specific first: "Ready for QA" is QA, "QA review" too
const MEANINGS = [
  /\b(done|closed?|completed?|released|shipped|merged|resolved|finished)\b/,
  /\b(qa|tests?|testing|verif(y|ying|ication)|validat(e|ing|ion)|acceptance)\b/,
  /\b(reviews?|reviewing|prs?|pull requests?)\b/,
  /\b(triage|new|incoming|inbox|needs info)\b/,
  /\b(working|progress|doing|developing|development|implementing|started|coding)\b/,
  /\b(backlog|to-?do|to do|ready|next( up)?|up next|planned|queued?)\b/,
];
const meaning = (name: string) => MEANINGS.findIndex((m) => m.test(name.toLowerCase()));

/** The status a board status probably stands for; undefined if its name does not tell. */
export function suggestStatus(name: string, statuses: WorkflowStatus[]): string | undefined {
  const same = statuses.find((s) => s.name.trim().toLowerCase() === name.trim().toLowerCase());
  const m = meaning(name);

  return (same ?? (m < 0 ? undefined : statuses.find((s) => meaning(s.name) === m)))?.id;
}

export interface MappingRow {
  option: string;
  optionID: string;
  color: string;
  /** a status, LEFT_OUT, or '' while undecided */
  status: string;
  suggested: boolean;
}

/** What the mapping dialog starts with: what is mapped now, and suggestions for the rest. */
export function mappingRows(flow: ProjectFlow, field: string): MappingRow[] {
  const options = flow.fields.find((f) => f.name === field)?.options ?? [];

  return options.map((o) => {
    const now = field === flow.field ? flow.options.find((x) => x.id === o.id) : undefined;
    const status = now?.leftOut ? LEFT_OUT : now?.status;
    const guess = status ? undefined : suggestStatus(o.name, flow.statuses);

    return {
      option: o.name, optionID: o.id, color: o.color, status: status || guess || '', suggested: !!guess
    };
  });
}

/** `spec.workflow` of a project, as a merge patch. */
export function mappingSpec(field: string, rows: MappingRow[], noStatus: string, notOnBoard: string, limits: Record<string, string> = {}) {
  const own = Object.entries(limits).filter(([, v]) => /^\d+$/.test(v.trim())).map(([status, v]) => ({ status, limit: Math.min(Number(v), MAX_LIMIT) }));

  return {
    field,
    statuses: rows.filter((r) => r.status).map((r) => ({
      option: r.option, optionID: r.optionID, ...(r.status === LEFT_OUT ? {} : { status: r.status })
    })),
    noStatus:   noStatus || null,
    notOnBoard: notOnBoard || null,
    limits:     own.length ? own : null,
  };
}

/** An ID for a new status, different from those that are or were in use. */
export function statusId(name: string, taken: string[]): string {
  const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').slice(0, 30).replace(/^-+|-+$/g, '') || 'status';
  let id = slug;

  for (let n = 2; taken.includes(id); n++) {
    id = `${ slug }-${ n }`;
  }

  return id;
}

/** What is wrong with a workflow, as the last part of a translation key. */
export function workflowProblem(list: Pick<WorkflowStatus, 'name' | 'kind'>[]): string | undefined {
  const names = list.map((s) => s.name.trim().toLowerCase());

  if (names.some((n) => !n)) {
    return 'emptyName';
  }
  if (new Set(names).size < names.length) {
    return 'sameName';
  }
  if (!list.some((s) => s.kind === 'done')) {
    return 'noDone';
  }
  if (!list.some((s) => s.kind !== 'done')) {
    return 'onlyDone';
  }

  return undefined;
}
