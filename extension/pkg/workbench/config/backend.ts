/**
 * Where the Go backend runs, and how the extension reaches it.
 *
 * The extension never talks to the backend directly. Every call goes through
 * Rancher and the Kubernetes API service proxy:
 *
 *   /k8s/clusters/<cluster>/api/v1/namespaces/<ns>/services/http:<svc>:<port>/proxy/<path>
 *
 * Rancher authenticates the user from their session, and Kubernetes RBAC
 * (verbs on `services/proxy`) decides whether they may reach the backend.
 * Same path in `yarn dev` and in the installed extension, so auth behaves the
 * same everywhere.
 */
export interface BackendTarget {
  cluster: string;
  namespace: string;
  service: string;
  port: number;
}

export const DEFAULT_BACKEND: BackendTarget = {
  cluster:   'local',
  namespace: 'workbench',
  service:   'workbench',
  port:      8080,
};

/** Where `make dev-deploy` / `make dev-up` put the backend. */
export const DEV_NAMESPACE = 'workbench-dev';

/**
 * True under `yarn dev`: the dashboard's webpack config replaces
 * `process.env.dev` with `true` there. The packaged extension does not define
 * it, so the bare `process` reference throws and we fall back to false.
 */
export function isDevServer(): boolean {
  try {
    return process.env.dev === true as unknown;
  } catch {
    return false;
  }
}

/**
 * Manual override, e.g. to point at someone else's namespace. In the browser
 * console:
 *
 *   localStorage.setItem('workbench.backend', JSON.stringify({ namespace: 'other-ns' }))
 *
 * Remove the key to go back to the default.
 */
export const OVERRIDE_KEY = 'workbench.backend';

export function backendTarget(): BackendTarget {
  const base = isDevServer() ? { ...DEFAULT_BACKEND, namespace: DEV_NAMESPACE } : DEFAULT_BACKEND;

  try {
    const raw = window.localStorage.getItem(OVERRIDE_KEY);

    if (raw) {
      return { ...base, ...JSON.parse(raw) };
    }
  } catch {
    // ignore malformed override / unavailable storage
  }

  return base;
}

/** Kubernetes API path of Workbench resources, next to the backend that watches them. */
export function resourceUrl(plural: string, name = '', target: BackendTarget = backendTarget()): string {
  const base = `/k8s/clusters/${ encodeURIComponent(target.cluster) }/apis/workbench.cattle.io/v1alpha1/namespaces/${ encodeURIComponent(target.namespace) }/${ plural }`;

  return name ? `${ base }/${ encodeURIComponent(name) }` : base;
}

export function backendUrl(path: string, target: BackendTarget = backendTarget()): string {
  const {
    cluster, namespace, service, port
  } = target;
  const clean = path.replace(/^\/+/, '');

  return `/k8s/clusters/${ encodeURIComponent(cluster) }/api/v1/namespaces/${ encodeURIComponent(namespace) }/services/http:${ encodeURIComponent(service) }:${ port }/proxy/${ clean }`;
}
