<script setup lang="ts">
import {
  computed, onBeforeUnmount, onMounted, ref, watch
} from 'vue';
import { useRouter } from 'vue-router';
import { useShell } from '@shell/apis';
import Loading from '@shell/components/Loading.vue';
import Tab from '@shell/components/Tabbed/Tab.vue';
import Tabbed from '@shell/components/Tabbed/index.vue';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import HeaderBreadcrumb from '../components/HeaderBreadcrumb.vue';
import ProjectCard from '../components/ProjectCard.vue';
import ProjectList from '../components/ProjectList.vue';
import ProjectDialog from '../components/ProjectDialog.vue';
import ScheduleView from '../components/ScheduleView.vue';
import WorkflowTab from '../components/WorkflowTab.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import {
  BackendError, Milestone, Project, toBackendError, useBackend, VersionInfo
} from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { SETTINGS_ROUTE } from '../config/nav';

const POLL_MS = 3000;
const IDLE_POLL_MS = 10000;

const t = useTranslation();
const shell = useShell();
const router = useRouter();
const backend = useBackend();

const loading = ref(true);

// Cards or a list; remembered in this browser
const VIEWS = ['cards', 'list'] as const;
const VIEW_KEY = 'workbench.projectsView';
const remembered = (() => {
  try {
    return window.localStorage.getItem(VIEW_KEY);
  } catch {
    return null;
  }
})();
const view = ref<typeof VIEWS[number]>(remembered === 'list' ? 'list' : 'cards');

watch(view, (v) => {
  try {
    window.localStorage.setItem(VIEW_KEY, v);
  } catch {
    // only a convenience
  }
});
const projects = ref<Project[]>([]);
const milestones = ref<Record<string, Milestone[]>>({});
const versionInfo = ref<VersionInfo | null>(null);
const error = ref<BackendError | null>(null);
// its views read every project's issues
const workflowOpened = ref(false);


const sorted = computed(() => [...projects.value].sort((a, b) => a.name.localeCompare(b.name)));
const anySyncing = computed(() => projects.value.some((p) => p.sync.status === 'running'));

const errorText = computed(() => {
  const e = error.value;

  if (!e) {
    return '';
  }
  if (e.status === 403) {
    return t('workbench.errors.forbidden');
  }
  if (e.status === 503 && e.message.startsWith('cannot read Workbench resources')) {
    return t('workbench.errors.resources', { error: e.message });
  }
  if (e.status === 404 || e.status === 503) {
    return t('workbench.errors.unreachable', { ns: backend.target.namespace });
  }

  return e.message;
});

async function load() {
  try {
    versionInfo.value = await backend.version();
    const [list, schedule] = await Promise.all([backend.listProjects(), backend.listSchedule()]);

    projects.value = list;
    milestones.value = schedule;
    error.value = null;
  } catch (e) {
    error.value = toBackendError(e);
  } finally {
    loading.value = false;
  }
}

// Projects can also change through kubectl or other users, so always poll; faster while syncing.
let timer: ReturnType<typeof setInterval> | undefined;

watch(anySyncing, (on) => {
  clearInterval(timer);
  timer = setInterval(load, on ? POLL_MS : IDLE_POLL_MS);
}, { immediate: true });
onBeforeUnmount(() => clearInterval(timer));

function upsert(p: Project) {
  const i = projects.value.findIndex((x) => x.id === p.id);

  if (i >= 0) {
    projects.value.splice(i, 1, p);
  } else {
    projects.value.push(p);
  }
}

function openAdd() {
  shell.modal.open(ProjectDialog, { props: { onSaved: upsert }, width: '560px' });
}

function openEdit(project: Project) {
  shell.modal.open(ProjectDialog, {
    props: { project, onSaved: upsert },
    width: '560px',
  });
}

function openDelete(project: Project) {
  shell.modal.open(ConfirmDialog, {
    props: {
      title:        t('workbench.delete.title'),
      body:         t('workbench.delete.body', { name: project.name }),
      confirmLabel: t('workbench.delete.confirm'),
      waitingLabel: t('workbench.delete.deleting'),
      onConfirm:    async() => {
        await backend.deleteProject(project.id);
        projects.value = projects.value.filter((x) => x.id !== project.id);
      },
    },
    width: '480px',
  });
}

async function sync(project: Project) {
  try {
    upsert(await backend.syncProject(project.id));
  } catch (e) {
    const err = toBackendError(e);

    if (err.status !== 409) { // 409 = already running; polling picks it up
      error.value = err;
    }
  }
}

