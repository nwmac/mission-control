<script setup lang="ts">
/** How long work takes, where the time goes, and when releases will probably be done. */
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import type { ChartConfiguration } from 'chart.js';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import { Banner } from '@components/Banner';
import BarList from '../components/BarList.vue';
import ChartLegend from '../components/ChartLegend.vue';
import FlowFrame from '../components/FlowFrame.vue';
import PanelCard from '../components/PanelCard.vue';
import ReadinessTable from '../components/ReadinessTable.vue';
import ReportChart from '../components/ReportChart.vue';
import StatTile from '../components/StatTile.vue';
import { useFlowHistory } from '../composables/useFlowHistory';
import { useProject } from '../composables/useProject';
import { ProjectFlow } from '../composables/useBackend';
import { useQuery } from '../composables/useQuery';
import { projectRoute } from '../config/nav';
import { COLORS, cssColor, Palette } from '../utils/chart';
import { cycleTimes, DAY_S, leadTimes, quantile } from '../utils/flow/history';
import { readiness } from '../utils/flow/readiness';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { labelRules, num, round1 } from '../utils/reports/history';

const RANGES = ['14', '30', '90', '365'] as const;

const t = useTranslation();
const router = useRouter();
const flow = ref<ProjectFlow | null>(null);
const ctx = useProject(async(p) => {
  flow.value = await ctx.backend.getProjectFlow(p.id);
});
const { project, milestones } = ctx;
const { history, error } = useFlowHistory(ctx);
const q = useQuery();
const measure = q.choice('measure', ['lead', 'cycle'] as const, 'lead');
const range = q.choice('range', RANGES, '90');

const items = computed(() => {
  const since = Date.now() / 1000 - Number(range.value) * DAY_S;

  return history.value ? (measure.value === 'lead' ? leadTimes : cycleTimes)(history.value, since) : [];
});
const times = computed(() => items.value.map((i) => i.days));
const median = computed(() => quantile(times.value, 0.5));
const p85 = computed(() => quantile(times.value, 0.85));
const day = (n: number | null) => (n === null ? '—' : num(round1(n)));
const tiles = computed(() => [
  {
    label: t('workbench.cycle.finished'), value: num(items.value.length), unit: ''
  },
  {
    label: t('workbench.cycle.median'), value: day(median.value), unit: t('workbench.cycle.unit')
  },
  {
    label: t('workbench.cycle.p85'), value: day(p85.value), unit: t('workbench.cycle.unit')
  },
  {
    label: t('workbench.cycle.perWeek'), value: num(round1(items.value.length / (Number(range.value) / 7))), unit: ''
  },
]);
const since = computed(() => (history.value?.recordedSince ? new Date(history.value.recordedSince * 1000).toLocaleDateString(undefined, {
  day: 'numeric', month: 'long', year: 'numeric'
}) : ''));

// Where the time goes, on average
const spent = computed(() => (measure.value === 'cycle' && items.value.length ? (history.value?.statuses ?? []).flatMap((s, i): [string, number][] => {
  const n = items.value.reduce((a, x) => a + x.byStatus[i], 0) / items.value.length;

  return s.kind !== 'done' && n > 0 ? [[s.name, round1(n)]] : [];
}) : []));

