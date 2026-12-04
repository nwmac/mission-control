/** Every cached issue and pull request of a project: the input of all reports. */

export type Status = 'o' | 'c' | 'n' | 'm';

type RawItem = [0 | 1, number, number, number | null, Status, number, number[], number, 0 | 1, -1 | 0 | 1, number | null, number, string];

/** As sent by the backend; see internal/api/history.go */
export interface RawHistory {
  today: number;
  defaultBranch: string;
  releases: [string, number][];
  labels: string[];
  people: string[];
  milestones: string[];
  items: RawItem[];
}

export interface Item {
  isPr: boolean;
  number: number;
  /** Days since 1970 (UTC) */
  created: number;
  closed: number | null;
  /** open, completed (issue) or closed unmerged (PR), not planned, merged */
  status: Status;
  milestone: string;
  labels: string[];
  author: string;
  bot: boolean;
  /** Merged into the default branch, as opposed to a backport */
  toDefault: boolean;
  mergeDays: number | null;
  closer: string;
  title: string;
}

export interface History extends Omit<RawHistory, 'items' | 'people' | 'milestones'> {
  items: Item[];
}

export function decodeHistory(raw: RawHistory): History {
  const { people, milestones, ...rest } = raw;

  return {
    ...rest,
    items: raw.items.map((r) => ({
      isPr:      r[0] === 1,
      number:    r[1],
      created:   r[2],
      closed:    r[3],
      status:    r[4],
      milestone: milestones[r[5]] ?? '',
      labels:    r[6].map((i) => raw.labels[i]),
      author:    people[r[7]] ?? '',
      bot:       r[8] === 1,
      toDefault: r[9] === 1,
      mergeDays: r[10],
      closer:    people[r[11]] ?? '',
      title:     r[12],
    })),
  };
}

const DAY = 86400000;

export const dayToDate = (day: number) => new Date(day * DAY);
export const isoDay = (day: number) => dayToDate(day).toISOString().slice(0, 10);
export const toDay = (d: Date) => Math.floor(d.getTime() / DAY);

/** Number with at most one decimal, or a dash. */
export const num = (n: number | null | undefined) => (n === null || n === undefined ? '—' : n.toLocaleString(undefined, { maximumFractionDigits: 1 }));

export function round1(n: number): number {
  return Number(n.toFixed(1));
}

/** How a project's labels are read. Comes from the SoftwareProject, with these defaults. */
export interface LabelRules {
  bugLabels: string[];
  featureLabels: string[];
  debtLabels: string[];
  trackedLabels: string[];
  areaPrefixes: string[];
}

export const DEFAULT_RULES: LabelRules = {
  bugLabels:     ['kind/bug', 'kind/bug-qa', 'regression'],
  featureLabels: ['kind/enhancement', 'kind/feature'],
  debtLabels:    ['kind/tech-debt'],
  trackedLabels: ['kind/bug', 'kind/enhancement', 'JIRA'],
  areaPrefixes:  ['area/', 'product/'],
};

export function labelRules(own?: Partial<LabelRules>): LabelRules {
  const rules = { ...DEFAULT_RULES };

  (Object.keys(rules) as (keyof LabelRules)[]).forEach((k) => {
    if (own?.[k]?.length) {
      rules[k] = own[k];
    }
  });

  return rules;
}

/** 0 bug, 1 enhancement, 2 tech debt, 3 other */
export const KINDS = ['bug', 'feature', 'debt', 'other'] as const;

export function kindOf(labels: string[], rules: LabelRules): 0 | 1 | 2 | 3 {
  const has = (list: string[]) => labels.some((l) => list.includes(l));

  if (has(rules.bugLabels)) {
    return 0;
  }
  if (has(rules.featureLabels)) {
    return 1;
  }

  return has(rules.debtLabels) ? 2 : 3;
}

export const isArea = (label: string, rules: LabelRules) => rules.areaPrefixes.some((p) => label.startsWith(p));

/** Labels in use, most used first. */
export function labelCounts(items: Pick<Item, 'labels'>[]): [string, number][] {
  const n = new Map<string, number>();

  items.forEach((i) => i.labels.forEach((l) => n.set(l, (n.get(l) ?? 0) + 1)));

  return [...n].sort((a, b) => b[1] - a[1]);
}

export function toCsv(rows: unknown[][]): string {
  const cell = (v: unknown) => {
    let s = v === null || v === undefined ? '' : String(v);

    // Titles come from GitHub: don't let a spreadsheet run one as a formula
    if (typeof v === 'string' && /^[=+\-@\t\r]/.test(s)) {
      s = `'${ s }`;
    }

    return /[",\n\r]/.test(s) ? `"${ s.replace(/"/g, '""') }"` : s;
  };

  return rows.map((r) => r.map(cell).join(',')).join('\n');
}
