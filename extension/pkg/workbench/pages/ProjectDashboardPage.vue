<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import MilestoneProgress from '../components/MilestoneProgress.vue';
import PanelCard from '../components/PanelCard.vue';
import ProjectPage from '../components/ProjectPage.vue';
import WorkflowBar from '../components/WorkflowBar.vue';
import ReleaseHero from '../components/ReleaseHero.vue';
import { Issue, Label, ProjectFlow } from '../composables/useBackend';
import { useProject } from '../composables/useProject';
import { projectRoute } from '../config/nav';
import { relativeTime } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { nextReleases } from '../utils/releases';
import { countBy } from '../utils/workflow';

const TOP = 6;
const RECENT = 5;

const t = useTranslation();
const issues = ref<Issue[]>([]);
const labels = ref<Label[]>([]);
const flow = ref<ProjectFlow | null>(null);

const ctx = useProject(async(p) => {
  [issues.value, labels.value, flow.value] = await Promise.all([
    ctx.backend.listOpenIssues(p.id),
    ctx.backend.listLabels(p.id),
    ctx.backend.getProjectFlow(p.id),
  ]);
});
const { project, milestones } = ctx;

const stats = computed(() => {
  const s = project.value?.summary;

  return s ? [
    { key: 'issues', value: s.openIssues },
    { key: 'prs', value: s.openPrs },
    { key: 'milestones', value: s.openMilestones },
    ...(project.value?.board ? [{ key: 'board', value: project.value.board.itemCount }] : []),
  ] : [];
});

// Several releases can share the next release day: the highest version comes first
const nextOnes = computed(() => (project.value?.summary.nextMilestone ? nextReleases(milestones.value.filter((m) => m.state === 'open' && m.dueOn), new Date()) : []));
const chosen = ref<number | null>(null);
const next = computed(() => nextOnes.value.find((m) => m.number === chosen.value) ?? nextOnes.value[0] ?? project.value?.summary.nextMilestone);

watch(() => project.value?.id, () => {
  chosen.value = null;
});

// Scheduled first (the backend sorts those by date), then the ones with most open work
const openMilestones = computed(() => milestones.value
  .filter((m) => m.state === 'open' && m.openIssues + m.closedIssues > 0)
  .sort((a, b) => Number(!a.dueOn) - Number(!b.dueOn) || (a.dueOn ? 0 : b.openIssues - a.openIssues))
  .slice(0, TOP));

const topLabels = computed(() => {
  const counts = new Map<string, number>();
  const colors = new Map(labels.value.map((l) => [l.name, l.color]));

  issues.value.forEach((i) => i.labels.forEach((l) => counts.set(l, (counts.get(l) ?? 0) + 1)));
  const top = [...counts].sort((a, b) => b[1] - a[1]).slice(0, TOP);
  const max = top[0]?.[1] ?? 1;

  return top.map(([name, count]) => ({
    name, count, width: (count / max) * 100, color: /^[0-9a-f]{6}$/i.test(colors.get(name) ?? '') ? `#${ colors.get(name) }` : 'rgb(var(--sizzle-0))'
  }));
});

const counts = computed(() => countBy(flow.value?.issues ?? []));

const recent = computed(() => [
  { key: 'recentPrs', items: issues.value.filter((i) => i.isPr).slice(0, RECENT) },
  { key: 'recentIssues', items: issues.value.filter((i) => !i.isPr).slice(0, RECENT) },
]);
</script>

