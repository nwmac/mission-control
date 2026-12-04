<script setup lang="ts">
import { computed } from 'vue';
import type { ChartConfiguration, Plugin } from 'chart.js';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import Select from '@shell/components/form/Select.vue';
import { Checkbox } from '@components/Form/Checkbox';
import ChartLegend from '../components/ChartLegend.vue';
import LabelFilter from '../components/LabelFilter.vue';
import PanelCard from '../components/PanelCard.vue';
import ReportChart from '../components/ReportChart.vue';
import ReportPage from '../components/ReportPage.vue';
import StatTile from '../components/StatTile.vue';
import { useHistory } from '../composables/useHistory';
import { useQuery } from '../composables/useQuery';
import { COLORS, Palette } from '../utils/chart';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { releaseVersion } from '../utils/reports/cycles';
import { dayToDate, num } from '../utils/reports/history';
import {
  backlog, Bucket, bucketStart, flow, monthsBefore
} from '../utils/reports/trends';

const t = useTranslation();
const h = useHistory();
const q = useQuery();

const RANGES = ['1', '3', '6', '12', '24', '36', '60', 'all'] as const;
const view = q.choice('view', ['backlog', 'flow'] as const, 'backlog');
const type = q.choice('type', ['issues', 'prs'] as const, 'issues');
const bucket = q.choice<Bucket>('per', ['day', 'week', 'month'], 'week');
const range = q.choice('range', RANGES, '12');
const label = q.text('label');
const weekends = q.flag('weekends', true);
const stats = q.flag('stats', true);
const releases = q.flag('releases', true);

const options = (group: string, values: readonly string[]) => values.map((value) => ({ value, label: t(`workbench.trends.${ group }.${ value }`) }));

const ofType = computed(() => (h.history.value?.items ?? []).filter((i) => i.isPr === (type.value === 'prs')));
const items = computed(() => (label.value ? ofType.value.filter((i) => i.labels.includes(label.value)) : ofType.value));
const today = computed(() => h.history.value?.today ?? 0);

const from = computed(() => {
  const first = items.value.reduce((m, i) => Math.min(m, i.created), today.value);
  const wanted = range.value === 'all' ? first : monthsBefore(today.value, Number(range.value));

  return Math.max(wanted, first); // nothing before the first issue
});

const flows = computed(() => flow(items.value, bucket.value, from.value, today.value));
const open = computed(() => backlog(items.value, from.value, today.value));
const perDay = computed(() => view.value === 'backlog' || bucket.value === 'day');

const points = computed(() => (view.value === 'backlog' ? open.value.map((x) => x.day) : flows.value.map((x) => x.start)));

const tiles = computed(() => {
  const signed = (n: number) => `${ n > 0 ? '+' : '' }${ num(n) }`;

  if (view.value === 'flow') {
    const opened = flows.value.reduce((n, f) => n + f.opened, 0);
    const closed = flows.value.reduce((n, f) => n + f.closed, 0);

    return [['opened', num(opened)], ['closed', num(closed)], ['net', signed(opened - closed)]];
  }
  const v = open.value.map((x) => x.open);

  return v.length ? [['openNow', num(v[v.length - 1])], ['openStart', num(v[0])], ['change', signed(v[v.length - 1] - v[0])], ['peak', num(Math.max(...v))], ['low', num(Math.min(...v))]] : [];
});

const legend = computed(() => (view.value === 'flow' ? [
  { label: t('workbench.trends.opened'), color: COLORS.opened },
  { label: t('workbench.trends.closed'), color: COLORS.closed },
  {
    label: t('workbench.trends.net'), color: COLORS.net, line: true
  },
] : [{
  label: t('workbench.trends.openItems'), color: COLORS.current, line: true
}]));

const minorTags = computed(() => (h.history.value?.releases ?? []).filter(([tag]) => releaseVersion(tag)?.patch === 0));

const axisLabel = (day: number) => dayToDate(day).toLocaleDateString(undefined, {
  timeZone: 'UTC', month: 'short', ...(bucket.value === 'month' && view.value === 'flow' ? { year: '2-digit' } : { day: 'numeric' }), ...(points.value.length > 400 ? { year: '2-digit' } : {})
});

