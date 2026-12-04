<script setup lang="ts">
import AboutSection from '../components/AboutSection.vue';
import ReleasePlansSection from '../components/ReleasePlansSection.vue';
import TokensSection from '../components/TokensSection.vue';
import WorkflowSection from '../components/WorkflowSection.vue';
import { HOME_ROUTE } from '../config/nav';
import { useTranslation } from '../utils/i18n';

const t = useTranslation();
</script>

<template>
  <div class="settings-page">
    <div>
      <router-link :to="{ name: HOME_ROUTE }">
        <i class="icon icon-chevron-left" />
        {{ t('workbench.project.back') }}
      </router-link>
      <h1>{{ t('workbench.settings.title') }}</h1>
    </div>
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
