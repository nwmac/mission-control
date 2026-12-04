<script setup lang="ts">
import { computed } from 'vue';
import { RcButton } from '@components/RcButton';
import ProjectAvatar from './ProjectAvatar.vue';
import { Project } from '../composables/useBackend';
import { useTranslation } from '../utils/i18n';
import { releaseStatus, syncStatus } from '../utils/projectStatus';
import { calendarDate, compactNumber, shortDate } from '../utils/format';
import { percentDone } from '../utils/schedule';
import { projectRoute } from '../config/nav';

const props = defineProps<{
  project: Project;

}>();

const emit = defineEmits<{
  edit: [project: Project];
  sync: [project: Project];
  remove: [project: Project];
}>();

const t = useTranslation();

const gh = computed(() => props.project.github);
const summary = computed(() => props.project.summary);
const milestone = computed(() => summary.value.nextMilestone);
const syncing = computed(() => props.project.sync.status === 'running');

const progress = computed(() => (milestone.value ? percentDone(milestone.value) : 0));
const status = computed(() => (milestone.value ? releaseStatus(milestone.value, t) : undefined));
const steps = computed(() => status.value?.steps ?? []);
const upcomingText = computed(() => status.value?.nextText ?? '');
const sync = computed(() => syncStatus(props.project, t));
</script>

<template>
  <article
    class="project-card"
    :aria-busy="syncing"
    data-testid="workbench-project-card"
  >
    <header class="head">
      <ProjectAvatar
        :name="project.name"
        :src="gh.avatarUrl"
      />
      <div class="title">
        <h3
          class="name"
          :title="project.name"
        >
          <router-link
            class="open"
            :to="projectRoute(project.id)"
          >
            {{ project.name }}
          </router-link>
        </h3>
        <a
          class="repo text-muted"
          :href="gh.htmlUrl"
          target="_blank"
          rel="noopener noreferrer"
          :title="t('workbench.card.openRepo')"
        >
          <i class="icon icon-github" />
          {{ project.owner }}/{{ project.repo }}
        </a>
        <div
          v-if="project.issues"
          class="text-muted text-small issue-source"
          :title="project.issues.labels?.join(', ')"
        >
          {{ t('workbench.project.issuesFrom') }} {{ project.issues.repository || `${ project.owner }/${ project.repo }` }}<template v-if="project.issues.labels?.length">
            · {{ project.issues.labels.join(', ') }}
          </template>
        </div>
      </div>

      <span
        v-if="gh.archived"
        class="pill pill-muted"
      >{{ t('workbench.card.archived') }}</span>
    </header>

    <!-- Next release: the next open GitHub milestone with a due date -->
    <section class="release">
      <template v-if="milestone">
        <div class="release-row">
          <div class="release-main">
            <div class="text-muted text-small">
              {{ t('workbench.card.nextRelease') }}
            </div>
            <a
              class="release-title"
              :href="milestone.htmlUrl"
              target="_blank"
              rel="noopener noreferrer"
            >{{ milestone.title }}</a>
            <span class="text-muted"> · {{ calendarDate(milestone.dueOn) }}</span>
          </div>
          <span
            class="text-muted text-small"
            :title="t('workbench.card.milestoneProgress', { closed: milestone.closedIssues, total: milestone.openIssues + milestone.closedIssues })"
          >{{ progress }}%</span>
        </div>
        <div
          class="progress"
          role="progressbar"
          :aria-valuenow="progress"
          aria-valuemin="0"
          aria-valuemax="100"
        >
          <div
            class="progress-fill"
            :style="{ width: `${progress}%` }"
          />
        </div>

        <ol
          v-if="steps.length"
          class="steps"
          :style="{ '--steps': steps.length }"
        >
          <li
            v-for="s in steps"
            :key="s.key"
            :class="s.state"
            :title="t(`workbench.steps.${s.key}`)"
          >
            <span class="step-label">{{ t(`workbench.stepsShort.${s.key}`) }}</span>
            <span class="step-date">{{ calendarDate(s.date, 'day') }}</span>
          </li>
        </ol>
        <div
          v-if="upcomingText"
          class="text-small upcoming"
        >
          {{ upcomingText }}
        </div>
      </template>

      <template v-else>
        <div class="text-muted text-small">
          {{ gh.latestRelease ? t('workbench.card.latestRelease') : t('workbench.card.nextRelease') }}
        </div>
        <div v-if="gh.latestRelease">
          <a
            class="release-title"
            :href="gh.latestRelease.url"
            target="_blank"
            rel="noopener noreferrer"
          >{{ gh.latestRelease.tag }}</a>
          <span class="text-muted"> · {{ shortDate(gh.latestRelease.publishedAt) }}</span>
        </div>
        <div class="text-small text-muted">
          {{ t('workbench.card.noMilestone') }}
        </div>
      </template>
    </section>

    <dl class="stats">
      <div>
        <dt>{{ t('workbench.card.openIssues') }}</dt>
        <dd>{{ compactNumber(summary.openIssues) }}</dd>
      </div>
      <div>
        <dt>{{ t('workbench.card.openPrs') }}</dt>
        <dd>{{ compactNumber(summary.openPrs) }}</dd>
      </div>
      <div>
        <dt>{{ t('workbench.card.milestones') }}</dt>
        <dd>{{ summary.openMilestones }}</dd>
      </div>
      <div>
        <dt>{{ t('workbench.card.boardItems') }}</dt>
        <dd :title="project.board?.title">
          {{ project.board ? compactNumber(project.board.itemCount) : '—' }}
        </dd>
      </div>
    </dl>

    <footer class="foot">
      <span
        class="sync text-small"
        :title="project.sync.message || ''"
        data-testid="workbench-sync-status"
      >
        <i
          class="icon"
          :class="sync.icon"
        />
        {{ sync.text }}
      </span>

      <div class="actions">
        <a
          v-if="project.boardUrl"
          class="btn btn-sm role-tertiary"
          :href="project.boardUrl"
          target="_blank"
          rel="noopener noreferrer"
          :aria-label="t('workbench.card.board')"
          :title="t('workbench.card.board')"
        >
          <i class="icon icon-external-link" />
        </a>
        <RcButton
          variant="tertiary"
          size="small"
          :aria-label="t('workbench.card.edit', { name: project.name })"
          @click="emit('edit', project)"
        >
          <i class="icon icon-edit" />
        </RcButton>
        <RcButton
          variant="tertiary"
          size="small"
          :aria-label="t('workbench.card.sync', { name: project.name })"
          :disabled="syncing"
          @click="emit('sync', project)"
        >
          <i class="icon icon-refresh" />
        </RcButton>
        <RcButton
          variant="tertiary"
          size="small"
          :aria-label="t('workbench.card.delete', { name: project.name })"
          @click="emit('remove', project)"
        >
          <i class="icon icon-trash" />
        </RcButton>
      </div>
    </footer>
  </article>
