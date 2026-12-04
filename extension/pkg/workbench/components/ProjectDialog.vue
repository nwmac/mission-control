<script setup lang="ts">
/**
 * Add (GitHub URL only) or edit (name, project board, issues) a software
 * project. Opened through the shell modal API; emits `close` to dismiss.
 */
import { computed, onMounted, ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { LabeledInput } from '@components/Form/LabeledInput';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import LabeledSelect from '@shell/components/form/LabeledSelect.vue';
import { Checkbox } from '@components/Form/Checkbox';
import { SETTINGS_ROUTE } from '../config/nav';
import { GitHubToken, Project, toBackendError, useBackend } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { parseRepository } from '../utils/resources';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  /** Omit to add a new project. */
  project?: Project;

  onSaved:(project: Project) => void;
}>();

const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const backend = useBackend();



const isEdit = computed(() => !!props.project);
const githubUrl = ref('');
const name = ref(props.project?.name ?? '');
const boardUrl = ref(props.project?.boardUrl ?? '');

const error = ref('');

const tokens = ref<GitHubToken[] | null>(null);
const token = ref(props.project?.token ?? '');
const reread = ref(false);

// Issues in another repository, and only some of them
const issueUrl = ref(props.project?.issues?.repository ?? '');
const issueLabels = ref<string[]>([...props.project?.issues?.labels ?? []]);
const knownLabels = ref<string[]>([]);
const issueRepoValid = computed(() => !issueUrl.value.trim() || !!parseRepository(issueUrl.value));
const issueSource = computed(() => {
  const r = parseRepository(issueUrl.value);
  const repository = r && `${ r.owner }/${ r.name }`.toLowerCase() !== `${ props.project?.owner }/${ props.project?.repo }`.toLowerCase() ? `${ r.owner }/${ r.name }` : undefined;
  const labels = issueLabels.value.map((l) => l.trim()).filter(Boolean);

  return repository || labels.length ? { repository, labels: labels.length ? labels : undefined } : null;
});

const tokenOptions = computed(() => {
  const list = tokens.value ?? [];
  const gone = token.value && tokens.value && !list.some((x) => x.name.toLowerCase() === token.value.toLowerCase()) ? token.value : '';

  return [
    ...list.map((x) => ({ label: x.login ? `${ x.name } (${ x.login })` : x.name, value: x.name })),
    ...(gone ? [{ label: t('workbench.dialog.missingPlan', { name: gone }), value: gone }] : []),
  ];
});

onMounted(async() => {
  try {
    tokens.value = await backend.listTokens();
    // names are compared without case, the options with
    token.value = tokens.value.find((x) => x.name.toLowerCase() === token.value.toLowerCase())?.name ?? token.value;
    if (!token.value && tokens.value.length === 1) {
      token.value = tokens.value[0].name;
    }
  } catch (e) {
    error.value = toBackendError(e).message;
  }
  if (props.project) {
    knownLabels.value = (await backend.listLabels(props.project.id).catch(() => [])).map((l) => l.name).sort((a, b) => a.localeCompare(b));
  }
});

const canSave = computed(() => (isEdit.value ? !!name.value.trim() && issueRepoValid.value : !!githubUrl.value.trim()) && !!token.value);

