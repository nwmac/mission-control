<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useShell } from '@shell/apis';
import Loading from '@shell/components/Loading.vue';
import SortableTable from '@shell/components/SortableTable/index.vue';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import ConfirmDialog from './ConfirmDialog.vue';
import TokenDialog from './TokenDialog.vue';
import { BackendError, GitHubToken, toBackendError, useBackend } from '../composables/useBackend';
import { relativeTime } from '../utils/format';
import { useTranslation } from '../utils/i18n';

const t = useTranslation();
const shell = useShell();
const backend = useBackend();

const loading = ref(true);
const tokens = ref<GitHubToken[]>([]);
const error = ref<BackendError | null>(null);

const headers = computed(() => [
  {
    name: 'name', labelKey: 'workbench.tokens.name', value: 'name', sort: ['name'],
  },
  {
    name: 'access', labelKey: 'workbench.tokens.access', value: 'scopes',
  },
  {
    name: 'updated', labelKey: 'workbench.tokens.updated', value: 'updatedAt', sort: ['updatedAt'], width: 150,
  },
  {
    name: 'projectCount', labelKey: 'workbench.plans.projects', value: 'projectCount', sort: ['projectCount'], width: 110,
  },
  {
    name: 'actions', label: '', value: 'name', width: 110,
  },
]);

async function load() {
  try {
    tokens.value = await backend.listTokens();
    error.value = null;
  } catch (e) {
    error.value = toBackendError(e);
  } finally {
    loading.value = false;
  }
}

/** A classic token says what it may do; a fine-grained one does not. */
function access(x: GitHubToken): string {
  if (!x.scopes) {
    return t('workbench.tokens.fineGrained');
  }

  return /\b(read:)?project\b/.test(x.scopes) ? x.scopes : `${ x.scopes } (${ t('workbench.tokens.noBoards') })`;
}

const edit = (name?: string) => shell.modal.open(TokenDialog, { props: { name, onSaved: load }, width: '560px' });

function remove(x: GitHubToken) {
  shell.modal.open(ConfirmDialog, {
    props: {
      title:        t('workbench.tokens.deleteTitle'),
      body:         t('workbench.tokens.deleteBody', { name: x.name }),
      confirmLabel: t('workbench.delete.confirm'),
      waitingLabel: t('workbench.delete.deleting'),
      onConfirm:    async() => {
        await backend.deleteToken(x.name);
        await load();
      },
    },
    width: '480px',
  });
}

onMounted(load);
</script>

<template>
  <Loading v-if="loading" />
  <section
    v-else
    class="tokens-section"
    data-testid="workbench-tokens"
  >
    <header class="masthead">
      <div>
        <h2>{{ t('workbench.tokens.title') }}</h2>
        <p class="text-muted">
          {{ t('workbench.tokens.intro') }}
        </p>
      </div>
      <RcButton
        variant="primary"
        data-testid="workbench-add-token"
        @click="edit()"
      >
        <i class="icon icon-plus" />
        {{ t('workbench.tokens.add') }}
      </RcButton>
    </header>

    <Banner
      v-if="error"
      color="error"
      :label="error.message"
    />

    <div
      v-else-if="!tokens.length"
      class="empty"
    >
      <h3>{{ t('workbench.tokens.emptyTitle') }}</h3>
      <p class="text-muted">
        {{ t('workbench.tokens.emptyBody') }}
      </p>
    </div>

    <SortableTable
      v-else
      :rows="tokens"
      :headers="headers"
      key-field="name"
      :table-actions="false"
      :row-actions="false"
      :search="false"
      :paging="false"
      default-sort-by="name"
    >
      <template #col:name="{ row }">
        <td>
          <div class="token-name">
            {{ row.name }}
          </div>
          <div
            v-if="!row.readable"
            class="text-error text-small"
          >
            {{ t('workbench.tokens.unreadable') }}
          </div>
          <div
            v-else-if="row.login"
            class="text-muted text-small"
          >
            {{ t('workbench.tokens.of', { login: row.login }) }}
          </div>
        </td>
      </template>
      <template #col:access="{ row }">
        <td>{{ access(row) }}</td>
      </template>
      <template #col:updated="{ row }">
        <td>{{ relativeTime(row.updatedAt) }}</td>
      </template>
      <template #col:actions="{ row }">
        <td class="text-right">
          <RcButton
            variant="tertiary"
            size="small"
            :aria-label="t('workbench.tokens.replaceTitle', { name: row.name })"
            :title="t('workbench.tokens.replaceTitle', { name: row.name })"
            data-testid="workbench-token-replace"
            @click="edit(row.name)"
          >
            <i class="icon icon-edit" />
          </RcButton>
          <RcButton
            variant="tertiary"
            size="small"
            :aria-label="t('workbench.plans.delete', { name: row.name })"
            data-testid="workbench-token-delete"
            @click="remove(row)"
          >
            <i class="icon icon-trash" />
          </RcButton>
        </td>
      </template>
    </SortableTable>
  </section>
</template>

<style lang="scss" scoped>
.tokens-section {
  display: flex;
  flex-direction: column;
  gap: var(--gap-lg, 24px);
}

.masthead {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--gap-md, 16px);
  flex-wrap: wrap;

  h2 {
    margin: 0 0 4px;
  }

  p {
    margin: 0;
  }
}

.token-name {
  font-weight: 700;
}

.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--gap, 8px);
  padding: 48px 16px;
  text-align: center;
  border: var(--border-width) dashed var(--border);
  border-radius: var(--border-radius-md);

  h3, p {
    margin: 0;
  }
}
</style>
