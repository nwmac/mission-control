import { computed, ref, shallowRef, watch } from 'vue';
import { toBackendError } from './useBackend';
import { ProjectContext } from './useProject';
import { decodeFlow, FlowHistory } from '../utils/flow/history';

/** What forecasts and flow charts need of a project. Undefined until it has been read. */
export function useFlowHistory(ctx: ProjectContext) {
  const history = shallowRef<FlowHistory | undefined>();
  const error = ref('');
  const key = computed(() => {
    const p = ctx.project.value;

    return p?.cache.complete ? [p.id, p.generation, p.sync.finishedAt].join('|') : '';
  });

  watch(key, async(k) => {
    const id = k.split('|')[0];

    if (!id) {
      history.value = undefined;

      return;
    }
    try {
      const h = decodeFlow(await ctx.backend.getFlowHistory(id));

      if (k === key.value) {
        history.value = h;
        error.value = '';
      }
    } catch (e) {
      if (k === key.value) {
        error.value = toBackendError(e).message;
      }
    }
  }, { immediate: true });

  return { history, error };
}
