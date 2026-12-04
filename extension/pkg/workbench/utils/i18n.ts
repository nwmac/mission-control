import { useStore } from 'vuex';

export type Translate = (key: string, args?: Record<string, unknown>) => string;

/**
 * Non-escaping translate for <script setup> components. Shell's global `t`
 * HTML-escapes its output, which shows up as `&#39;` inside mustaches.
 */
export function useTranslation(): Translate {
  const store = useStore();

  return (key, args) => store.getters['i18n/t'](key, args);
}
