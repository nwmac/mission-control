import type { Router } from 'vue-router';
import { importTypes } from '@rancher/auto-import';
import { IPlugin } from '@shell/core/types';
import { ProductChildCustomPage, ProductChildGroup, ProductMetadata, ProductMetadataSinglePage } from '@shell/core/plugin-products-external';
import { HOME_ROUTE, installProjectGuard, PROJECT_PRODUCT, SETTINGS_ROUTE } from './config/nav';

interface Context {
  app?: { router?: Router };
}

export default function(extension: IPlugin, context?: Context): void {
  // Auto-import model, detail, edit, l10n from the folders
  importTypes(extension);

  // Provide extension metadata from package.json
  extension.metadata = require('./package.json');

  installProjectGuard(context?.app?.router);

  // Project cards: a single page, so no side nav
  const workbench: ProductMetadataSinglePage = {
    name:      HOME_ROUTE,
    labelKey:  'workbench.productLabel',
    sideBar:   { icon: { svg: require('./assets/rocket.svg') } },
    component: () => import('./pages/ProjectsPage.vue'),
  };

  extension.addProduct(workbench);

  extension.addRoutes([
    {
      parent: 'plain',
      route:  {
        name:      SETTINGS_ROUTE,
        path:      '/workbench/settings',
        meta:      { product: HOME_ROUTE },
        component: () => import('./pages/SettingsPage.vue'),
      },
    },
    // Addresses used before Workbench lost its side nav (bookmarks, login landing page).
    // Without these, Harvester's catch-all routes would match them.
    { parent: 'plain', route: { path: '/workbench/c/:cluster/release-plans', redirect: { name: SETTINGS_ROUTE } } },
    { parent: 'plain', route: { path: '/workbench/c/:cluster/projects', redirect: { name: HOME_ROUTE } } },
  ] as Parameters<IPlugin['addRoutes']>[0]);

  // One software project: side nav, extendable by other extensions (see config/nav.ts)
  const dashboard: ProductChildCustomPage = {
    name:      'dashboard',
    labelKey:  'workbench.nav.dashboard',
    component: () => import('./pages/ProjectDashboardPage.vue'),
    sideMenu:  { weight: 1000 },
  };
  const releases: ProductChildCustomPage = {
    name:      'releases',
    labelKey:  'workbench.nav.releases',
    component: () => import('./pages/ReleasesPage.vue'),
    sideMenu:  { weight: 900 },
  };
  const workflow: ProductChildGroup = {
    name:     'development',
    labelKey: 'workbench.nav.workflow',
    sideMenu: {
      weight:   850,
      children: [
        {
          name: 'workflow', labelKey: 'workbench.nav.board', component: () => import('./pages/WorkflowPage.vue'), sideMenu: { weight: 60 }
        },
        {
          name: 'workflow-standup', labelKey: 'workbench.nav.standup', component: () => import('./pages/StandupPage.vue'), sideMenu: { weight: 50 }
        },
        {
          name: 'workflow-workload', labelKey: 'workbench.nav.workload', component: () => import('./pages/WorkloadPage.vue'), sideMenu: { weight: 40 }
        },
        {
          name: 'workflow-health', labelKey: 'workbench.nav.health', component: () => import('./pages/HealthPage.vue'), sideMenu: { weight: 30 }
        },
        {
          name: 'workflow-flow', labelKey: 'workbench.nav.flow', component: () => import('./pages/FlowPage.vue'), sideMenu: { weight: 20 }
        },
        {
          name: 'workflow-cycle', labelKey: 'workbench.nav.cycle', component: () => import('./pages/CycleTimePage.vue'), sideMenu: { weight: 10 }
        },
      ],
    },
  };
  const issues: ProductChildGroup = {
    name:     'issues',
    labelKey: 'workbench.nav.issues',
    sideMenu: {
      weight:   800,
      children: [
        {
          name: 'issue-trends', labelKey: 'workbench.nav.trends', component: () => import('./pages/IssueTrendsPage.vue'), sideMenu: { weight: 40 }
        },
        {
          name: 'issue-people', labelKey: 'workbench.nav.people', component: () => import('./pages/IssuePeoplePage.vue'), sideMenu: { weight: 30 }
        },
        {
          name: 'issue-delivery', labelKey: 'workbench.nav.delivery', component: () => import('./pages/IssueDeliveryPage.vue'), sideMenu: { weight: 20 }
        },
        {
          name: 'issue-compare', labelKey: 'workbench.nav.compare', component: () => import('./pages/IssueComparePage.vue'), sideMenu: { weight: 10 }
        },
      ],
    },
  };
  const project: ProductMetadata & { category: string } = {
    name:       PROJECT_PRODUCT,
    labelKey:   'workbench.projectProductLabel',
    extendable: true,
    // The shell leaves this category out of the main menu; projects are opened from their cards
    category:   'legacy',
  };

  extension.addProduct(project, [dashboard, releases, workflow, issues]);
}
