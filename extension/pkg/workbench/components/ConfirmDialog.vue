<script setup lang="ts">
/** Generic confirmation for destructive actions, opened via useShell().modal.open. */
import { ref } from 'vue';
import { Card } from '@components/Card';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import AsyncButton from '@shell/components/AsyncButton.vue';
import { toBackendError } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  title: string;
  body: string;
  confirmLabel: string;
  waitingLabel: string;
  onConfirm:() => Promise<void>;
}>();

const emit = defineEmits<{ close: [] }>();

const t = useTranslation();
const error = ref('');

async function confirm(done: (ok: boolean) => void) {
  error.value = '';
  try {
    await props.onConfirm();
    done(true);
    emit('close');
  } catch (e) {
    error.value = toBackendError(e).message;
    done(false);
  }
}
</script>

<template>
  <Card
    class="confirm-dialog"
    :show-highlight-border="false"
  >
    <template #title>
      <h4 class="text-default-text mb-0">
        {{ title }}
      </h4>
    </template>
    <template #body>
      <div class="body">
        <p>{{ body }}</p>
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
          action-color="bg-error"
          :action-label="confirmLabel"
          :waiting-label="waitingLabel"
          @click="confirm"
        />
      </div>
    </template>
  </Card>
</template>

<style lang="scss" scoped>
.confirm-dialog {
  margin: 0;
}

.body {
  display: flex;
  flex-direction: column;
  gap: var(--gap-md, 16px);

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
