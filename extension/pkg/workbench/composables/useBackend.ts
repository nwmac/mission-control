import { useStore } from 'vuex';
import { backendTarget, backendUrl, BackendTarget, resourceUrl } from '../config/backend';
import { parseRepository, planSpec, resourceNames, withReleaseDate } from '../utils/resources';
import type { LabelRules, RawHistory } from '../utils/reports/history';
import type { RawFlowHistory } from '../utils/flow/history';
import type { MilestoneDates, ReleaseDate } from '../utils/resources';
import type { KeyStep } from '../utils/schedule';

export interface VersionInfo {
  version: string;
  /** UTC build stamp, YYYYMMDD.HHMMSS ("unstamped-..." if not set at build time) */
  build: string;
  startedAt: string;
  /** projects and plans in the old database that have not been imported as resources */
  legacyPending?: number;
}

export interface GitHubRelease {
  tag: string;
  name: string;
  url: string;
  publishedAt: string;
}

export interface GitHubRepo {
  fullName: string;
  name: string;
  description: string;
  htmlUrl: string;
  archived: boolean;
  private: boolean;
  pushedAt: string;
  latestRelease?: GitHubRelease;
  /** Picture of the owner */
  avatarUrl?: string;
}

export interface Milestone {
  number: number;
  title: string;
  description: string;
  state: 'open' | 'closed';
  dueOn?: string;
  openIssues: number;
  closedIssues: number;
  htmlUrl: string;
  updatedAt: string;
  closedAt?: string;
  /** Where dueOn comes from: a date set in Mission Control overrides GitHub's due date */
  dueSource?: 'github' | 'workbench';
  /** Key dates before the release that were set for it */
  steps?: Partial<Record<KeyStep, string>>;
  /** The due date on GitHub, also when dueOn was set in Mission Control */
  githubDueOn?: string;
}

export interface Issue {
  number: number;
  isPr: boolean;
  title: string;
  state: 'open' | 'closed';
  author: string;
  labels: string[];
  htmlUrl: string;
  updatedAt: string;
}

/** A status of the development workflow. Projects refer to its `id`, which never changes. */
export interface WorkflowStatus {
  id: string;
  name: string;
  kind: 'waiting' | 'active' | 'done';
  /** How many issues of a project should have it at most */
  limit?: number;
}

export interface Workflow {
  statuses: WorkflowStatus[];
  /** 0 if it has not been configured: these are the defaults */
  generation: number;
  defaults: WorkflowStatus[];
}

/** `spec.workflow` of a project. A board status without `status` is left out on purpose. */
export interface StatusMapping {
  field?: string;
  statuses?: { option: string; optionID?: string; status?: string }[];
  noStatus?: string | null;
  notOnBoard?: string | null;
  /** Where the project differs from the workflow's limits; 0 is no limit */
  limits?: { status: string; limit: number }[] | null;
}

/** An open or recently completed issue and where it is in the workflow. */
export interface WorkIssue {
  number: number;
  title: string;
  state: 'open' | 'closed';
  author: string;
  assignees: string[];
  labels: string[];
  milestone: string;
  htmlUrl: string;
  /** '' if it is not in the workflow, for this reason: */
  status: string;
  reason?: 'unmapped' | 'leftOut' | 'noStatus' | 'notOnBoard';
  /** What the board says */
  board?: string;
  since: string;
  createdAt: string;
  closedAt?: string;
  /** The board contradicts the issue, which is closed or open */
  mismatch?: 'closed' | 'open';
}

export type FlowState = 'ok' | 'noBoard' | 'notCached' | 'noField';

export interface ProjectFlow {
  state: FlowState;
  statuses: WorkflowStatus[];
  /** Days that completed issues are included for */
  doneDays: number;
  field: string;
  fields: { name: string; options: { id: string; name: string; color: string }[] }[];
  options: { id: string; name: string; color: string; status: string; leftOut: boolean; source: 'saved' | 'name' | '' }[];
  mapping: StatusMapping | null;
  issues: WorkIssue[];
}

export interface WorkflowSummary {
  statuses: WorkflowStatus[];
  doneDays: number;
  projects: Record<string, {
    state: FlowState; counts: Record<string, number>; outside: Record<string, number>; mismatch: number; unmapped: number; limits: Record<string, number>;
  }>;
}

/** A change of status. `from` is '' if there was none, or it is not known. */
export interface Move {
  project: string;
  number: number;
  from: string;
  to: string;
  board: string;
  at: string;
}

export interface Label {
  name: string;
  /** hex without '#' */
  color: string;
  description: string;
}

export type SyncState = 'never' | 'running' | 'ok' | 'partial' | 'error';

