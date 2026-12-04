<script setup lang="ts">
/**
 * The dates of a milestone: its release, and the key dates before it that this release has.
 * A release plan can fill them in. Opened through the shell modal API.
 */
import { computed, onMounted, reactive, ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { Checkbox } from '@components/Form/Checkbox';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import LabeledSelect from '@shell/components/form/LabeledSelect.vue';
import { Milestone, ReleasePlan, toBackendError, useBackend } from '../composables/useBackend';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { planFor } from '../utils/releases';
import { MilestoneDates } from '../utils/resources';
import { KeyStep, schedule, utcDate, workingDaysBetween } from '../utils/schedule';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  projectId: string;
  milestone: Milestone;
  onSaved:() => void;
}>();

const emit = defineEmits<{ close: [] }>();

/**
 * Latest first: the release, and back from there. Code Complete is not offered: saving here
 * drops one that was set otherwise.
 */
const KEYS: KeyStep[] = ['codeFreeze', 'bugComplete', 'featureComplete'];
const DAY = /^\d{4}-\d{2}-\d{2}$/;

const t = useTranslation();
const backend = useBackend();
const day = (iso?: string) => iso?.slice(0, 10) ?? '';

const github = day(props.milestone.githubDueOn);
const release = ref(day(props.milestone.dueOn));
const steps = reactive(Object.fromEntries(KEYS.map((key) => [key, { on: !!props.milestone.steps?.[key], value: day(props.milestone.steps?.[key]) }])) as Record<KeyStep, { on: boolean; value: string }>);
const error = ref('');

const plans = ref<ReleasePlan[]>([]);
const planId = ref('');

onMounted(async() => {
  plans.value = await backend.listReleasePlans().catch(() => []);
});

const releaseDate = computed(() => (DAY.test(release.value) ? utcDate(release.value) : undefined));

/** Where a key date is relative to the release */
function hint(key: KeyStep): { text: string; bad: boolean } {
  const s = steps[key];

  if (!s.on || !DAY.test(s.value) || !releaseDate.value) {
    return { text: '', bad: false };
  }
  const date = utcDate(s.value);

  return date > releaseDate.value ? { text: t('workbench.releases.afterRelease'), bad: true } : { text: `${ calendarDate(date, 'weekday') } · ${ t('workbench.releases.daysBefore', { count: workingDaysBetween(date, releaseDate.value) }) }`, bad: false };
}

const canSave = computed(() => !!releaseDate.value && KEYS.every((k) => !steps[k].on || (DAY.test(steps[k].value) && !hint(k).bad)));

function fill(id: string) {
  planId.value = id;
  const plan = plans.value.find((p) => p.id === id);

  if (!plan || !releaseDate.value) {
    error.value = plan ? t('workbench.releases.needRelease') : '';

    return;
  }
  error.value = '';
  const dates = new Map(schedule(planFor(plan, props.milestone.title), releaseDate.value).map((s) => [s.key, s.date]));

  KEYS.forEach((k) => {
    const date = dates.get(k);

    steps[k].on = !!date;
    steps[k].value = date ? date.toISOString().slice(0, 10) : steps[k].value;
  });
}

async function save(dates: MilestoneDates | null, done: (ok: boolean) => void) {
  error.value = '';
  try {
    await backend.setReleaseDates(props.projectId, props.milestone.title, dates);
    props.onSaved();
    done(true);
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}

// Only what differs from GitHub is saved
const saveAll = (done: (ok: boolean) => void) => save({
  date: release.value === github ? undefined : release.value,
  ...Object.fromEntries(KEYS.filter((k) => steps[k].on).map((k) => [k, steps[k].value])),
}, done);
const anySet = props.milestone.dueSource === 'workbench' || !!Object.keys(props.milestone.steps ?? {}).length;
</script>

<template>
  <Card
    class="date-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ t('workbench.releases.datesTitle', { name: milestone.title }) }}
      </h4>
    </template>
    <template #body>
      <form
        class="fields"
        @submit.prevent
      >
        <p class="text-muted">
          {{ t('workbench.releases.datesHelp') }}
        </p>

        <div class="dates">
          <strong class="name">{{ t('workbench.steps.release') }}</strong>
          <input
            v-model="release"
            type="date"
            :aria-label="t('workbench.steps.release')"
            data-testid="workbench-release-date"
          >
          <span class="text-muted text-small">
            <template v-if="github && release !== github">
              {{ t('workbench.releases.githubDate', { date: calendarDate(github) }) }}
              <RcButton
                variant="link"
                size="small"
                data-testid="workbench-use-github-date"
                @click="release = github"
              >{{ t('workbench.releases.useGitHub') }}</RcButton>
            </template>
            <template v-else-if="github">{{ t('workbench.releases.fromGitHub') }}</template>
            <template v-else>{{ t('workbench.releases.noGitHubDate') }}</template>
          </span>

          <template
            v-for="k in KEYS"
            :key="k"
          >
            <Checkbox
              class="name"
              :value="steps[k].on"
              :label="t(`workbench.steps.${ k }`)"
              :data-testid="`workbench-step-${ k }`"
              @update:value="steps[k].on = $event"
            />
            <input
              v-model="steps[k].value"
              type="date"
              :disabled="!steps[k].on"
              :aria-label="t(`workbench.steps.${ k }`)"
              :data-testid="`workbench-step-date-${ k }`"
              @input="steps[k].on = true"
            >
            <span
              class="text-small"
              :class="hint(k).bad ? 'text-error' : 'text-muted'"
            >{{ hint(k).text }}</span>
          </template>
        </div>

        <LabeledSelect
          v-if="plans.length"
          :value="planId"
          :label="t('workbench.releases.fill')"
          :placeholder="t('workbench.releases.fillNone')"
          :options="plans.map((p) => ({ label: p.name, value: p.id }))"
          :append-to-body="true"
          :searchable="false"
          data-testid="workbench-fill-plan"
          @update:value="fill"
        />
        <p
          v-if="plans.length"
          class="text-muted text-small"
        >
          {{ t('workbench.releases.fillHelp') }}
        </p>
        <Banner
          v-if="error"
          color="error"
          :label="error"
        />
      </form>
    </template>
    <template #actions>
      <div class="buttons">
        <AsyncButton
          v-if="anySet"
          class="clear"
          action-color="role-link"
          :action-label="t('workbench.releases.clearAll')"
          :waiting-label="t('workbench.dialog.saving')"
          data-testid="workbench-clear-dates"
          @click="save(null, $event)"
        />
        <RcButton
          variant="secondary"
          @click="emit('close')"
        >
          {{ t('workbench.dialog.cancel') }}
        </RcButton>
        <AsyncButton
          :disabled="!canSave"
          :action-label="t('workbench.dialog.save')"
          :waiting-label="t('workbench.dialog.saving')"
          data-testid="workbench-release-date-save"
          @click="saveAll"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.date-dialog {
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

.dates {
  display: grid;
  grid-template-columns: 170px 160px minmax(0, 1fr);
  align-items: center;
  gap: 10px 12px;

  input {
    height: 36px;
    padding: 0 8px;
  }
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: var(--gap, 8px);
  width: 100%;
}

.clear {
  margin-right: auto;
}
</style>
