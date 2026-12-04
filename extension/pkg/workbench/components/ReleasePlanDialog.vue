<script setup lang="ts">
/** Create or edit a release plan. Opened through the shell modal API. */
import { computed, nextTick, reactive, ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { LabeledInput } from '@components/Form/LabeledInput';
import { RadioGroup } from '@components/Form/Radio';
import { RcButton } from '@components/RcButton';
import { Checkbox } from '@components/Form/Checkbox';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import AsyncButton from '@shell/components/AsyncButton.vue';
import {
  PlanKind, PlanMode, PlanSchedule, ReleasePlan, ReleasePlanInput, toBackendError, useBackend
} from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { schedule, workingDaysBefore } from '../utils/schedule';
import { PLAN_KINDS } from '../utils/resources';
import { calendarDate } from '../utils/format';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  plan?: ReleasePlan;
  onSaved:(plan: ReleasePlan) => void;
}>();

const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const backend = useBackend();

const form = reactive<ReleasePlanInput>({
  name:                props.plan?.name ?? '',
  description:         props.plan?.description ?? '',
  mode:                props.plan?.mode ?? 'separate',
  featureCompleteDays: props.plan?.featureCompleteDays ?? 20,
  bugCompleteDays:     props.plan?.bugCompleteDays ?? 10,
  codeCompleteDays:    props.plan?.codeCompleteDays || 15,
  codeFreezeDays:      props.plan?.codeFreezeDays ?? 5,
  overrides:           Object.fromEntries(Object.entries(props.plan?.overrides ?? {}).map(([k, o]) => [k, { ...o }])),
});

// Which schedule is being edited: the default, or that of one kind of release
const tab = ref<'default' | PlanKind>('default');
const tabs = computed(() => [
  { value: 'default', label: t('workbench.plans.kinds.default') },
  ...PLAN_KINDS.map((value) => ({
    value, label: t(`workbench.plans.kinds.${ value }`), ...(form.overrides[value] ? { icon: 'icon-checkmark' } : {})
  })),
]);
const kind = computed(() => (tab.value === 'default' ? undefined : tab.value));
const own = computed(() => !kind.value || !!form.overrides[kind.value]);
const current = computed<PlanSchedule>(() => (kind.value && form.overrides[kind.value]) || form);

// Unticking by mistake must not lose what was entered
const dropped: Partial<Record<PlanKind, PlanSchedule>> = {};

function setOwn(on: boolean) {
  const k = kind.value;

  if (!k) {
    return;
  }
  if (on) {
    form.overrides[k] = dropped[k] ?? {
      mode: form.mode, featureCompleteDays: form.featureCompleteDays, bugCompleteDays: form.bugCompleteDays, codeCompleteDays: form.codeCompleteDays || 15, codeFreezeDays: form.codeFreezeDays
    };
  } else {
    dropped[k] = form.overrides[k];
    delete form.overrides[k];
  }
}
const error = ref('');

const modeOptions = computed(() => [
  { label: t('workbench.plans.modeSeparate'), value: 'separate' },
  { label: t('workbench.plans.modeCombined'), value: 'combined' },
]);

// LabeledInput type="integer" emits strings.
const days = (v: unknown) => Math.max(0, parseInt(String(v), 10) || 0);

function setDays(key: 'featureCompleteDays' | 'bugCompleteDays' | 'codeCompleteDays' | 'codeFreezeDays', v: unknown) {
  current.value[key] = days(v);
}

// The example starts ~8 weeks out. Click its release date to try a real one; it is not saved.
const exampleRelease = ref(workingDaysBefore(new Date(Date.now() + 56 * 86400000), 0));
const exampleInput = computed(() => exampleRelease.value.toISOString().slice(0, 10));
const preview = computed(() => schedule(current.value, exampleRelease.value));

const editingDate = ref(false);
const dateInput = ref<HTMLInputElement[]>([]); // an array, because it is inside v-for
const dateButton = ref<HTMLButtonElement[]>([]);

async function editDate() {
  editingDate.value = true;
  await nextTick();
  const input = dateInput.value[0];

  input?.focus();
  try {
    input?.showPicker();
  } catch {
    // no picker in this browser: the date can still be typed
  }
}

async function finishDate() {
  editingDate.value = false;
  await nextTick();
  dateButton.value[0]?.focus();
}

function setExample(value: string) {
  // Empty, or a year that is still being typed: keep the last complete date
  if (/^[2-9]\d{3}-\d{2}-\d{2}$/.test(value)) {
    exampleRelease.value = new Date(`${ value }T00:00:00Z`);
  }
}

const canSave = computed(() => !!form.name.trim());

