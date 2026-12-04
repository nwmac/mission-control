import { computed, ref, shallowRef, watch } from 'vue';
import { useProject } from './useProject';
import { toBackendError } from './useBackend';
import { decodeHistory, History, labelRules } from '../utils/reports/history';

// One copy shared by all report pages: they are about the same data, and it is big. Kept
// until the project has been synced again.
const cache: { key: string; history?: Promise<History> } = { key: '' };

/** A project with everything the issue reports need. Only reads the backend's cache. */
export function useHistory() {
  const ctx = useProject();
  const history = shallowRef<History | null>(null);
  const error = ref('');
  const rules = computed(() => labelRules(ctx.project.value?.reports));

  let shown = ''; // version of `history`, and the project it is of
  let loaded = '';

  const version = computed(() => {
    const p = ctx.project.value;

    // While a sync runs, keep showing what there is
    if (p && p.sync.status === 'running' && history.value && loaded === p.id + p.createdAt) {
      return shown;
    }

    return p?.cache.complete ? [p.id, p.createdAt, p.sync.finishedAt].join('|') : '';
  });

  watch(version, async(key) => {
    if (!key) {
      history.value = null;

      return;
    }
    if (cache.key !== key || !cache.history) {
      cache.key = key;
      cache.history = ctx.backend.getHistory(ctx.project.value?.id ?? '').then(decodeHistory);
    }
    const mine = cache.history;

    try {
      const h = await mine;

      if (key === version.value) {
        shown = key;
        loaded = key.split('|').slice(0, 2).join('');
        history.value = h;
        error.value = '';
      }
    } catch (e) {
      if (cache.history === mine) {
        cache.history = undefined; // try again next time
      }
      if (key === version.value) {
        error.value = toBackendError(e).message;
      }
    }
  }, { immediate: true });

  return {
    ctx, history, historyError: error, rules
  };
}

export type HistoryContext = ReturnType<typeof useHistory>;
