<script setup lang="ts">
/** Frame of an issue report: loading, how complete the data is, and its controls. */
import { computed } from 'vue';
import { useShell } from '@shell/apis';
import Loading from '@shell/components/Loading.vue';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import ProjectPage from './ProjectPage.vue';
import ReportSettingsDialog from './ReportSettingsDialog.vue';
import { HistoryContext } from '../composables/useHistory';
import { useTranslation } from '../utils/i18n';

const props = defineProps<{
  h: HistoryContext;
  title: string;
  /** Does the report depend on how labels are read? */
  labels?: boolean;
}>();

const t = useTranslation();
const shell = useShell();

const history = computed(() => props.h.history.value);
const error = computed(() => props.h.historyError.value);
const complete = computed(() => !!props.h.ctx.project.value?.cache.complete);

function settings() {
  shell.modal.open(ReportSettingsDialog, {
    props: {
      project: props.h.ctx.project.value, labels: history.value?.labels ?? [], onSaved: () => props.h.ctx.load()
    },
    width: '640px',
  });
}
</script>

<template>
  <ProjectPage
    :ctx="h.ctx"
    :title="title"
  >
    <!-- Until everything is cached, the project page says how far it is -->
    <template v-if="!complete" />
    <Banner
      v-else-if="error"
      color="error"
      :label="error"
    />
    <Loading
      v-else-if="!history"
      mode="relative"
    />
    <template v-else>
      <div
        class="controls"
        role="group"
        :aria-label="t('workbench.reports.controls')"
      >
        <slot name="controls" />
        <RcButton
          v-if="labels"
          class="settings"
          variant="tertiary"
          :aria-label="t('workbench.reports.settings')"
          :title="t('workbench.reports.settings')"
          data-testid="workbench-report-settings"
          @click="settings"
        >
          <i class="icon icon-gear" />
        </RcButton>
      </div>
      <slot />
    </template>
  </ProjectPage>
</template>

<style lang="scss" scoped>
.controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.settings {
  margin-left: auto;
}

</style>