const legend = computed(() => [
  { label: t('workbench.cycle.issue'), color: COLORS.issues }, {
    label: t('workbench.cycle.median'), color: 'body-text', line: true
  }, {
    label: t('workbench.cycle.p85'), color: COLORS.grew, line: true
  },
]);
const config = computed(() => (c: Palette): ChartConfiguration => {
  const list = items.value;
  const max = Date.now() / 1000;
  const min = max - Number(range.value) * DAY_S;
  const line = (y: number | null, color: string, label: string) => ({
    type: 'line' as const, label, data: y === null ? [] : [{ x: min, y }, { x: max, y }], borderColor: c(color), borderWidth: 2, pointRadius: 0, pointHitRadius: 0
  });

  return {
    type: 'scatter',
    data: {
      datasets: [
        {
          label: t('workbench.cycle.issue'), data: list.map((i) => ({ x: i.at, y: round1(i.days) })), backgroundColor: c(COLORS.issues, 0.6), borderColor: c('body-bg'), borderWidth: 1, pointRadius: 4, pointHoverRadius: 6
        },
        line(median.value, 'body-text', t('workbench.cycle.median')),
        line(p85.value, COLORS.grew, t('workbench.cycle.p85')),
      ],
    },
    options: {
      interaction: { mode: 'nearest', intersect: false },
      scales:      {
        x: {
          type:  'linear',
          min,
          max,
          grid:  { display: false },
          ticks: {
            maxRotation: 0, maxTicksLimit: 8, callback: (v) => calendarDate(new Date(Number(v) * 1000), 'day')
          }
        },
        y: {
          beginAtZero: true,
          title:       {
            display: true, text: t('workbench.cycle.unit'), color: c('input-label')
          }
        },
      },
      plugins: {
        tooltip: {
          filter:    (i) => i.datasetIndex === 0,
          callbacks: {
            title: (its) => its.map((i) => `#${ list[i.dataIndex]?.number }`).join(', '),
            label: (i) => `${ num(list[i.dataIndex].days) } ${ t('workbench.cycle.unit') }, ${ calendarDate(new Date(list[i.dataIndex].at * 1000)) }`,
          }
        }
      },
    },
  };
});

const releases = computed(() => {
  const h = history.value;

  return h ? milestones.value.filter((m) => m.state === 'open' && m.dueOn)
    .map((milestone) => ({ milestone, readiness: readiness(h, flow.value?.issues ?? [], milestone, labelRules(project.value?.reports)) })) : [];
});
</script>

<template>
  <FlowFrame
    :ctx="ctx"
    :title="t('workbench.nav.cycle')"
    :history="history"
    :error="error"
  >
    <div class="controls">
      <ButtonGroup
        v-model:value="measure"
        :options="['lead', 'cycle'].map((value) => ({ value, label: t(`workbench.cycle.${ value }`) }))"
        size="medium"
        data-testid="workbench-cycle-measure"
      />
      <ButtonGroup
        v-model:value="range"
        :options="RANGES.map((value) => ({ value, label: t('workbench.flowPage.days', { count: value }) }))"
        size="medium"
        data-testid="workbench-cycle-range"
      />
      <span class="text-muted">{{ t(`workbench.cycle.${ measure }Help`) }}</span>
    </div>
    <Banner
      v-if="measure === 'cycle'"
      color="info"
      :label="t('workbench.cycle.recorded', { date: since })"
    />
    <div class="tiles">
      <StatTile
        v-for="x in tiles"
        :key="x.label"
        :label="x.label"
        :value="x.value"
        :unit="x.unit"
      />
    </div>
    <PanelCard
      v-if="items.length"
      :title="t(`workbench.cycle.${ measure }`)"
    >
      <ChartLegend :items="legend" />
      <ReportChart
        :config="config"
        :label="t(`workbench.cycle.${ measure }`)"
        :height="340"
      />
    </PanelCard>
    <PanelCard
      v-if="spent.length"
      :title="t('workbench.cycle.spent')"
    >
      <BarList
        :rows="spent"
        :color="cssColor(COLORS.issues)"
        :empty="''"
      />
    </PanelCard>
    <PanelCard
      v-if="releases.length && project"
      :title="t('workbench.cycle.forecasts')"
    >
      <ReadinessTable
        :rows="releases"
        :statuses="history?.statuses ?? []"
        @select="router.push(projectRoute(project.id, 'releases'))"
      />
      <p class="text-muted text-small help">
        {{ t('workbench.cycle.forecastHelp') }}
      </p>
    </PanelCard>
  </FlowFrame>
</template>

<style lang="scss" scoped>
.controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}

.help {
  margin: 12px 0 0;
}
</style>
