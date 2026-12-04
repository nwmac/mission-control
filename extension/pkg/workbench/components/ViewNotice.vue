<script setup lang="ts">
/** Shown while a view loads, when it cannot, and for projects without a workflow. */
import { computed } from 'vue';
import Loading from '@shell/components/Loading.vue';
import { Banner } from '@components/Banner';
import type { Project, ProjectFlow } from '../composables/useBackend';
import { projectRoute } from '../config/nav';
import { useTranslation } from '../utils/i18n';

const props = defineProps<{ projects: Project[]; flows: Record<string, ProjectFlow> | null; error: string }>();

const t = useTranslation();
const missing = computed(() => (props.flows ? props.projects.filter((p) => props.flows?.[p.id]?.state !== 'ok') : []));
</script>

<template>
  <Banner
    v-if="error"
    color="error"
    :label="error"
  />
  <Loading
    v-else-if="!flows"
    mode="relative"
  />
  <p
    v-else-if="missing.length"
    class="view-notice text-muted"
  >
    {{ t('workbench.views.missing') }}
    <template
      v-for="(p, i) in missing"
      :key="p.id"
    >
      {{ i ? ', ' : '' }}<router-link :to="projectRoute(p.id, 'workflow')">
        {{ p.name }}
      </router-link> ({{ t(`workbench.flow.state.${ flows[p.id]?.state ?? 'notCached' }`) }})
    </template>
  </p>
</template>

<style lang="scss" scoped>
.view-notice {
  margin: 0;
}
</style>