async function save(done: (ok: boolean) => void) {
  error.value = '';
  try {
    const saved = props.project ? await backend.updateProject(props.project.id, {
      name:     name.value,
      boardUrl: boardUrl.value,

      token:  token.value,
      issues: issueSource.value,
    }) : await backend.createProject(githubUrl.value, token.value);

    if (props.project && reread.value) {
      await backend.syncProject(props.project.id, true).catch((e) => {
        if (toBackendError(e).status !== 409) {
          throw e;
        }
        throw new Error(t('workbench.dialog.rereadBusy'));
      });
    }

    done(true);
    props.onSaved(saved);
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}
</script>

<template>
  <Card
    class="project-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ isEdit ? t('workbench.dialog.editTitle') : t('workbench.dialog.addTitle') }}
      </h4>
    </template>

    <template #body>
      <form
        class="fields"
        @submit.prevent
      >
        <template v-if="!isEdit">
          <p class="text-muted">
            {{ t('workbench.dialog.addHelp') }}
          </p>
          <LabeledInput
            v-model:value="githubUrl"
            label-key="workbench.dialog.githubUrl"
            placeholder-key="workbench.dialog.githubUrlPlaceholder"
            :required="true"
            data-testid="workbench-github-url"
          />
        </template>

        <template v-else>
          <p class="text-muted">
            <i class="icon icon-github" />
            {{ project?.owner }}/{{ project?.repo }}
          </p>
          <LabeledInput
            v-model:value="name"
            label-key="workbench.dialog.name"
            :required="true"
            data-testid="workbench-project-name"
          />
          <div class="field">
            <LabeledInput
              v-model:value="boardUrl"
              label-key="workbench.dialog.boardUrl"
              placeholder-key="workbench.dialog.boardUrlPlaceholder"
              aria-describedby="workbench-board-url-help"
              data-testid="workbench-board-url"
            />
            <!-- Not LabeledInput's sub-label: that is absolutely positioned and overlaps the next field -->
            <p
              id="workbench-board-url-help"
              class="text-muted text-small"
            >
              {{ t('workbench.dialog.boardUrlHelp') }}
            </p>
          </div>
        </template>

        <div class="field">
          <LabeledSelect
            v-if="!tokens || tokenOptions.length"
            v-model:value="token"
            label-key="workbench.dialog.token"
            :options="tokenOptions"
            :loading="!tokens"
            :append-to-body="true"
            :searchable="false"
            :required="true"
            data-testid="workbench-project-token"
          />
          <Banner
            v-else
            color="warning"
            :label="t('workbench.dialog.noTokens')"
          />
          <p class="text-muted text-small">
            {{ t('workbench.dialog.tokenHelp') }}
            <router-link
              :to="{ name: SETTINGS_ROUTE }"
              @click="emit('close')"
            >
              {{ t('workbench.dialog.manageTokens') }}
            </router-link>
          </p>
        </div>
        <div
          v-if="isEdit"
          class="field"
        >
          <h5 class="mb-0">
            {{ t('workbench.dialog.issuesTitle') }}
          </h5>
          <p class="text-muted text-small">
            {{ t('workbench.dialog.issuesHelp', { repo: `${ project?.owner }/${ project?.repo }` }) }}
          </p>
        </div>
        <div
          v-if="isEdit"
          class="field"
        >
          <LabeledInput
            v-model:value="issueUrl"
            label-key="workbench.dialog.issueRepo"
            :placeholder="`https://github.com/${ project?.owner }/${ project?.repo }`"
            :status="issueRepoValid ? undefined : 'error'"
            data-testid="workbench-issue-repo"
          />
          <p
            v-if="!issueRepoValid"
            class="text-error text-small"
          >
            {{ t('workbench.dialog.issueRepoInvalid') }}
          </p>
        </div>
        <div
          v-if="isEdit"
          class="field"
        >
          <LabeledSelect
            v-model:value="issueLabels"
            label-key="workbench.dialog.issueLabels"
            :options="knownLabels"
            :multiple="true"
            :taggable="true"
            :append-to-body="true"
            data-testid="workbench-issue-labels"
          />
          <p class="text-muted text-small">
            {{ t('workbench.dialog.issueLabelsHelp') }}
          </p>
        </div>
        <Checkbox
          v-if="isEdit"
          v-model:value="reread"
          :label="t('workbench.dialog.reread')"
          data-testid="workbench-reread"
        />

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
          :action-label="isEdit ? t('workbench.dialog.save') : t('workbench.dialog.add')"
          :waiting-label="isEdit ? t('workbench.dialog.saving') : t('workbench.dialog.fetching')"
          data-testid="workbench-dialog-save"
          @click="save"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.project-dialog {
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

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: var(--gap, 8px);
  width: 100%;
}
</style>