</template>

<style lang="scss" scoped>
.project-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--gap-md, 16px);
  padding: 16px;
  min-width: 0;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-md);
}

.project-card:hover {
  border-color: var(--primary);
  box-shadow: 0 2px 8px var(--shadow);
}

// The whole card opens the project; other links and buttons sit above that area
.open {
  color: var(--body-text);

  &:hover {
    text-decoration: none;
  }

  &::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: var(--border-radius-md);
  }

  &:focus-visible {
    outline: none;

    &::after {
      @include focus-outline;
    }
  }
}

.repo,
.release-title,
.sync,
.actions {
  position: relative;
}

.head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.title {
  flex: 1;
  min-width: 0;
}

.name {
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.issue-source {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.repo {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pill {
  flex: 0 0 auto;
  max-width: 120px;
  padding: 1px 8px;
  overflow: hidden;
  border-radius: 30px;
  font-size: 12px;
  line-height: 19px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pill-muted {
  background: var(--disabled-bg);
  color: var(--disabled-text);
}

.release {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  background: var(--sortable-table-header-bg);
  border-radius: var(--border-radius);
}

.release-row {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--gap, 8px);
}

.release-main {
  min-width: 0;
}

.release-title {
  font-weight: 700;
}

.progress {
  height: 4px;
  background: var(--progress-bg, var(--border));
  border-radius: 2px;
  overflow: hidden;
}

.progress-fill {
  height: 100%;
  background: var(--success);
}

.steps {
  display: grid;
  grid-template-columns: repeat(var(--steps), minmax(0, 1fr));
  gap: 4px;
  margin: 4px 0 0;
  padding: 0;
  list-style: none;

  li {
    display: flex;
    flex-direction: column;
    padding: 4px 6px;
    border-top: 3px solid var(--border);
    font-size: 12px;
    line-height: 16px;
    min-width: 0;
  }

  .step-label,
  .step-date {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .step-label {
    color: var(--disabled-text);
  }

  .step-date {
    font-weight: 700;
  }

  .done {
    border-top-color: var(--success);
    opacity: 0.6;
  }

  .next {
    border-top-color: var(--primary);

    .step-label {
      color: var(--primary);
    }
  }
}

.upcoming {
  color: var(--primary);
}

.stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--gap, 8px);
  margin: 0;

  dt {
    color: var(--disabled-text);
    font-size: 12px;
  }

  dd {
    margin: 0;
    font-size: 18px;
    font-weight: 700;
  }
}

.foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--gap, 8px);
  margin-top: auto;
  padding-top: 8px;
  border-top: var(--border-width) solid var(--subtle-border);
}

.sync {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  color: var(--disabled-text);
  white-space: nowrap;
}

.actions {
  display: flex;
  gap: 4px;
}
</style>
