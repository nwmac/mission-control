<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useShell } from '@shell/apis';
import { Banner } from '@components/Banner';
import { RcButton } from '@components/RcButton';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import MilestoneProgress from '../components/MilestoneProgress.vue';
import PanelCard from '../components/PanelCard.vue';
import ProjectPage from '../components/ProjectPage.vue';
import ReleaseDateDialog from '../components/ReleaseDateDialog.vue';
import ReadinessTable from '../components/ReadinessTable.vue';
import ReleaseReadiness from '../components/ReleaseReadiness.vue';
import ReleaseHero from '../components/ReleaseHero.vue';
import ReleaseTimeline from '../components/ReleaseTimeline.vue';
import { Milestone, ProjectFlow, toBackendError } from '../composables/useBackend';
import { useFlowHistory } from '../composables/useFlowHistory';
import { useProject } from '../composables/useProject';
import { projectRoute } from '../config/nav';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { readiness } from '../utils/flow/readiness';
import { labelRules } from '../utils/reports/history';
import {
  Horizon, HORIZONS, horizonEnd, nextReleases, planFor, withinHorizon
} from '../utils/releases';
import type { ReleaseDate } from '../utils/resources';
import { schedule, utcDate } from '../utils/schedule';

const SHIPPED = 5;

const t = useTranslation();
const shell = useShell();
const flow = ref<ProjectFlow | null>(null);
const ctx = useProject(async(p) => {
  flow.value = await ctx.backend.getProjectFlow(p.id);
});
const { project, milestones, legacyPlan } = ctx;

const open = computed(() => milestones.value.filter((m) => m.state === 'open'));
const scheduled = computed(() => open.value.filter((m) => m.dueOn)); // the backend sorts by date
const unscheduled = computed(() => open.value.filter((m) => !m.dueOn).sort((a, b) => b.openIssues - a.openIssues || b.number - a.number));
const shipped = computed(() => milestones.value
  .filter((m) => m.state === 'closed' && m.closedAt)
  .sort((a, b) => (b.closedAt as string).localeCompare(a.closedAt as string))
  .slice(0, SHIPPED));

// Several releases can share the next release day
const next = computed(() => nextReleases(scheduled.value, new Date()));

// How far ahead the schedule looks; remembered in this browser
const HORIZON_KEY = 'workbench.releasesHorizon';
const horizon = ref<Horizon>((() => {
  try {
    const v = window.localStorage.getItem(HORIZON_KEY) as Horizon;

    return HORIZONS.includes(v) ? v : '6';
  } catch {
    return '6';
  }
})());

watch(horizon, (v) => {
  try {
    window.localStorage.setItem(HORIZON_KEY, v);
  } catch {
    // only a convenience
  }
});
const horizonOptions = HORIZONS.map((value) => ({ value, label: t(`workbench.releases.horizon.${ value === 'all' ? 'all' : 'months' }`, { count: Number(value) }) }));
const inHorizon = computed(() => withinHorizon(scheduled.value, horizon.value, new Date()));
const horizonUntil = computed(() => horizonEnd(horizon.value, new Date()));

const selectedNumber = ref<number | null>(null);
const selected = computed(() => scheduled.value.find((m) => m.number === selectedNumber.value) ?? next.value[0]);
const isNext = computed(() => next.value.some((m) => m.number === selected.value?.number));

// Neither the next release nor overdue: titled just "Release"
const isLater = computed(() => !!selected.value?.dueOn && !isNext.value && utcDate(selected.value.dueOn) >= utcDate(new Date()));

const { history, error: historyError } = useFlowHistory(ctx);
const states = computed(() => {
  const h = history.value;

  return h?.state === 'ok' ? scheduled.value.map((milestone) => ({ milestone, readiness: readiness(h, flow.value?.issues ?? [], milestone, labelRules(project.value?.reports)) })) : [];
});
const state = computed(() => states.value.find((s) => s.milestone.number === selected.value?.number));

watch(() => project.value?.id, () => {
  selectedNumber.value = null;
});

function editDate(milestone: Milestone) {
  shell.modal.open(ReleaseDateDialog, {
    props: {
      projectId: project.value?.id,
      milestone,
      onSaved:   () => {
        selectedNumber.value = milestone.number;
        ctx.load();
      },
    },
    width: '560px',
  });
}

// Projects used to have a release plan for all their milestones. Its dates can be copied to them.
const copying = ref(false);
const copyError = ref('');
const needDates = computed(() => scheduled.value.filter((m) => !Object.keys(m.steps ?? {}).length));

async function copyPlan() {
  const p = legacyPlan.value;

  copying.value = true;
  copyError.value = '';
  try {
    const dates: ReleaseDate[] = p ? needDates.value.map((m) => ({
      milestone: m.title,
      ...Object.fromEntries(schedule(planFor(p, m.title), m.dueOn as string).filter((s) => s.key !== 'release').map((s) => [s.key, s.date.toISOString().slice(0, 10)])),
    })) : [];

    await ctx.backend.copyPlanDates(project.value?.id ?? '', dates);
    await ctx.load();
  } catch (e) {
    copyError.value = toBackendError(e).message;
  } finally {
    copying.value = false;
  }
}
</script>

