<script setup lang="ts">
import AboutSection from '../components/AboutSection.vue';
import ReleasePlansSection from '../components/ReleasePlansSection.vue';
import TokensSection from '../components/TokensSection.vue';
import WorkflowSection from '../components/WorkflowSection.vue';
import HeaderBreadcrumb from '../components/HeaderBreadcrumb.vue';
import { useTranslation } from '../utils/i18n';

const t = useTranslation();
</script>

<template>
  <div class="settings-page">
    <HeaderBreadcrumb :page="t('workbench.breadcrumb.settings')" />
    <h1>{{ t('workbench.settings.title') }}</h1>
    <TokensSection />
    <WorkflowSection />
    <ReleasePlansSection />
    <AboutSection />
  </div>
</template>

<style lang="scss" scoped>
.settings-page {
  display: flex;
  flex-direction: column;
  gap: var(--gap-lg, 24px);

  h1 {
    margin: 8px 0 0;
  }
}
</style>