export interface Project {
  /** resource name */
  id: string;
  generation: number;
  name: string;
  owner: string;
  repo: string;
  boardUrl: string;
  releasePlanId: string | null;
  /** Name of the GitHub token it is synced with, '' if none is chosen */
  token: string;
  /** That token exists */
  tokenOk: boolean;
  /** Has everything been read from GitHub yet? */
  cache: { complete: boolean; progress: number };
  github: GitHubRepo;
  reports?: Partial<LabelRules>;
  workflow?: StatusMapping;
  /** Where its issues are, if not in its own repository, and which of them belong to it */
  issues?: IssueSource;
  sync: { status: SyncState; message?: string; startedAt?: string; finishedAt?: string };
  summary: {
    openIssues: number;
    openPrs: number;
    labels: number;
    openMilestones: number;
    nextMilestone: Milestone | null;
  };
  board: { title: string; url: string; closed: boolean; itemCount: number; updatedAt: string } | null;
  createdAt: string;
}

/** `spec.issues` of a project */
export interface IssueSource {
  /** owner/name */
  repository?: string;
  /** Issues need one of these */
  labels?: string[];
}

export interface ProjectChanges {
  name?: string;
  boardUrl?: string;
  releasePlanId?: string | null;
  token?: string;
  /** null for the project's own issues, all of them */
  issues?: IssueSource | null;
}

/** A GitHub token kept by the backend, which never gives out its value. */
export interface GitHubToken {
  name: string;
  login: string;
  /** Of a classic token, as GitHub lists them; '' for a fine-grained one */
  scopes: string;
  readable: boolean;
  updatedAt: string;
  projectCount: number;
}

export type PlanMode = 'separate' | 'combined';

export interface PlanSchedule {
  mode: PlanMode;
  featureCompleteDays: number;
  bugCompleteDays: number;
  codeCompleteDays: number;
  codeFreezeDays: number;
}

export type PlanKind = 'major' | 'minor' | 'patch';

/** A default schedule, and those of the kinds of releases that differ from it. */
export interface ReleasePlanInput extends PlanSchedule {
  name: string;
  description: string;
  overrides: Partial<Record<PlanKind, PlanSchedule>>;
}

export interface ReleasePlan extends ReleasePlanInput {
  /** resource name */
  id: string;
  generation: number;
  createdAt: string;
}

/** Error from a backend call. `status` is 0 when no HTTP status was available. */
export class BackendError extends Error {
  constructor(public status: number, message: string) {
    super(message);
    this.name = 'BackendError';
  }
}

/** Shape of errors rejected by the shell's request action (axios-based). */
interface ShellRequestError {
  _status?: number;
  status?: number | string;
  code?: number | string;
  message?: string;
  error?: string;
  response?: { status?: number; data?: { error?: string; message?: string } };
}

export function toBackendError(e: unknown): BackendError {
  if (e instanceof BackendError) {
    return e;
  }
  const err = (e ?? {}) as ShellRequestError;
  // a Kubernetes Status object has status 'Failure' and the HTTP status in code
  const status = [err._status, err.response?.status, err.status, err.code].find((x): x is number => typeof x === 'number') ?? 0;
  // the backend answers { error }, the Kubernetes API { message }
  const message = err.response?.data?.error ?? err.response?.data?.message ?? err.error ?? err.message ?? String(e);

  return new BackendError(status, message);
}

const API_VERSION = 'workbench.cattle.io/v1alpha1';
const SETTLE_MS = 5000;

/** The Kubernetes API drops fields its CRD does not know. */
function stored(ok: boolean) {
  if (!ok) {
    throw new BackendError(0, 'The cluster has an older version of the Workbench CRDs that cannot store this. Run make crds, or restart ./dev.');
  }
}

interface Resource {
  metadata: { name: string; generation: number; resourceVersion: string };
  spec: { releaseDates?: ReleaseDate[]; reports?: Partial<LabelRules>; workflow?: StatusMapping; issues?: IssueSource; githubToken?: string; overrides?: Partial<Record<PlanKind, unknown>> };
}

/**
 * Projects and release plans are custom resources: they are read, joined with cached
 * GitHub data, from the backend, and written straight to the Kubernetes API as the
 * signed-in user. Requests go through the shell's `management/request`, which sends the
 * Rancher session and CSRF header.
 */