<template>
  <ProjectPage :ctx="ctx">
    <template v-if="project">
      <ReleaseHero
        v-if="next"
        :milestone="next"

        :choices="nextOnes"
        @choose="(m) => chosen = m.number"
      />

      <div class="stats">
        <div
          v-for="s in stats"
          :key="s.key"
          class="stat"
        >
          <strong>{{ s.value.toLocaleString() }}</strong>
          <span class="text-muted">{{ t(`workbench.dash.${ s.key }`) }}</span>
        </div>
      </div>

      <div class="grid">
        <PanelCard :title="t('workbench.dash.progressTitle')">
          <template #extra>
            <router-link :to="projectRoute(project.id, 'releases')">
              {{ t('workbench.dash.viewReleases') }}
            </router-link>
          </template>
          <MilestoneProgress
            v-for="m in openMilestones"
            :key="m.number"
            :milestone="m"
          />
          <p
            v-if="!openMilestones.length"
            class="text-muted"
          >
            {{ t('workbench.dash.noOpenMilestones') }}
          </p>
        </PanelCard>

        <PanelCard :title="t('workbench.dash.labelsTitle')">
          <ul class="labels">
            <li
              v-for="l in topLabels"
              :key="l.name"
            >
              <span
                class="label-name"
                :title="l.name"
              >{{ l.name }}</span>
              <span class="label-bar"><span :style="{ width: `${ l.width }%`, background: l.color }" /></span>
              <strong>{{ l.count }}</strong>
            </li>
          </ul>
          <p
            v-if="!topLabels.length"
            class="text-muted"
          >
            {{ t('workbench.dash.noLabels') }}
          </p>
        </PanelCard>
      </div>

      <PanelCard
        v-if="flow && flow.state === 'ok'"
        :title="t('workbench.dash.workflowTitle')"
      >
        <template #extra>
          <router-link :to="projectRoute(project.id, 'workflow')">
            {{ t('workbench.dash.viewWorkflow') }}
          </router-link>
        </template>
        <WorkflowBar
          v-if="Object.keys(counts).length"
          :statuses="flow.statuses"
          :counts="counts"
          :done-days="flow.doneDays"
          :legend="true"
        />
        <p
          v-else
          class="text-muted"
        >
          {{ t('workbench.flow.state.unmapped') }}
        </p>
      </PanelCard>

      <div class="grid even">
        <PanelCard
          v-for="r in recent"
          :key="r.key"
          :title="t(`workbench.dash.${ r.key }`)"
        >
          <ul class="recent">
            <li
              v-for="i in r.items"
              :key="i.number"
            >
              <a
                :href="i.htmlUrl"
                target="_blank"
                rel="noopener noreferrer"
                :title="i.title"
              >{{ i.title }}</a>
              <span class="text-muted text-small">{{ t('workbench.dash.by', { number: i.number, author: i.author }) }} · {{ relativeTime(i.updatedAt) }}</span>
            </li>
          </ul>
          <p
            v-if="!r.items.length"
            class="text-muted"
          >
            {{ t('workbench.dash.none') }}
          </p>
        </PanelCard>
      </div>
    </template>
  </ProjectPage>
</template>

<style lang="scss" scoped>
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: var(--gap-md, 16px);
}

.stat {
  display: flex;
  flex-direction: column;
  padding: 16px 20px;
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-lg, 8px);

  strong {
    font-size: 32px;
    line-height: 1.2;
  }
}

.grid {
  display: flex;
  flex-wrap: wrap;
  gap: var(--gap-lg, 24px);

  > * {
    flex: 1 1 340px;
  }

  > :first-child {
    flex: 2 1 540px;
  }

  &.even > * {
    flex: 1 1 400px;
  }
}

.labels li {
  display: grid;
  grid-template-columns: minmax(90px, 150px) 1fr 40px;
  align-items: center;
  gap: 12px;
  min-height: 44px;

  strong {
    text-align: right;
  }
}

.label-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.label-bar span {
  display: block;
  height: 12px;
  border-radius: 6px;
  // some label colours are close to the page background
  box-shadow: inset 0 0 0 1px var(--border);
}

.recent li {
  display: flex;
  flex-direction: column;
  padding: 8px 0;

  & + li {
    border-top: var(--border-width) solid var(--border);
  }

  a {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}
</style>
