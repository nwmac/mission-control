<script setup lang="ts">
/** What a project's pages say while its GitHub data is missing, incomplete or cannot be updated. */
import { computed } from 'vue';
import { RcButton } from '@components/RcButton';
import { Project } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';

const props = defineProps<{ project: Project }>();
const emit = defineEmits<{ edit: [] }>();

const t = useTranslation();
const running = computed(() => props.project.sync.status === 'running');
const percent = computed(() => props.project.cache.progress);

const title = computed(() => {
  if (!props.project.tokenOk) {
    return props.project.token ? t('workbench.cache.tokenGone', { name: props.project.token }) : t('workbench.cache.noToken');
  }
  if (running.value || props.project.sync.status === 'never') {
    return t('workbench.cache.loading');
  }

  return props.project.sync.status === 'error' ? t('workbench.cache.failed') : t('workbench.cache.paused');
});

const body = computed(() => {
  if (!props.project.tokenOk) {
    return t(props.project.cache.complete ? 'workbench.cache.noTokenStale' : 'workbench.cache.noTokenBody');
  }

  return running.value || !props.project.sync.message ? t('workbench.cache.loadingBody') : props.project.sync.message;
});

const broken = computed(() => !props.project.tokenOk || props.project.sync.status === 'error');
</script>

<template>
  <section
    class="cache-notice"
    :class="{ broken }"
    data-testid="workbench-cache-notice"
  >
    <div class="text">
      <strong>{{ title }}</strong>
      <span class="text-muted">{{ body }}</span>
      <div
        v-if="!project.cache.complete && project.tokenOk"
        class="amount"
      >
        <div
          class="track"
          role="progressbar"
          :aria-label="t('workbench.cache.loading')"
          :aria-valuenow="percent"
          aria-valuemin="0"
          aria-valuemax="100"
        >
          <div :style="{ width: `${ percent }%` }" />
        </div>
        <span>{{ percent }}%</span>
      </div>
    </div>
    <RcButton
      v-if="broken"
      variant="secondary"
      data-testid="workbench-choose-token"
      @click="emit('edit')"
    >
      {{ t('workbench.cache.chooseToken') }}
    </RcButton>
  </section>
</template>

<style lang="scss" scoped>
.cache-notice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px 24px;
  padding: 16px 20px;
  border: var(--border-width) solid var(--border);
  border-left: 4px solid var(--primary);
  border-radius: var(--border-radius-lg, 8px);

  &.broken {
    border-left-color: var(--warning);
  }
}

.text {
  display: flex;
  flex: 1 1 320px;
  flex-direction: column;
  gap: 4px;
}

.amount {
  display: flex;
  align-items: center;
  gap: 12px;
  max-width: 560px;
  margin-top: 6px;
}

.track {
  flex: 1;
  height: 8px;
  overflow: hidden;
  background: var(--border);
  border-radius: 4px;

  div {
    height: 100%;
    background: var(--primary);
  }
}
</style>
