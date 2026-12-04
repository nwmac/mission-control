<script setup lang="ts">
/** How far a release is, what stands in its way, and when it will probably be done. */
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import PanelCard from './PanelCard.vue';
import StatTile from './StatTile.vue';
import WorkflowBar from './WorkflowBar.vue';
import type { Milestone, Project } from '../composables/useBackend';
import { projectRoute } from '../config/nav';
import type { FlowHistory } from '../utils/flow/history';
import type { Readiness, Warning } from '../utils/flow/readiness';
import { issueRepo } from '../utils/download';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { STUCK_DAYS } from '../utils/workflow';

const props = defineProps<{ project: Project; milestone: Milestone; history: FlowHistory; readiness: Readiness }>();

const t = useTranslation();
const route = useRoute();
const r = computed(() => props.readiness);
const p = computed(() => r.value.progress);
const step = (key?: string) => (key ? t(`workbench.steps.${ key }`) : '');
const text = (w: Warning) => t(`workbench.readiness.warn.${ w.key }`, {
  count: w.count, days: w.key === 'stuck' ? STUCK_DAYS : w.days ?? 0, step: step(w.step)
});

const LINKS = 8;
const issueUrl = (n: number) => `${ issueRepo(props.project).url }/issues/${ n }`;
const board = computed(() => {
  const to = projectRoute(props.project.id, 'workflow') as { query: Record<string, string> };

  return { ...to, query: { project: route.query.project as string ?? to.query.project, milestone: props.milestone.title } };
});

const tiles = computed(() => {
  const f = r.value.forecast;

  return [
    {
      label: t('workbench.readiness.finished'), value: p.value.total ? `${ Math.floor(p.value.finished / p.value.total * 100) }%` : '—', note: t('workbench.readiness.of', { done: num(p.value.finished), total: num(p.value.total) })
    },
    {
      label: t('workbench.readiness.remaining'), value: num(p.value.remaining), note: t('workbench.readiness.notStarted', { count: p.value.notStarted })
    },
    {
      label: t('workbench.readiness.likely'), value: f && p.value.remaining ? calendarDate(f.likely) : '—', note: f && p.value.remaining ? t('workbench.readiness.safe', { date: calendarDate(f.safe) }) : ''
    },
    {
      label: t('workbench.readiness.chance', { step: step(r.value.target.key) }), value: r.value.chance === undefined ? '—' : `${ r.value.chance }%`, note: t('workbench.readiness.due', { date: calendarDate(r.value.target.date) })
    },
  ];
});
</script>

<template>
  <PanelCard
    :title="t('workbench.readiness.title', { name: milestone.title })"
    data-testid="workbench-readiness"
  >
    <template #extra>
      <router-link :to="board">
        {{ t('workbench.readiness.board') }}
      </router-link>
    </template>
    <p
      v-if="!p.total"
      class="text-muted"
    >
      {{ t('workbench.readiness.empty') }}
    </p>
    <div
      v-else
      class="body"
    >
      <WorkflowBar
        :statuses="history.statuses"
        :counts="p.counts"
        :legend="true"
      />
      <div class="tiles">
        <StatTile
          v-for="x in tiles"
          :key="x.label"
          :label="x.label"
          :value="x.value"
          :note="x.note"
        />
      </div>
      <ul v-if="r.warnings.length">
        <li
          v-for="w in r.warnings"
          :key="w.key"
          data-testid="workbench-readiness-warning"
        >
          <i class="icon icon-warning text-warning" />
          {{ text(w) }}
          <span
            v-if="w.issues"
            class="text-small"
          >
            <template
              v-for="n in w.issues.slice(0, LINKS)"
              :key="n"
            >
              <a
                :href="issueUrl(n)"
                target="_blank"
                rel="noopener noreferrer"
              >#{{ n }}</a>{{ ' ' }}
            </template>
            <span
              v-if="w.issues.length > LINKS"
              class="text-muted"
            >{{ t('workbench.flow.more', { count: w.issues.length - LINKS }) }}</span>
          </span>
        </li>
      </ul>
      <p v-else>
        <i class="icon icon-checkmark text-success" />
        {{ t('workbench.readiness.noWarnings') }}
      </p>
      <p class="text-muted text-small">
        {{ t(r.forecast ? `workbench.readiness.basis.${ r.pace.basis }` : 'workbench.readiness.basis.none', { count: r.pace.completed, days: r.pace.perDay.length }) }}
        <template v-if="p.openPrs">
          {{ t('workbench.readiness.prs', { count: p.openPrs }) }}
        </template>
      </p>
    </div>
  </PanelCard>
</template>

<style lang="scss" scoped>
.body {
  display: flex;
  flex-direction: column;
  gap: 16px;

  p,
  ul {
    margin: 0;
  }

  ul {
    padding: 0;
    list-style: none;
  }

  li {
    padding: 3px 0;
  }
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 12px;
}
</style>
