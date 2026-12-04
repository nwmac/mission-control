import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { useShell } from '@shell/apis';
import ProjectDialog from '../components/ProjectDialog.vue';
import { projectIdOf } from '../config/nav';
import {
  BackendError, Milestone, Project, ReleasePlan, toBackendError, useBackend
} from './useBackend';

const POLL_MS = 3000;
const IDLE_POLL_MS = 10000;

/**
 * The project named by `?project=`, with its milestones. Reloads when
 * the project changes and when a background sync finishes.
 */
export function useProject(loadMore?: (project: Project) => Promise<void>) {
  const route = useRoute();
  const shell = useShell();
  const backend = useBackend();

  const loading = ref(true);
  const error = ref<BackendError | null>(null);
  const project = ref<Project | null>(null);
  const milestones = ref<Milestone[]>([]);
  const plans = ref<ReleasePlan[]>([]);

  const id = computed(() => projectIdOf(route));
  // Projects no longer have a release plan: ReleasesPage offers to copy its dates to the milestones
  const legacyPlan = computed(() => plans.value.find((p) => p.id === project.value?.releasePlanId));
  const syncing = computed(() => project.value?.sync.status === 'running');

  let generation = 0; // ignore answers for a project we have navigated away from

  async function load() {
    const current = id.value;
    const mine = ++generation;

    if (!current) {
      return;
    }
    try {
      const [p, ms, ps] = await Promise.all([backend.getProject(current), backend.listMilestones(current), backend.listReleasePlans()]);

      if (mine !== generation) {
        return;
      }
      await loadMore?.(p);
      if (mine !== generation) {
        return;
      }
      project.value = p;
      milestones.value = ms;
      plans.value = ps;
      error.value = null;
    } catch (e) {
      if (mine === generation) {
        error.value = toBackendError(e);
      }
    } finally {
      if (mine === generation) {
        loading.value = false;
      }
    }
  }

  watch(id, () => {
    loading.value = true;
    project.value = null;
    load();
  }, { immediate: true });

  let timer: ReturnType<typeof setInterval> | undefined;

  watch(syncing, (on) => {
    clearInterval(timer);
    timer = setInterval(async() => {
      try {
        const p = await backend.getProject(project.value?.id ?? '');
        const was = project.value;

        // synced, or changed elsewhere (kubectl, another user)
        if (p.id === id.value && (p.generation !== was?.generation || p.sync.status !== was?.sync.status || p.sync.finishedAt !== was?.sync.finishedAt)) {
          await load();
        } else if (p.id === id.value && was && (p.cache.progress !== was.cache.progress || p.tokenOk !== was.tokenOk)) {
          project.value = p;
        }
      } catch {
        // transient; the next poll tries again
      }
    }, on ? POLL_MS : IDLE_POLL_MS);
  }, { immediate: true });

  onBeforeUnmount(() => {
    generation++;
    clearInterval(timer);
  });

  async function sync() {
    if (!project.value) {
      return;
    }
    try {
      project.value = await backend.syncProject(project.value.id);
    } catch (e) {
      const err = toBackendError(e);

      if (err.status === 409) { // already running
        await load();
      } else {
        error.value = err;
      }
    }
  }

  function edit() {
    shell.modal.open(ProjectDialog, {
      props: { project: project.value, onSaved: () => load() },
      width: '560px',
    });
  }

  return {
    backend, loading, error, project, milestones, legacyPlan, plans, syncing, load, sync, edit
  };
}

export type ProjectContext = ReturnType<typeof useProject>;
