<script setup lang="ts">
import HealthView from '../components/HealthView.vue';
import ProjectPage from '../components/ProjectPage.vue';
import { useProject } from '../composables/useProject';
import { useTranslation } from '../utils/i18n';

const t = useTranslation();
const ctx = useProject();
const { project } = ctx;
</script>

<template>
  <ProjectPage
    :ctx="ctx"
    :title="t('workbench.nav.health')"
  >
    <HealthView
      v-if="project"
      :projects="[project]"
      :single="true"
    />
  </ProjectPage>
</template>
