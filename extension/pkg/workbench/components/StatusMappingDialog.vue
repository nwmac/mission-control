<script setup lang="ts">
/** Maps the statuses of a project's board to those of the development workflow. */
import { computed, ref, watch } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { LabeledInput } from '@components/Form/LabeledInput';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import LabeledSelect from '@shell/components/form/LabeledSelect.vue';
import { Project, ProjectFlow, toBackendError, useBackend } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { LEFT_OUT, MappingRow, mappingRows, mappingSpec } from '../utils/workflow';
import { num } from '../utils/reports/history';

defineOptions({ inheritAttrs: false });

const props = defineProps<{ project: Project; flow: ProjectFlow; onSaved:() => void }>();
const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const backend = useBackend();

const known = (id?: string | null) => (props.flow.statuses.some((s) => s.id === id) ? id as string : '');
const field = ref(props.flow.fields.some((f) => f.name === props.flow.field) ? props.flow.field : props.flow.fields[0]?.name ?? '');
const rows = ref<MappingRow[]>(mappingRows(props.flow, field.value));
const noStatus = ref(known(props.flow.mapping?.noStatus));
const notOnBoard = ref(known(props.flow.mapping?.notOnBoard));
const limits = ref<Record<string, string>>(Object.fromEntries((props.flow.mapping?.limits ?? []).map((l) => [l.status, String(l.limit)])));
const error = ref('');

watch(field, (f) => {
  rows.value = mappingRows(props.flow, f);
});

const statuses = computed(() => props.flow.statuses.map((s) => ({ label: s.name, value: s.id })));
const choices = computed(() => [
  ...statuses.value,
  { label: t('workbench.mapping.leftOut'), value: LEFT_OUT },
  { label: t('workbench.mapping.undecided'), value: '' },
]);
const fallback = computed(() => [...statuses.value, { label: t('workbench.mapping.leftOut'), value: '' }]);
const anySuggested = computed(() => rows.value.some((r) => r.suggested));

const counts = computed(() => {
  const out: Record<string, number> = {};

  props.flow.issues.filter((i) => i.state === 'open' && i.board).forEach((i) => {
    out[i.board as string] = (out[i.board as string] ?? 0) + 1;
  });

  return out;
});

function choose(r: MappingRow, status: string) {
  r.status = status;
  r.suggested = false;
}

async function save(done: (ok: boolean) => void) {
  error.value = '';
  try {
    await backend.setProjectWorkflow(props.project.id, mappingSpec(field.value, rows.value, noStatus.value, notOnBoard.value, limits.value));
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
    class="mapping-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ t('workbench.mapping.title') }}
      </h4>
    </template>
    <template #body>
      <div class="fields">
        <p class="text-muted">
          {{ t('workbench.mapping.help', { name: project.name }) }}
        </p>
        <LabeledSelect
          v-if="flow.fields.length > 1"
          v-model:value="field"
          :label="t('workbench.mapping.field')"
          :options="flow.fields.map((f) => f.name)"
          :append-to-body="true"
          :searchable="false"
          data-testid="workbench-mapping-field"
        />
        <Banner
          v-if="anySuggested"
          color="info"
          :label="t('workbench.mapping.suggestions')"
        />
        <div class="mapping">
          <strong>{{ t('workbench.mapping.board') }}</strong>
          <span />
          <strong>{{ t('workbench.mapping.workflow') }}</strong>
          <template
            v-for="r in rows"
            :key="r.optionID"
          >
            <span class="option">
              {{ r.option }}
              <span
                v-if="field === flow.field"
                class="text-muted text-small"
              >{{ t('workbench.mapping.open', { count: num(counts[r.option] ?? 0) }) }}</span>
            </span>
            <i
              class="icon icon-chevron-right text-muted"
              aria-hidden="true"
            />
            <LabeledSelect
              :value="r.status"
              :label="r.suggested ? t('workbench.mapping.suggested') : t('workbench.mapping.status')"
              :aria-label="t('workbench.mapping.statusOf', { name: r.option })"
              :options="choices"
              :append-to-body="true"
              :searchable="false"
              data-testid="workbench-mapping-status"
              @update:value="choose(r, $event)"
            />
          </template>
          <span class="option">{{ t('workbench.mapping.noStatus') }}</span>
          <i
            class="icon icon-chevron-right text-muted"
            aria-hidden="true"
          />
          <LabeledSelect
            v-model:value="noStatus"
            :label="t('workbench.mapping.status')"
            :options="fallback"
            :append-to-body="true"
            :searchable="false"
            data-testid="workbench-mapping-none"
          />
          <span class="option">{{ t('workbench.mapping.notOnBoard') }}</span>
          <i
            class="icon icon-chevron-right text-muted"
            aria-hidden="true"
          />
          <LabeledSelect
            v-model:value="notOnBoard"
            :label="t('workbench.mapping.status')"
            :options="fallback"
            :append-to-body="true"
            :searchable="false"
            data-testid="workbench-mapping-off"
          />
        </div>
        <p class="text-muted text-small">
          {{ t('workbench.mapping.closed') }}
        </p>
        <div>
          <strong>{{ t('workbench.mapping.limits') }}</strong>
          <p class="text-muted">
            {{ t('workbench.mapping.limitsHelp') }}
          </p>
        </div>
        <div class="limits">
          <LabeledInput
            v-for="s in flow.statuses.filter((x) => x.kind !== 'done')"
            :key="s.id"
            :value="limits[s.id] ?? ''"
            type="number"
            min="0"
            :label="s.name"
            :placeholder="t('workbench.mapping.limitDefault')"
            data-testid="workbench-mapping-limit"
            @update:value="limits[s.id] = String($event ?? '')"
          />
        </div>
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
          variant="secondary"
          @click="emit('close')"
        >
          {{ t('workbench.dialog.cancel') }}
        </RcButton>
        <AsyncButton
          :action-label="t('workbench.dialog.save')"
          :waiting-label="t('workbench.dialog.saving')"
          data-testid="workbench-mapping-save"
          @click="save"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.mapping-dialog {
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

.mapping {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 16px minmax(0, 1fr);
  align-items: center;
  gap: 8px 12px;
}

.limits {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  gap: 8px;
}

.option {
  display: flex;
  flex-direction: column;
  overflow-wrap: anywhere;
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  width: 100%;
}
</style>
