import { ref, shallowRef, watch } from 'vue';
import {
  Move, Project, ProjectFlow, toBackendError, useBackend
} from './useBackend';

/** The issues of some projects by status; read again after they were synced or changed. */
export function useFlows(projects: () => Project[], moveDays?: () => number) {
  const backend = useBackend();
  const flows = shallowRef<Record<string, ProjectFlow> | null>(null);
  const moves = shallowRef<Move[]>([]);
  const error = ref('');
  let latest = 0;

  async function load() {
    const list = projects();
    const mine = ++latest;

    try {
      const [f, m] = await Promise.all([
        list.length === 1 ? backend.getProjectFlow(list[0].id).then((x) => ({ [list[0].id]: x })) : backend.getFlows(),
        moveDays ? backend.getMoves(moveDays()) : [],
      ]);

      if (mine === latest) {
        flows.value = f;
        moves.value = m;
        error.value = '';
      }
    } catch (e) {
      if (mine === latest) {
        error.value = toBackendError(e).message;
      }
    }
  }

  watch(() => [moveDays?.(), ...projects().map((p) => [p.id, p.generation, p.sync.finishedAt].join())].join('|'), load, { immediate: true });

  return {
    flows, moves, error
  };
}
