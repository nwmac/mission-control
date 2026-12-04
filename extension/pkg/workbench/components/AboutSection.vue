<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Banner } from '@components/Banner';
import { toBackendError, useBackend, VersionInfo } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';

const t = useTranslation();
const backend = useBackend();
const info = ref<VersionInfo | null>(null);
const error = ref('');

onMounted(async() => {
  try {
    info.value = await backend.version();
  } catch (e) {
    error.value = toBackendError(e).message;
  }
});
</script>

<template>
  <section class="about">
    <h2>{{ t('workbench.about.title') }}</h2>
    <Banner
      v-if="error"
      color="error"
      :label="error"
    />
    <dl v-if="info">
      <dt>{{ t('workbench.about.version') }}</dt>
      <dd>{{ info.version }}</dd>
      <dt>{{ t('workbench.about.build') }}</dt>
      <dd data-testid="workbench-backend-build">
        {{ info.build }}
      </dd>
      <dt>{{ t('workbench.about.started') }}</dt>
      <dd>{{ new Date(info.startedAt).toLocaleString() }}</dd>
      <dt>{{ t('workbench.about.namespace') }}</dt>
      <dd>{{ backend.target.namespace }}</dd>
    </dl>
  </section>
</template>

<style lang="scss" scoped>
dl {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 6px 24px;
  margin: 0;
}

dt {
  color: var(--input-label);
}

dd {
  margin: 0;
}
</style>
