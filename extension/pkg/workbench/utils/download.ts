import type { Project } from '../composables/useBackend';
import { toCsv } from './reports/history';

export function downloadCsv(name: string, rows: unknown[][]): void {
  const url = URL.createObjectURL(new Blob([toCsv(rows)], { type: 'text/csv' }));
  const a = document.createElement('a');

  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export const searchUrl = (owner: string, repo: string, q: string) => `https://github.com/${ owner }/${ repo }/issues?q=${ encodeURIComponent(q) }`;

/** Where a project's issues are: its own repository, or another one. */
export function issueRepo(p: Pick<Project, 'owner' | 'repo' | 'issues'>): { owner: string; repo: string; url: string } {
  const [owner, repo] = p.issues?.repository?.split('/') ?? [p.owner, p.repo];

  return {
    owner, repo, url: `https://github.com/${ owner }/${ repo }`
  };
}

/** Narrows a GitHub search to the project's issues: one of its labels, if it has any. */
export function labelQualifier(p: Pick<Project, 'issues'>): string {
  const labels = p.issues?.labels ?? [];

  return labels.length ? ` label:${ labels.map((l) => JSON.stringify(l)).join(',') }` : '';
}

/** Searches the project's issues. */
export function issueSearchUrl(p: Pick<Project, 'owner' | 'repo' | 'issues'>, q: string): string {
  const r = issueRepo(p);

  return searchUrl(r.owner, r.repo, q + labelQualifier(p));
}
