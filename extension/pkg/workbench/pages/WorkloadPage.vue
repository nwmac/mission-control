<script setup lang="ts">
import WorkloadView from '../components/WorkloadView.vue';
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
    :title="t('workbench.nav.workload')"
  >
    <WorkloadView
      v-if="project"
      :projects="[project]"
      :single="true"
    />
  </ProjectPage>
</template>