<template>
  <ProjectPage
    :ctx="ctx"
    :title="t('workbench.releases.title')"
  >
    <Banner
      v-if="project?.releasePlanId"
      color="info"
      data-testid="workbench-legacy-plan"
    >
      <div class="legacy">
        <span>{{ legacyPlan ? t('workbench.releases.legacyPlan', { name: legacyPlan.name }) : t('workbench.releases.legacyPlanGone', { name: project.releasePlanId }) }}</span>
        <RcButton
          variant="secondary"
          size="small"
          :disabled="copying"
          data-testid="workbench-copy-plan"
          @click="copyPlan"
        >
          {{ legacyPlan && needDates.length ? t('workbench.releases.copyPlan', { count: needDates.length }) : t('workbench.releases.dropPlan') }}
        </RcButton>
      </div>
    </Banner>
    <Banner
      v-if="copyError"
      color="error"
      :label="copyError"
    />
    <ReleaseHero
      v-if="selected"
      :milestone="selected"
      :editable="true"
      :choices="isNext ? next : undefined"
      @choose="(m) => selectedNumber = m.number"
      @edit-date="editDate(selected)"
    >
      <template
        v-if="isLater"
        #eyebrow
      >
        {{ t('workbench.steps.release') }}
      </template>
    </ReleaseHero>
    <div
      v-else
      class="empty"
    >
      <h3>{{ t('workbench.releases.emptyTitle') }}</h3>
      <p class="text-muted">
        {{ unscheduled.length ? t('workbench.releases.emptyBody') : t('workbench.releases.noMilestones') }}
      </p>
    </div>

    <Banner
      v-if="historyError"
      color="error"
      :label="historyError"
    />
    <template v-if="history && project && selected">
      <ReleaseReadiness
        v-if="state"
        :project="project"
        :milestone="selected"
        :history="history"
        :readiness="state.readiness"
      />
      <p
        v-else
        class="no-flow text-muted"
      >
        {{ t('workbench.readiness.setUp') }}
        <router-link :to="projectRoute(project.id, 'workflow')">
          {{ t('workbench.views.setUp') }}
        </router-link>
      </p>
    </template>

    <PanelCard
      v-if="scheduled.length"
      :title="t('workbench.releases.timeline')"
    >
      <template #extra>
        <ButtonGroup
          v-model:value="horizon"
          :options="horizonOptions"
          size="small"
          data-testid="workbench-timeline-horizon"
        />
      </template>
      <ReleaseTimeline
        v-if="inHorizon.length"
        :milestones="inHorizon"
        :selected="selected?.number"
        :until="horizonUntil"
        @select="(m) => selectedNumber = m.number"
      />
      <p
        v-else
        class="text-muted"
      >
        {{ t('workbench.releases.horizon.none', { count: Number(horizon) }) }}
      </p>
    </PanelCard>

    <PanelCard
      v-if="states.length > 1 && history"
      :title="t('workbench.readiness.all')"
    >
      <ReadinessTable
        :rows="states"
        :statuses="history.statuses"
        :selected="selected?.number"
        @select="(m) => selectedNumber = m.number"
      />
    </PanelCard>

    <div class="columns">
      <PanelCard
        v-if="unscheduled.length"
        :title="t('workbench.releases.unscheduled')"
        :count="unscheduled.length"
      >
        <p class="text-muted">
          {{ t('workbench.releases.unscheduledHelp') }}
        </p>
        <MilestoneProgress
          v-for="m in unscheduled"
          :key="m.number"
          :milestone="m"
        >
          <RcButton
            variant="secondary"
            size="small"
            :aria-label="t('workbench.releases.changeDate', { name: m.title })"
            data-testid="workbench-set-date"
            @click="editDate(m)"
          >
            {{ t('workbench.releases.setDate') }}
          </RcButton>
        </MilestoneProgress>
      </PanelCard>

      <PanelCard
        v-if="shipped.length"
        :title="t('workbench.releases.shipped')"
      >
        <ul class="shipped">
          <li
            v-for="m in shipped"
            :key="m.number"
          >
            <i class="icon icon-checkmark text-success" />
            <a
              :href="m.htmlUrl"
              target="_blank"
              rel="noopener noreferrer"
            >{{ m.title }}</a>
            <span class="text-muted">{{ t('workbench.releases.shippedOn', { date: calendarDate(m.closedAt) }) }}</span>
          </li>
        </ul>
      </PanelCard>
    </div>
  </ProjectPage>
</template>

<style lang="scss" scoped>
.empty {
  padding: 48px 16px;
  border: var(--border-width) dashed var(--border);
  border-radius: 12px;
  text-align: center;

  h3,
  p {
    margin: 0 0 4px;
  }
}

.legacy {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
  width: 100%;
}

.no-flow {
  margin: 0;
}

.columns {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--gap-lg, 24px);

  > :first-child {
    flex: 3 1 560px;
  }

  > :nth-child(2) {
    flex: 1 1 280px;
  }
}

.shipped {
  margin: 0;
  padding: 0;
  list-style: none;

  li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 36px;
  }

  span {
    margin-left: auto;
  }
}
</style>
