import type { NavigationGuard, RouteLocationNormalized, RouteLocationRaw, Router } from 'vue-router';

/**
 * Workbench is two products:
 *
 * - `workbench`: the project cards and settings. No side nav.
 * - `workbenchproject`: one software project, with a side nav. Extendable, so any UI
 *   extension can add pages to a project:
 *
 *     extension.extendProduct('workbenchproject', [{
 *       name: 'security', label: 'Security', component: () => import('./Security.vue'), sideMenu: { weight: 50 },
 *     }]);
 *
 *   The page gets the project's resource name from `route.query.project`.
 *
 * The name is in the query because the shell owns the path: `:cluster` must stay '_', or
 * the shell would try to load a Rancher cluster with that name. Side nav links don't carry
 * a query, so a guard adds the current project to them, whichever extension owns the page.
 */
export const HOME_ROUTE = 'workbench';
export const SETTINGS_ROUTE = 'workbench-settings';
export const PROJECT_PRODUCT = 'workbenchproject';
const STORAGE_KEY = 'workbench.project';

type ProjectPage = 'dashboard' | 'releases' | 'workflow';

export function projectRoute(id: string, page: ProjectPage = 'dashboard'): RouteLocationRaw {
  return {
    name:   `${ PROJECT_PRODUCT }-c-cluster-${ page }`,
    params: { cluster: '_' },
    query:  { project: id },
  };
}

export function projectIdOf(route: Pick<RouteLocationNormalized, 'query'>): string | undefined {
  const raw = route.query.project;

  // a Kubernetes resource name
  return typeof raw === 'string' && raw.length <= 253 && /^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/.test(raw) ? raw : undefined;
}

function remembered(): string | null {
  try {
    return window.sessionStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
}

/** Keeps `?project=` on every page of the project product. */
export const keepProject: NavigationGuard = (to, from, next) => {
  if (to.meta?.product !== PROJECT_PRODUCT) {
    return next();
  }

  const id = projectIdOf(to);

  if (id) {
    try {
      window.sessionStorage.setItem(STORAGE_KEY, id);
    } catch {
      // only a fallback for links that arrive without a project
    }

    return next();
  }

  const fallback = projectIdOf(from) ?? projectIdOf({ query: { project: remembered() } });

  return fallback ? next({
    path: to.path, query: { ...to.query, project: fallback }, hash: to.hash, replace: true
  }) : next({ name: HOME_ROUTE, replace: true });
};

const installed = new WeakSet<Router>();

export function installProjectGuard(router?: Router): void {
  if (router?.beforeEach && !installed.has(router)) {
    installed.add(router);
    router.beforeEach(keepProject);
  }
}
