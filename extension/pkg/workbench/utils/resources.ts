import type { PlanKind, PlanSchedule, ReleasePlanInput } from '../composables/useBackend';

export const PLAN_KINDS: PlanKind[] = ['major', 'minor', 'patch'];

/** The dates of a milestone that were set in Mission Control, as YYYY-MM-DD. */
export interface MilestoneDates {
  /** The release; without it GitHub's due date */
  date?: string;
  featureComplete?: string;
  bugComplete?: string;
  codeComplete?: string;
  codeFreeze?: string;
}

export interface ReleaseDate extends MilestoneDates {
  milestone: string;
}

/**
 * Accepts https://github.com/owner/repo[.git][/anything], github.com/owner/repo,
 * git@github.com:owner/repo.git or owner/repo.
 */
export function parseRepository(raw: string): { owner: string; name: string } | undefined {
  const m = raw.trim().match(/^(?:(?:https?:\/\/)?(?:www\.)?github\.com\/|git@github\.com:)?([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)(\/.*)?$/i);

  if (!m || m[1].toLowerCase().endsWith('github.com') || (m[3] && !/github\.com/i.test(raw))) {
    return undefined;
  }
  const name = m[2].replace(/\.git$/, '');

  return name ? { owner: m[1], name } : undefined;
}

/** Valid resource names for a label, in order of preference. */
export function resourceNames(...labels: string[]): string[] {
  const slugs = labels.map((l) => l.toLowerCase().replace(/[^a-z0-9]+/g, '-').slice(0, 50).replace(/^-+|-+$/g, '') || 'item');
  const last = slugs[slugs.length - 1];

  return [...slugs, ...[2, 3, 4, 5, 6, 7, 8, 9].map((n) => `${ last }-${ n }`)];
}

/** Steps of a schedule. For a merge patch, the other mode's steps are removed with null. */
function scheduleSpec(p: PlanSchedule, none: null | undefined) {
  const separate = p.mode === 'separate';

  return {
    mode:                p.mode,
    featureCompleteDays: separate ? p.featureCompleteDays : none,
    bugCompleteDays:     separate ? p.bugCompleteDays : none,
    codeCompleteDays:    separate ? none : p.codeCompleteDays,
    codeFreezeDays:      p.codeFreezeDays,
  };
}

/** Spec of a ReleasePlan; a merge patch removes what is not used with null. */
export function planSpec(p: ReleasePlanInput, forPatch = false) {
  const none = forPatch ? null : undefined;
  const overrides = Object.fromEntries(PLAN_KINDS.map((k) => {
    const o = p.overrides[k];

    return [k, o ? scheduleSpec(o, none) : none];
  }));

  return {
    displayName: p.name.trim(),
    description: p.description.trim() || none,
    ...scheduleSpec(p, none),
    overrides:   PLAN_KINDS.some((k) => p.overrides[k]) ? overrides : none,
  };
}

/** Sets the dates of a milestone; one without any is taken out of the list. */
export function withReleaseDate(dates: ReleaseDate[], milestone: string, set: MilestoneDates | null): ReleaseDate[] {
  const rest = dates.filter((d) => d.milestone !== milestone);
  const kept = Object.fromEntries(Object.entries(set ?? {}).filter(([k, v]) => k !== 'milestone' && v)) as MilestoneDates;

  return Object.keys(kept).length ? [...rest, { milestone, ...kept }] : rest;
}