function marks(c: Palette): Plugin {
  const days = points.value;
  const pos = new Map(days.map((d, i) => [d, i]));
  const values = open.value.map((x) => x.open);
  // Read up front: the chart would not notice changes to what is only read while drawing
  const showWeekends = perDay.value && weekends.value && days.length <= 400;
  const showStats = view.value === 'backlog' && stats.value && values.length > 0;
  const tags = releases.value ? minorTags.value.map(([tag, day]) => ({ tag, i: pos.get(view.value === 'backlog' ? day : bucketStart(day, bucket.value)) })) : [];

  return {
    id: 'marks',
    beforeDatasetsDraw({ ctx, chartArea: a, scales: { x } }) {
      if (!showWeekends) {
        return;
      }
      const half = (x.right - x.left) / days.length / 2;

      ctx.save();
      ctx.fillStyle = c('border', 0.45);
      days.forEach((d, i) => {
        if ([0, 6].includes(dayToDate(d).getUTCDay())) {
          ctx.fillRect(x.getPixelForValue(i) - half, a.top, half * 2, a.bottom - a.top);
        }
      });
      ctx.restore();
    },
    afterDatasetsDraw({ ctx, chartArea: a, scales: { x, y } }) {
      ctx.save();
      ctx.font = '11px Lato, sans-serif';
      ctx.textBaseline = 'middle';
      if (showStats) {
        const avg = Math.round(values.reduce((s, v) => s + v, 0) / values.length);
        let above = -Infinity;

        ([['peak', Math.max(...values), COLORS.grew], ['average', avg, COLORS.net], ['low', Math.min(...values), COLORS.shrank]] as const).forEach(([name, v, color]) => {
          const at = y.getPixelForValue(v);
          const text = `${ t(`workbench.trends.${ name }`) } ${ num(v) }`;

          ctx.strokeStyle = c(color);
          ctx.setLineDash([6, 4]);
          ctx.beginPath();
          ctx.moveTo(a.left, at);
          ctx.lineTo(a.right, at);
          ctx.stroke();
          ctx.setLineDash([]);
          ctx.fillStyle = c('body-text');
          // beside the plot, and not on top of each other
          above = Math.max(at, above + 14);
          ctx.fillText(text, a.right + 8, above);
        });
      }
      tags.forEach(({ tag, i }) => {
        if (i === undefined) {
          return;
        }
        const at = x.getPixelForValue(i);

        ctx.strokeStyle = c('input-label');
        ctx.setLineDash([3, 4]);
        ctx.beginPath();
        ctx.moveTo(at, a.top);
        ctx.lineTo(at, a.bottom);
        ctx.stroke();
        ctx.setLineDash([]);
        ctx.save();
        ctx.translate(at + 7, a.top + 4);
        ctx.rotate(Math.PI / 2);
        ctx.fillStyle = c('input-label');
        ctx.fillText(tag, 0, 0);
        ctx.restore();
      });
      ctx.restore();
    },
  };
}

const config = computed(() => (c: Palette): ChartConfiguration => {
  const labels = points.value.map(axisLabel);
  const title = (its: { dataIndex: number }[]) => calendarDate(dayToDate(points.value[its[0].dataIndex]), 'long');
  const scales = {
    x: {
      grid:  { display: false },
      ticks: {
        maxRotation: 0, autoSkip: true, autoSkipPadding: 16
      }
    },
    y: {}
  };

  if (view.value === 'backlog') {
    return {
      type: 'line',
      data: {
        labels,
        datasets: [{
          label: t('workbench.trends.openItems'), data: open.value.map((x) => x.open), borderColor: c(COLORS.current), backgroundColor: c(COLORS.current), borderWidth: 2, pointRadius: 0, pointHoverRadius: 4
        }]
      },
      options: {
        scales, layout: { padding: { right: stats.value ? 90 : 0 } }, plugins: { tooltip: { callbacks: { title } } }
      },
      plugins: [marks(c)],
    };
  }

  return {
    type: 'bar',
    data: {
      labels,
      datasets: [
        {
          type: 'line', label: t('workbench.trends.net'), data: flows.value.map((f) => f.net), borderColor: c(COLORS.net), backgroundColor: c(COLORS.net), borderWidth: 2, pointRadius: 0, pointHoverRadius: 4
        },
        {
          label: t('workbench.trends.opened'), data: flows.value.map((f) => f.opened), backgroundColor: c(COLORS.opened), grouped: false
        },
        {
          label: t('workbench.trends.closed'), data: flows.value.map((f) => -f.closed), backgroundColor: c(COLORS.closed), grouped: false
        },
      ],
    },
    options: {
      scales:  { ...scales, y: { ticks: { callback: (v) => num(Math.abs(Number(v))) } } },
      plugins: { tooltip: { callbacks: { title, label: (i) => `${ i.dataset.label }: ${ num(i.datasetIndex === 0 ? Number(i.raw) : Math.abs(Number(i.raw))) }` } } },
    },
    plugins: [marks(c)],
  };
});
</script>

<template>
  <ReportPage
    :h="h"
    :title="t('workbench.nav.trends')"
  >
    <template #controls>
      <ButtonGroup
        v-model:value="view"
        :options="options('views', ['backlog', 'flow'])"
        size="medium"
        data-testid="workbench-view"
      />
      <ButtonGroup
        v-model:value="type"
        :options="options('types', ['issues', 'prs'])"
        size="medium"
        data-testid="workbench-type"
      />
      <ButtonGroup
        v-if="view === 'flow'"
        v-model:value="bucket"
        :options="options('buckets', ['day', 'week', 'month'])"
        size="medium"
        data-testid="workbench-bucket"
      />
      <Select
        v-model:value="range"
        class="range"
        :options="options('ranges', RANGES)"
        :searchable="false"
        :clearable="false"
        data-testid="workbench-trend-range"
      />
      <LabelFilter
        v-model:value="label"
        :items="ofType"
      />
    </template>

    <div class="tiles">
      <StatTile
        v-for="[k, v] in tiles"
        :key="k"
        :label="t(`workbench.trends.${ k }`)"
        :value="v"
      />
    </div>

    <PanelCard :title="t(`workbench.trends.title.${ view }`)">
      <template #extra>
        <div class="toggles">
          <Checkbox
            v-if="perDay"
            v-model:value="weekends"
            :label="t('workbench.trends.weekends')"
          />
          <Checkbox
            v-if="view === 'backlog'"
            v-model:value="stats"
            :label="t('workbench.trends.stats')"
          />
          <Checkbox
            v-if="minorTags.length"
            v-model:value="releases"
            :label="t('workbench.trends.releases')"
          />
        </div>
      </template>
      <ChartLegend :items="legend" />
      <ReportChart
        :config="config"
        :label="t(`workbench.trends.title.${ view }`)"
        :height="440"
      />
    </PanelCard>
  </ReportPage>
</template>

<style lang="scss" scoped>
.range {
  width: 150px;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}

.toggles {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
}
</style>
