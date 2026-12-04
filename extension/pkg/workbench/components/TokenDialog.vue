<script setup lang="ts">
/** Adds a GitHub token, or replaces the value of one. The value can never be read back. */
import { computed, ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { LabeledInput } from '@components/Form/LabeledInput';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import { toBackendError, useBackend } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  /** Name of the token to replace; omit to add one */
  name?: string;
  onSaved:(name: string) => void;
}>();

const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const backend = useBackend();
const name = ref(props.name ?? '');
const token = ref('');
const error = ref('');
const canSave = computed(() => !!name.value.trim() && !!token.value.trim());

async function save(done: (ok: boolean) => void) {
  error.value = '';
  try {
    if (props.name) {
      await backend.replaceToken(props.name, token.value);
    } else {
      await backend.createToken(name.value.trim(), token.value);
    }
    token.value = '';
    done(true);
    props.onSaved(name.value.trim());
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}
</script>

<template>
  <Card
    class="token-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ props.name ? t('workbench.tokens.replaceTitle', { name: props.name }) : t('workbench.tokens.addTitle') }}
      </h4>
    </template>
    <template #body>
      <form
        class="fields"
        autocomplete="off"
        @submit.prevent
      >
        <p class="text-muted">
          {{ t('workbench.tokens.help') }}
        </p>
        <LabeledInput
          v-if="!props.name"
          v-model:value="name"
          label-key="workbench.tokens.name"
          :required="true"
          :maxlength="63"
          data-testid="workbench-token-name"
        />
        <LabeledInput
          v-model:value="token"
          type="password"
          label-key="workbench.tokens.token"
          autocomplete="new-password"
          :required="true"
          data-testid="workbench-token-value"
        />
        <p class="text-muted text-small">
          {{ t('workbench.tokens.scopes') }}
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
        <RcButton
          variant="secondary"
          @click="emit('close')"
        >
          {{ t('workbench.dialog.cancel') }}
        </RcButton>
        <AsyncButton
          :disabled="!canSave"
          :action-label="props.name ? t('workbench.tokens.replace') : t('workbench.tokens.add')"
          :waiting-label="t('workbench.tokens.checking')"
          data-testid="workbench-token-save"
          @click="save"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.token-dialog {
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

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: var(--gap, 8px);
  width: 100%;
}
</style>
