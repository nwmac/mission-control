<script setup lang="ts">
/** Frame shared by every page of a project: loading, errors, title and actions. */
import { computed } from 'vue';
import Loading from '@shell/components/Loading.vue';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import CacheNotice from './CacheNotice.vue';
import { ProjectContext } from '../composables/useProject';
import HeaderBreadcrumb from './HeaderBreadcrumb.vue';
import { issueRepo } from '../utils/download';
import { relativeTime } from '../utils/format';
import { useTranslation } from '../utils/i18n';

const props = defineProps<{ ctx: ProjectContext; title?: string }>();

const t = useTranslation();
const project = computed(() => props.ctx.project.value);
const loading = computed(() => props.ctx.loading.value);
const syncing = computed(() => props.ctx.syncing.value);

const errorText = computed(() => {
  const e = props.ctx.error.value;

  if (!e) {
    return '';
  }
  if (e.status === 403) {
    return t('workbench.errors.forbidden');
  }
  if (e.status === 404 && e.message === 'project not found') {
    return t('workbench.project.notFound');
  }
  if (e.status === 503 && e.message.startsWith('cannot read Workbench resources')) {
    return t('workbench.errors.resources', { error: e.message });
  }
  if (e.status === 404 || e.status === 503) {
    return t('workbench.errors.unreachable', { ns: props.ctx.backend.target.namespace });
  }

  return e.message;
});

const syncText = computed(() => {
  const s = project.value?.sync;

  if (project.value && !project.value.tokenOk) {
    return t('workbench.sync.noToken');
  }

  switch (s?.status) {
  case 'running': return project.value?.cache.complete ? t('workbench.sync.running') : t('workbench.sync.first', { percent: project.value?.cache.progress ?? 0 });
  case 'ok': return t('workbench.sync.ok', { when: relativeTime(s.finishedAt) });
  case 'partial':
  case 'error': return t('workbench.sync.incomplete');
  default: return t('workbench.sync.never');
  }
});
</script>

<template>
  <div>
    <!-- One root (not even a comment beside it), so that the page gets the class Rancher gives it: its margins -->
    <HeaderBreadcrumb
      :project="project ? { id: project.id, name: project.name } : undefined"
      :page="title"
    />
    <Loading v-if="loading" />
    <div
      v-else
      class="project-page"
    >
      <header class="masthead">
        <div class="heading">
          <h1 v-if="project">
            {{ project.name }}<span
              v-if="title"
              class="text-muted"
            > / {{ title }}</span>
          </h1>
          <a
            v-if="project"
            class="text-muted"
            :href="project.github.htmlUrl"
            target="_blank"
            rel="noopener noreferrer"
          >
            <i class="icon icon-github" />
            {{ project.owner }}/{{ project.repo }}
          </a>
          <span
            v-if="project?.issues"
            class="text-muted issues"
            data-testid="workbench-issue-source"
          >
            {{ t('workbench.project.issuesFrom') }}
            <a
              :href="issueRepo(project).url + '/issues'"
              target="_blank"
              rel="noopener noreferrer"
            >{{ issueRepo(project).owner }}/{{ issueRepo(project).repo }}</a><template v-if="project.issues.labels?.length">
              {{ ' ' }}{{ t('workbench.project.withLabels', { labels: project.issues.labels.join(', '), count: project.issues.labels.length }) }}
            </template>
          </span>
        </div>
        <div
          v-if="project"
          class="actions"
        >
          <span
            class="text-muted text-small"
            :title="project.sync.message || ''"
          >
            <i
              v-if="project.sync.status === 'partial' || project.sync.status === 'error'"
              class="icon icon-warning text-warning"
            />
            {{ syncText }}
          </span>
          <a
            v-if="project.boardUrl"
            class="btn role-secondary"
            :href="project.boardUrl"
            target="_blank"
            rel="noopener noreferrer"
          >{{ t('workbench.project.board') }}&nbsp;<i class="icon icon-external-link" /></a>
          <RcButton
            variant="tertiary"
            :aria-label="t('workbench.project.sync')"
            :title="t('workbench.project.sync')"
            :disabled="syncing"
            @click="ctx.sync()"
          >
            <i
              class="icon"
              :class="syncing ? 'icon-spinner icon-spin' : 'icon-refresh'"
            />
          </RcButton>
          <RcButton
            variant="tertiary"
            :aria-label="t('workbench.project.edit')"
            :title="t('workbench.project.edit')"
            @click="ctx.edit()"
          >
            <i class="icon icon-edit" />
          </RcButton>
        </div>
      </header>

      <Banner
        v-if="errorText"
        color="error"
        :label="errorText"
      />
      <CacheNotice
        v-if="project && (!project.cache.complete || !project.tokenOk || project.sync.status === 'error')"
        :project="project"
        @edit="ctx.edit()"
      />
      <slot v-if="project" />
    </div>
  </div>
</template>

<style lang="scss" scoped>
.project-page {
  display: flex;
  flex-direction: column;
  gap: var(--gap-lg, 24px);
  max-width: 1440px;
}

.masthead {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--gap-md, 16px);
}

.heading {
  min-width: 0;

  h1 {
    margin: 8px 0 2px;
  }

  .issues {
    margin-left: 12px;
  }
}

.actions {
  display: flex;
  align-items: center;
  gap: var(--gap, 8px);

  // A link that looks like a button: as high as the real ones beside it
  .btn {
    min-height: 32px;
    padding: 0 12px;
    line-height: 30px;
  }
}
</style>
