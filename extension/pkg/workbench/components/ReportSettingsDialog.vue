<script setup lang="ts">
/** How a project's labels are read by the reports. Saved in its SoftwareProject. */
import { reactive, ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import LabeledSelect from '@shell/components/form/LabeledSelect.vue';
import { Project, toBackendError, useBackend } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { DEFAULT_RULES, LabelRules, labelRules } from '../utils/reports/history';

defineOptions({ inheritAttrs: false });

const props = defineProps<{ project: Project; labels: string[]; onSaved:() => void }>();
const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const backend = useBackend();
const KEYS = Object.keys(DEFAULT_RULES) as (keyof LabelRules)[];
const copy = (r: LabelRules) => Object.fromEntries(KEYS.map((k) => [k, [...r[k]]])) as unknown as LabelRules;
const form = reactive(copy(labelRules(props.project.reports)));
const error = ref('');
const sorted = [...props.labels].sort((a, b) => a.localeCompare(b));
const prefixes = [...new Set(props.labels.filter((l) => /^[^/]+\//.test(l)).map((l) => `${ l.split('/')[0] }/`))].sort();

async function save(done: (ok: boolean) => void) {
  error.value = '';
  try {
    await backend.setReports(props.project.id, form);
    done(true);
    props.onSaved();
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}
</script>

<template>
  <Card
    class="report-settings"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ t('workbench.reports.settings') }}
      </h4>
    </template>
    <template #body>
      <div class="fields">
        <p class="text-muted">
          {{ t('workbench.reports.settingsHelp', { name: project.name }) }}
        </p>
        <LabeledSelect
          v-for="k in KEYS"
          :key="k"
          v-model:value="form[k]"
          :label="t(`workbench.reports.rules.${ k }`)"
          :options="k === 'areaPrefixes' ? prefixes : sorted"
          :multiple="true"
          :taggable="true"
          :append-to-body="true"
          :data-testid="`workbench-rule-${ k }`"
        />
        <Banner
          v-if="error"
          color="error"
          :label="error"
        />
      </div>
    </template>
    <template #actions>
      <div class="buttons">
        <RcButton
          class="reset"
          variant="link"
          @click="Object.assign(form, copy(DEFAULT_RULES))"
        >
          {{ t('workbench.reports.defaults') }}
        </RcButton>
        <RcButton
          variant="secondary"
          @click="emit('close')"
        >
          {{ t('workbench.dialog.cancel') }}
        </RcButton>
        <AsyncButton
          :action-label="t('workbench.dialog.save')"
          :waiting-label="t('workbench.dialog.saving')"
          data-testid="workbench-report-settings-save"
          @click="save"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.report-settings {
  margin: 0;
}

.fields {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: 100%;

  p {
    margin: 0;
  }
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  width: 100%;
}

.reset {
  margin-right: auto;
}
</style>