async function save(done: (ok: boolean) => void) {
  error.value = '';
  try {
    const saved = props.plan ? await backend.updateReleasePlan(props.plan.id, form) : await backend.createReleasePlan(form);

    done(true);
    props.onSaved(saved);
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}

function setMode(v: PlanMode) {
  current.value.mode = v;
  if (v === 'combined') {
    current.value.codeCompleteDays ||= 15;
  }
}
</script>

<template>
  <Card
    class="plan-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ plan ? t('workbench.plans.editTitle') : t('workbench.plans.addTitle') }}
      </h4>
    </template>

    <template #body>
      <form
        class="fields"
        @submit.prevent
      >
        <LabeledInput
          v-model:value="form.name"
          label-key="workbench.plans.name"
          :required="true"
          data-testid="workbench-plan-name"
        />
        <LabeledInput
          v-model:value="form.description"
          type="multiline"
          label-key="workbench.plans.description"
        />

        <ButtonGroup
          v-model:value="tab"
          :options="tabs"
          size="medium"
          data-testid="workbench-plan-kind"
        />
        <p
          v-if="!kind"
          class="text-muted"
        >
          {{ t('workbench.plans.defaultHelp') }}
        </p>
        <Checkbox
          v-else
          :value="own"
          :label="t('workbench.plans.ownSchedule', { kind: t(`workbench.plans.kinds.${ kind }`).toLowerCase() })"
          data-testid="workbench-plan-own"
          @update:value="setOwn"
        />

        <RadioGroup
          v-if="own"
          :key="tab"
          name="workbench-plan-mode"
          label-key="workbench.plans.mode"
          :options="modeOptions"
          :value="current.mode"
          @update:value="setMode"
        />

        <p
          v-if="own"
          class="text-muted"
        >
          {{ t('workbench.plans.daysHelp') }}
        </p>
        <div
          v-if="own"
          class="days"
        >
          <template v-if="current.mode === 'separate'">
            <LabeledInput
              :value="String(current.featureCompleteDays)"
              type="integer"
              label-key="workbench.steps.featureComplete"
              @update:value="setDays('featureCompleteDays', $event)"
            />
            <LabeledInput
              :value="String(current.bugCompleteDays)"
              type="integer"
              label-key="workbench.steps.bugComplete"
              @update:value="setDays('bugCompleteDays', $event)"
            />
          </template>
          <LabeledInput
            v-else
            :value="String(current.codeCompleteDays)"
            type="integer"
            label-key="workbench.steps.codeComplete"
            @update:value="setDays('codeCompleteDays', $event)"
          />
          <LabeledInput
            :value="String(current.codeFreezeDays)"
            type="integer"
            label-key="workbench.steps.codeFreeze"
            @update:value="setDays('codeFreezeDays', $event)"
          />
        </div>

        <div class="preview">
          <div class="text-muted text-small">
            {{ t('workbench.plans.preview', { date: calendarDate(exampleRelease) }) }}
          </div>
          <ol>
            <li
              v-for="s in preview"
              :key="s.key"
            >
              <span>{{ t(`workbench.steps.${s.key}`) }}</span>
              <span class="text-muted">{{ s.daysBefore ? t('workbench.plans.daysBefore', { count: s.daysBefore }) : '' }}</span>
              <span
                v-if="s.key !== 'release'"
                class="date"
              >{{ calendarDate(s.date, 'long') }}</span>
              <input
                v-else-if="editingDate"
                ref="dateInput"
                class="date-input"
                type="date"
                min="2000-01-01"
                max="2999-12-31"
                :value="exampleInput"
                :aria-label="t('workbench.plans.exampleDate')"
                data-testid="workbench-example-date-input"
                @input="setExample(($event.target as HTMLInputElement).value)"
                @blur="editingDate = false"
                @keydown.enter.prevent="finishDate"
                @keydown.esc.stop.prevent="finishDate"
              >
              <button
                v-else
                ref="dateButton"
                type="button"
                class="date date-button"
                :aria-label="t('workbench.plans.changeExample', { date: calendarDate(s.date, 'long') })"
                :title="t('workbench.plans.exampleHint')"
                data-testid="workbench-example-date"
                @click="editDate"
              >
                {{ calendarDate(s.date, 'long') }}
                <i class="icon icon-edit" />
              </button>
            </li>
          </ol>
        </div>

        <Banner
          v-if="error"
          color="error"
          :label="error"
        />
      </form>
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
          :disabled="!canSave"
          :action-label="plan ? t('workbench.dialog.save') : t('workbench.plans.create')"
          :waiting-label="t('workbench.dialog.saving')"
          data-testid="workbench-plan-save"
          @click="save"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.plan-dialog {
  margin: 0;
}

.fields {
  display: flex;
  flex-direction: column;
  gap: var(--gap-md, 16px);
  width: 100%;

  p {
    margin: 0;
  }
}

.days {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--gap-md, 16px);
}

.preview {
  padding: 10px 12px;
  background: var(--sortable-table-header-bg);
  border-radius: var(--border-radius);

  ol {
    margin: 6px 0 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: grid;
    grid-template-columns: 1fr auto 170px;
    align-items: center;
    gap: var(--gap, 8px);
    min-height: 28px;
  }

  .date {
    font-weight: 700;
    text-align: right;
  }

  .date-button {
    justify-self: end;
    min-height: 0;
    padding: 0;
    background: none;
    border: 0;
    color: var(--link);
    cursor: pointer;
    font-size: inherit;
    line-height: inherit;

    &:hover {
      text-decoration: underline;
    }

    &:focus-visible {
      @include focus-outline;
      outline-offset: 2px;
    }
  }

  .date-input {
    justify-self: end;
    width: 160px;
    height: 28px;
    padding: 0 8px;
  }
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: var(--gap, 8px);
  width: 100%;
}
</style>