onMounted(load);
</script>

<template>
  <div>
    <!-- One root (not even a comment beside it), so that the page gets the class Rancher gives it: its margins -->
    <HeaderBreadcrumb />
    <Loading v-if="loading" />
    <div
      v-else
      class="projects-page"
    >
      <header class="masthead">
        <div>
          <h1>{{ t('workbench.projects.title') }}</h1>
          <p class="text-muted">
            {{ t('workbench.projects.count', { count: projects.length }) }}
          </p>
        </div>
        <div class="masthead-right">
          <RcButton
            variant="primary"
            data-testid="workbench-add-project"
            @click="openAdd"
          >
            <i class="icon icon-plus" />
            {{ t('workbench.projects.add') }}
          </RcButton>
          <RcButton
            variant="tertiary"
            :aria-label="t('workbench.settings.title')"
            :title="t('workbench.settings.title')"
            data-testid="workbench-settings"
            @click="router.push({ name: SETTINGS_ROUTE })"
          >
            <i class="icon icon-gear" />
          </RcButton>
        </div>
      </header>

      <Banner
        v-if="error"
        color="error"
        :label="errorText"
        :closable="true"
        @close="error = null"
      />

      <Banner
        v-if="versionInfo?.legacyPending"
        color="warning"
        :label="t('workbench.projects.legacy', { count: versionInfo.legacyPending })"
      />

      <Tabbed
        class="tabs-view"
        :flat="true"
        :remove-borders="true"
        :show-extension-tabs="false"
        default-tab="projects"
      >
        <Tab
          name="projects"
          :weight="3"
          :label="t('workbench.projects.tabProjects')"
          :show-header="false"
        >
          <div
            v-if="!projects.length && !error"
            class="empty"
          >
            <i class="icon icon-github icon-4x text-muted" />
            <h3>{{ t('workbench.projects.emptyTitle') }}</h3>
            <p class="text-muted">
              {{ t('workbench.projects.emptyBody') }}
            </p>
            <RcButton
              variant="primary"
              @click="openAdd"
            >
              {{ t('workbench.projects.add') }}
            </RcButton>
          </div>

          <template v-else>
            <ButtonGroup
              v-model:value="view"
              class="view-switch"
              :options="VIEWS.map((value) => ({ value, tooltip: t(`workbench.list.views.${ value }`), icon: value === 'cards' ? 'icon-apps' : 'icon-list-flat' }))"
              size="small"
              data-testid="workbench-projects-view"
            />
            <ProjectList
              v-if="view === 'list'"
              :projects="sorted"
              :milestones="milestones"
              @edit="openEdit"
              @sync="sync"
              @remove="openDelete"
            />
            <div
              v-else
              class="grid"
            >
              <ProjectCard
                v-for="p in sorted"
                :key="p.id"
                :project="p"

                @edit="openEdit"
                @sync="sync"
                @remove="openDelete"
              />
            </div>
          </template>
        </Tab>
        <Tab
          name="workflow"
          :weight="1"
          :label="t('workbench.projects.tabWorkflow')"
          :show-header="false"
          @active="workflowOpened = true"
        >
          <WorkflowTab
            v-if="workflowOpened"
            :projects="sorted"
          />
        </Tab>
        <Tab
          name="schedule"
          :weight="2"
          :label="t('workbench.projects.tabSchedule')"
          :show-header="false"
        >
          <ScheduleView
            :projects="projects"
            :milestones="milestones"
            @changed="load"
            @edit="openEdit"
          />
        </Tab>
      </Tabbed>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.projects-page {
  display: flex;
  flex-direction: column;
  gap: var(--gap-lg, 24px);
}

.masthead {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--gap-md, 16px);
  flex-wrap: wrap;

  h1 {
    margin: 0 0 4px;
  }

  p {
    margin: 0;
  }
}

.masthead-right {
  display: flex;
  align-items: center;
  gap: var(--gap-md, 16px);
}

// The page itself already has a gutter
.tabs-view :deep(.tab-container) {
  padding: 24px 0 0;
}

.view-switch {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 16px;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  gap: var(--gap-md, 16px);
}

.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--gap, 8px);
  padding: 48px 16px;
  text-align: center;
  border: var(--border-width) dashed var(--border);
  border-radius: var(--border-radius-md);

  h3, p {
    margin: 0;
  }
}
</style>
