<script setup lang="ts">
/** Cumulative flow: how much work had which status over time, and where it piles up. */
import { computed } from 'vue';
import type { ChartConfiguration } from 'chart.js';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import { Banner } from '@components/Banner';
import ChartLegend from '../components/ChartLegend.vue';
import FlowFrame from '../components/FlowFrame.vue';
import PanelCard from '../components/PanelCard.vue';
import ReportChart from '../components/ReportChart.vue';
import { useFlowHistory } from '../composables/useFlowHistory';
import { useProject } from '../composables/useProject';
import { useQuery } from '../composables/useQuery';
import { Palette } from '../utils/chart';
import { cumulative, DAY_S, quantile } from '../utils/flow/history';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { statusColors, statusTokens } from '../utils/workflow';

const RANGES = ['14', '30', '90', '365'] as const;

const t = useTranslation();
const ctx = useProject();
const { history, error } = useFlowHistory(ctx);
const q = useQuery();
const range = q.choice('range', RANGES, '30');

const statuses = computed(() => history.value?.statuses ?? []);
const days = computed(() => (history.value ? cumulative(history.value, Number(range.value)) : []));
const since = computed(() => (history.value?.recordedSince ? new Date(history.value.recordedSince * 1000) : undefined));
// the whole range cannot be shown yet
const short = computed(() => !!since.value && Date.now() / 1000 - since.value.getTime() / 1000 < Number(range.value) * DAY_S);
const tokens = computed(() => statusTokens(statuses.value));
const colors = computed(() => statusColors(statuses.value));
const legend = computed(() => statuses.value.map((s) => ({ label: s.name, color: tokens.value[s.id] })));

const rows = computed(() => {
  const h = history.value;
  const first = days.value[0];
  const last = days.value[days.value.length - 1];
  const now = Date.now() / 1000;

  if (!h || !last) {
    return [];
  }

  return h.statuses.map((s, i) => {
    // since when issues have the status is known for all of them, also from before recording
    const ages = h.issues.filter((x) => x.closed === null && x.status === i).map((x) => (now - (h.changes.get(x.number)?.slice(-1)[0].at ?? x.created)) / DAY_S);

    return {
      ...s, now: last.counts[i], change: last.counts[i] - first.counts[i], age: s.kind === 'done' ? null : quantile(ages, 0.5), old: s.kind === 'done' ? null : quantile(ages, 0.85)
    };
  });
});
// Where work piles up: the unfinished status, after work began, that grew most
const bottleneck = computed(() => {
  const worst = rows.value.filter((r) => r.kind === 'active' && r.change > 0).sort((a, b) => b.change - a.change)[0];

  return days.value.length > 2 ? worst : undefined;
});

const config = computed(() => (c: Palette): ChartConfiguration => {
  const list = days.value;
  // finished work is at the bottom, as it only grows
  const order = statuses.value.map((s, i) => ({ s, i })).reverse();
  const title = (its: { dataIndex: number }[]) => calendarDate(new Date(list[its[0].dataIndex].at * 1000), 'long');

  return {
    type: 'line',
    data: {
      labels:   list.map((d) => calendarDate(new Date(d.at * 1000), 'day')),
      datasets: order.map(({ s, i }, n) => ({
        label: s.name, data: list.map((d) => d.counts[i]), backgroundColor: c(tokens.value[s.id], 0.85), borderColor: c('body-bg'), borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, fill: n ? '-1' : 'origin', stack: 'all'
      })),
    },
    options: {
      scales: {
        x: {
          grid:  { display: false },
          ticks: {
            maxRotation: 0, autoSkip: true, autoSkipPadding: 16
          }
        },
        y: { stacked: true, beginAtZero: true }
      },
      plugins: { tooltip: { callbacks: { title }, itemSort: (a, b) => b.datasetIndex - a.datasetIndex } },
    },
  };
});
</script>

<template>
  <FlowFrame
    :ctx="ctx"
    :title="t('workbench.nav.flow')"
    :history="history"
    :error="error"
  >
    <ButtonGroup
      v-model:value="range"
      class="range"
      :options="RANGES.map((value) => ({ value, label: t('workbench.flowPage.days', { count: value }) }))"
      size="medium"
      data-testid="workbench-flow-range"
    />
    <Banner
      v-if="short"
      color="info"
      :label="t('workbench.flowPage.short', { date: since?.toLocaleDateString(undefined, { day: 'numeric', month: 'long', year: 'numeric' }) })"
    />
    <PanelCard :title="t('workbench.flowPage.chart')">
      <p
        v-if="days.length < 2"
        class="text-muted"
        data-testid="workbench-flow-early"
      >
        {{ t('workbench.flowPage.early') }}
      </p>
      <ChartLegend
        v-if="days.length > 1"
        :items="legend"
      />
      <ReportChart
        v-if="days.length > 1"
        :config="config"
        :label="t('workbench.flowPage.chart')"
        :height="380"
      />
    </PanelCard>
    <PanelCard :title="t('workbench.flowPage.piles')">
      <p v-if="bottleneck">
        <i class="icon icon-warning text-warning" />
        {{ t('workbench.flowPage.bottleneck', { status: bottleneck.name, count: bottleneck.change }) }}
      </p>
      <table data-testid="workbench-flow-table">
        <thead>
          <tr>
            <th scope="col">
              {{ t('workbench.mapping.status') }}
            </th>
            <th
              v-for="k in ['now', 'change', 'median', 'p85']"
              :key="k"
              scope="col"
              class="number"
            >
              {{ t(`workbench.flowPage.${ k }`) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in rows"
            :key="r.id"
          >
            <th scope="row">
              <i
                class="dot"
                :style="{ background: colors[r.id] }"
              />{{ r.name }}
            </th>
            <td class="number">
              {{ num(r.now) }}
            </td>
            <td class="number">
              {{ r.change > 0 ? '+' : '' }}{{ num(r.change) }}
            </td>
            <td class="number">
              {{ num(r.age) }}
            </td>
            <td class="number">
              {{ num(r.old) }}
            </td>
          </tr>
        </tbody>
      </table>
    </PanelCard>
  </FlowFrame>
</template>

<style lang="scss" scoped>
.range {
  align-self: flex-start;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th,
td {
  padding: 8px 12px;
  border-bottom: var(--border-width) solid var(--border);
  text-align: left;
}

thead th {
  font-weight: 400;
  color: var(--input-label);
}

.number {
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.dot {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-right: 6px;
  border-radius: 50%;
}
</style>
