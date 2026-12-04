import { computed, nextTick } from 'vue';
import { useRoute, useRouter } from 'vue-router';

/**
 * Settings of a page that live in its URL, so they survive a reload and can be shared.
 * Several can be changed at once; they end up in one navigation. Defaults are left out.
 */
export function useQuery() {
  const route = useRoute();
  const router = useRouter();
  let pending: Record<string, string | undefined> | undefined;

  function write(name: string, value: string | undefined) {
    if (pending) {
      pending[name] = value;

      return;
    }
    pending = { [name]: value };
    nextTick(() => {
      router.replace({ query: { ...route.query, ...pending }, hash: route.hash });
      pending = undefined;
    });
  }

  return {
    choice<T extends string>(name: string, allowed: readonly T[], initial: T) {
      return computed<T>({
        get: () => (allowed.includes(route.query[name] as T) ? route.query[name] as T : initial),
        set: (v) => write(name, v === initial ? undefined : v),
      });
    },
    flag(name: string, initial = false) {
      return computed<boolean>({
        get: () => (route.query[name] === undefined ? initial : route.query[name] === '1'),
        set: (v) => write(name, v === initial ? undefined : v ? '1' : '0'),
      });
    },
    text(name: string) {
      return computed<string>({
        get: () => (typeof route.query[name] === 'string' ? route.query[name] as string : ''),
        set: (v) => write(name, v || undefined),
      });
    },
  };
}