export function useBackend() {
  const store = useStore();
  const target: BackendTarget = backendTarget();

  async function request<T>(method: string, url: string, data?: unknown, contentType = 'application/json'): Promise<T> {
    try {
      return await store.dispatch('management/request', {
        url,
        method,
        data,
        headers:              { 'Content-Type': contentType },
        redirectUnauthorized: false,
      });
    } catch (e) {
      throw toBackendError(e);
    }
  }

  const call = <T>(method: string, path: string, data?: unknown) => request<T>(method, backendUrl(path, target), data);
  const url = (plural: string, name?: string) => resourceUrl(plural, name, target);

  /** Changes the dates of the milestones; `extra` goes into the same patch of the spec. */
  async function changeDates(id: string, change: (dates: ReleaseDate[]) => ReleaseDate[], extra: Record<string, unknown> = {}) {
    for (let attempt = 1; ; attempt++) {
      const current = await request<Resource>('get', url('softwareprojects', id));

      try {
        // The patch replaces the whole list, so only if nobody changed it meanwhile
        return await projectSettled(await patch('softwareprojects', id, {
          metadata: { resourceVersion: current.metadata.resourceVersion },
          spec:     { releaseDates: change(current.spec.releaseDates ?? []), ...extra },
        }));
      } catch (e) {
        if (toBackendError(e).status !== 409 || attempt === 5) {
          throw e;
        }
      }
    }
  }
  const project = (id: string) => `api/projects/${ encodeURIComponent(id) }`;
  const patch = (plural: string, name: string, body: unknown) => request<Resource>('patch', url(plural, name), body, 'application/merge-patch+json');

  const getProject = (id: string) => call<Project>('get', project(id));
  const getWorkflow = () => call<Workflow>('get', 'api/workflow');
  const listProjects = async() => (await call<{ projects: Project[] }>('get', 'api/projects')).projects ?? [];
  const listReleasePlans = async() => (await call<{ releasePlans: ReleasePlan[] }>('get', 'api/release-plans')).releasePlans ?? [];

  /** The backend sees a change a moment after the Kubernetes API accepted it: wait for that. */
  async function settled<T extends { generation: number }>(saved: Resource, read: () => Promise<T | undefined>): Promise<T> {
    const deadline = Date.now() + SETTLE_MS;

    for (;;) {
      const v = await read().catch((e) => {
        if (toBackendError(e).status !== 404) {
          throw e;
        }

        return undefined;
      });

      if (v && v.generation >= saved.metadata.generation) {
        return v;
      }
      if (Date.now() > deadline) {
        throw new BackendError(0, `Saved, but the backend has not picked up ${ saved.metadata.name } yet. Reload the page in a moment.`);
      }
      await new Promise((resolve) => setTimeout(resolve, 150));
    }
  }

  const projectSettled = (r: Resource) => settled(r, () => getProject(r.metadata.name));
  const planSettled = (r: Resource) => settled(r, async() => (await listReleasePlans()).find((p) => p.id === r.metadata.name));

  /** Creates under the first name that is free. */
  async function create(kind: string, plural: string, names: string[], spec: unknown): Promise<Resource> {
    for (const name of names) {
      try {
        return await request<Resource>('post', url(plural), {
          apiVersion: API_VERSION, kind, metadata: { name, namespace: target.namespace }, spec
        });
      } catch (e) {
        if (toBackendError(e).status !== 409) {
          throw e;
        }
      }
    }
    throw new BackendError(409, `The name ${ names[0] } is already taken`);
  }

  return {
    target,
    version: () => call<VersionInfo>('get', 'api/version'),

    listProjects,
    /** Open milestones of every project, by project */
    listSchedule: async() => (await call<{ milestones: Record<string, Milestone[]> }>('get', 'api/schedule')).milestones ?? {},
    getProject,
    async createProject(repository: string, token: string) {
      const repo = parseRepository(repository);

      if (!repo) {
        throw new BackendError(400, 'Enter a GitHub repository URL, e.g. https://github.com/rancher/dashboard');
      }
      const full = `${ repo.owner }/${ repo.name }`;

      if ((await listProjects()).some((p) => `${ p.owner }/${ p.repo }`.toLowerCase() === full.toLowerCase())) {
        throw new BackendError(409, `${ full } is already a project`);
      }

      const saved = await create('SoftwareProject', 'softwareprojects', resourceNames(repo.name, `${ repo.owner }-${ repo.name }`), {
        repository: full, displayName: repo.name, githubToken: token
      });

      stored(!!saved.spec.githubToken);

      return projectSettled(saved);
    },
    async updateProject(id: string, changes: ProjectChanges) {
      // merge patch: null removes a field, undefined leaves it alone
      const saved = await patch('softwareprojects', id, {
        spec: {
          displayName: changes.name?.trim(),
          boardURL:    changes.boardUrl === undefined ? undefined : changes.boardUrl.trim() || null,
          releasePlan: changes.releasePlanId,
          githubToken: changes.token,
          issues:      changes.issues,
        }
      });

      stored((!changes.token || !!saved.spec.githubToken) && (!changes.issues || !!saved.spec.issues));

      return projectSettled(saved);
    },
    deleteProject: (id: string) => request<void>('delete', url('softwareprojects', id)),

    listMilestones:  async(id: string) => (await call<{ milestones: Milestone[] }>('get', `${ project(id) }/milestones`)).milestones ?? [],
    /** Dates are YYYY-MM-DD. null, or none, removes what was set: GitHub's due date is used again. */
    setReleaseDates: (id: string, milestone: string, dates: MilestoneDates | null) => changeDates(id, (all) => withReleaseDate(all, milestone, dates)),
    /**
     * Gives milestones key dates, as their project's release plan used to, and stops using
     * that plan.
     */
    copyPlanDates:   (id: string, dates: ReleaseDate[]) => changeDates(id, (all) => dates.reduce((list, d) => {
      const { milestone, ...rest } = d;

      return withReleaseDate(list, milestone, { ...list.find((x) => x.milestone === milestone), ...rest });
    }, all), { releasePlan: null }),
    /** Most recently updated first */
    listOpenIssues: async(id: string) => (await call<{ issues: Issue[] }>('get', `${ project(id) }/issues?state=open&limit=20000`)).issues ?? [],
    listLabels:     async(id: string) => (await call<{ labels: Label[] }>('get', `${ project(id) }/labels`)).labels ?? [],
    /** Starts a background sync; poll the project until sync.status is no longer 'running'. */
    syncProject:    (id: string, full = false) => call<Project>('post', `${ project(id) }/sync${ full ? '?full=true' : '' }`, {}),

    /** Everything the issue reports need, from the cache */
    getHistory: (id: string) => call<RawHistory>('get', `${ project(id) }/history`),
    /** How the reports read the project's labels */
    async setReports(id: string, rules: LabelRules) {
      const saved = await patch('softwareprojects', id, { spec: { reports: rules } });

      stored(!!saved.spec.reports);

      return projectSettled(saved);
    },

    getWorkflow,
    /** There is one workflow: it is created the first time it is changed. */
    async saveWorkflow(statuses: WorkflowStatus[]): Promise<Workflow> {
      const plural = 'developmentworkflows';
      const spec = { statuses };
      const orNot = (e: unknown) => {
        if (toBackendError(e).status !== 404) {
          throw e;
        }

        return undefined;
      };
      const saved = await patch(plural, 'default', { spec }).catch(orNot) ??
        await request<Resource>('post', url(plural), {
          apiVersion: API_VERSION, kind: 'DevelopmentWorkflow', metadata: { name: 'default', namespace: target.namespace }, spec
        }).catch(orNot);

      stored(!!saved);

      return settled(saved as Resource, getWorkflow);
    },
    getProjectFlow:      (id: string) => call<ProjectFlow>('get', `${ project(id) }/workflow`),
    /** Issues of each open milestone by status, by project and milestone title */
    getWorkflowReleases: () => call<{ statuses: WorkflowStatus[]; projects: Record<string, Record<string, Record<string, number>>> }>('get', 'api/workflow/releases'),
    getWorkflowSummary:  () => call<WorkflowSummary>('get', 'api/workflow/summary'),
    /** Every project's, by project */
    getFlows:            async() => (await call<{ projects: Record<string, ProjectFlow> }>('get', 'api/workflow/issues')).projects ?? {},
    getMoves:            async(days: number) => (await call<{ moves: Move[] }>('get', `api/workflow/moves?days=${ days }`)).moves ?? [],
    getFlowHistory:      (id: string) => call<RawFlowHistory>('get', `${ project(id) }/workflow/history`),
    async setProjectWorkflow(id: string, workflow: StatusMapping) {
      const saved = await patch('softwareprojects', id, { spec: { workflow } });

      stored(!!saved.spec.workflow);

      return projectSettled(saved);
    },

    listTokens:   async() => (await call<{ tokens: GitHubToken[] }>('get', 'api/tokens')).tokens ?? [],
    createToken:  (name: string, token: string) => call<void>('post', 'api/tokens', { name, token }),
    replaceToken: (name: string, token: string) => call<void>('put', `api/tokens/${ encodeURIComponent(name) }`, { token }),
    deleteToken:  (name: string) => call<void>('delete', `api/tokens/${ encodeURIComponent(name) }`),

    listReleasePlans,
    async createReleasePlan(p: ReleasePlanInput) {
      const saved = await create('ReleasePlan', 'releaseplans', resourceNames(p.name), planSpec(p));

      stored(!Object.keys(p.overrides).length || !!saved.spec.overrides);

      return planSettled(saved);
    },
    async updateReleasePlan(id: string, p: ReleasePlanInput) {
      const saved = await patch('releaseplans', id, { spec: planSpec(p, true) });

      stored(!Object.keys(p.overrides).length || !!saved.spec.overrides);

      return planSettled(saved);
    },
    deleteReleasePlan: (id: string) => request<void>('delete', url('releaseplans', id)),
  };
}

export type Backend = ReturnType<typeof useBackend>;
