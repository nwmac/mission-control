<script setup lang="ts">
/** Frame of a page that needs a project's workflow history. */
import Loading from '@shell/components/Loading.vue';
import { Banner } from '@components/Banner';
import ProjectPage from './ProjectPage.vue';
import { ProjectContext } from '../composables/useProject';
import { projectRoute } from '../config/nav';
import type { FlowHistory } from '../utils/flow/history';
import { useTranslation } from '../utils/i18n';

defineProps<{ ctx: ProjectContext; title: string; history?: FlowHistory; error: string }>();

const t = useTranslation();
</script>

<template>
  <ProjectPage
    :ctx="ctx"
    :title="title"
  >
    <!-- Until everything is cached, the project page says how far it is -->
    <template v-if="!ctx.project.value?.cache.complete" />
    <Banner
      v-else-if="error"
      color="error"
      :label="error"
    />
    <Loading
      v-else-if="!history"
      mode="relative"
    />
    <p
      v-else-if="history.state !== 'ok'"
      class="text-muted"
    >
      {{ t(`workbench.flow.state.${ history.state }`) }}.
      <router-link :to="projectRoute(ctx.project.value.id, 'workflow')">
        {{ t('workbench.views.setUp') }}
      </router-link>
    </p>
    <slot v-else />
  </ProjectPage>
</template>
