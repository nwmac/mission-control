<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { ChartConfiguration } from 'chart.js';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import { Checkbox } from '@components/Form/Checkbox';
import { RcButton } from '@components/RcButton';
import ChartLegend from '../components/ChartLegend.vue';
import LabelFilter from '../components/LabelFilter.vue';
import PanelCard from '../components/PanelCard.vue';
import ReportChart from '../components/ReportChart.vue';
import ReportPage from '../components/ReportPage.vue';
import ReportTable from '../components/ReportTable.vue';
import StatTile from '../components/StatTile.vue';
import { useHistory } from '../composables/useHistory';
import { useQuery } from '../composables/useQuery';
import { COLORS, Palette } from '../utils/chart';
import { downloadCsv, issueSearchUrl } from '../utils/download';
import { useTranslation } from '../utils/i18n';
import { isoDay, num } from '../utils/reports/history';
import { people, Person } from '../utils/reports/people';
import { monthsBefore } from '../utils/reports/trends';

const t = useTranslation();
const h = useHistory();
const q = useQuery();

const PERIODS = ['1', '3', '6', '12', '18', '24', 'all'] as const;
const PRESETS = ['top15', 'all', 'underHalf', 'hasOpen', 'none'] as const;
const period = q.choice('period', PERIODS, '12');
const label = q.text('label');
const bots = q.flag('bots');
const search = ref('');
const sort = ref<{ key: string; desc: boolean }>({ key: 'opened', desc: true });
const PARTS = ['closedBySelf', 'closedByOthers', 'open'] as const;
const PART_COLORS = {
  closedBySelf: COLORS.closedBySelf, closedByOthers: COLORS.closedByOthers, open: COLORS.stillOpen
};

const issues = computed(() => (h.history.value?.items ?? []).filter((i) => !i.isPr && (bots.value || !i.bot)));
const from = computed(() => (period.value === 'all' ? 0 : monthsBefore(h.history.value?.today ?? 0, Number(period.value))));
const everyone = computed(() => people(label.value ? issues.value.filter((i) => i.labels.includes(label.value)) : issues.value, from.value));

// Who is in the chart: a preset, until someone is ticked or unticked by hand
const preset = ref<typeof PRESETS[number] | 'custom'>('top15');
const picked = ref<Set<string>>(new Set());

const included = computed(() => {
  switch (preset.value) {
  case 'top15': return new Set(everyone.value.slice(0, 15).map((p) => p.login));
  case 'all': return new Set(everyone.value.map((p) => p.login));
  case 'underHalf': return new Set(everyone.value.filter((p) => p.underHalf).map((p) => p.login));
  case 'hasOpen': return new Set(everyone.value.filter((p) => p.open).map((p) => p.login));
  case 'none': return new Set<string>();
  default: return picked.value;
  }
});

watch(() => h.ctx.project.value?.id, () => {
  preset.value = 'top15';
});

function toggle(login: string) {
  const next = new Set(included.value);

  if (!next.delete(login)) {
    next.add(login);
  }
  picked.value = next;
  preset.value = 'custom';
}

const rows = computed(() => {
  const { key, desc } = sort.value;
  const s = search.value.trim().toLowerCase();

  return everyone.value.filter((p) => !s || p.login.toLowerCase().includes(s)).sort((a, b) => {
    const [x, y] = [a[key as keyof Person], b[key as keyof Person]];
    const n = typeof x === 'string' ? x.localeCompare(y as string) : Number(x) - Number(y);

    return (desc ? -n : n) || b.opened - a.opened || a.login.localeCompare(b.login);
  });
});

const charted = computed(() => rows.value.filter((p) => included.value.has(p.login)));
const sum = (k: 'opened' | typeof PARTS[number]) => charted.value.reduce((n, p) => n + p[k], 0);

const tiles = computed(() => [
  ['people', num(charted.value.length)], ['opened', num(sum('opened'))], ['closedBySelf', num(sum('closedBySelf'))], ['closedByOthers', num(sum('closedByOthers'))], ['open', num(sum('open'))],
  ['underHalf', num(charted.value.filter((p) => p.underHalf).length)],
]);

const percent = (n: number) => `${ Math.round(n * 100) }%`;

const columns = computed(() => [
  {
    key: 'pick', label: t('workbench.people.chart'), sortable: false
  },
  {
    key: 'login', label: t('workbench.people.person'), left: true
  },
  ...['opened', 'closedBySelf', 'closedByOthers', 'open', 'openRate', 'selfRate'].map((key) => ({ key, label: t(`workbench.people.${ key }`) })),
]);

function github(p: Person, state: 'open' | 'closed') {
  const project = h.ctx.project.value;

  return !project ? '' : issueSearchUrl(project, `is:issue is:${ state } author:${ p.login } created:>=${ isoDay(from.value) }${ label.value ? ` label:"${ label.value }"` : '' }`);
}

const config = computed(() => (c: Palette): ChartConfiguration => ({
  type: 'bar',
  data: {
    labels:   charted.value.map((p) => p.login),
    datasets: PARTS.map((k) => ({
      label: t(`workbench.people.${ k }`), data: charted.value.map((p) => p[k]), backgroundColor: c(PART_COLORS[k]), borderColor: c('body-bg'), borderWidth: { top: 1 }, stack: 'x', maxBarThickness: 40
    })),
  },
  options: {
    scales: {
      x: {
        stacked: true, grid: { display: false }, ticks: { maxRotation: 60 }
      },
      y: {
        stacked: true, beginAtZero: true, ticks: { precision: 0 }
      }
    },
    onClick(_e, els) {
      const p = charted.value[els[0]?.index];

      if (p) {
        window.open(github(p, 'open'), '_blank', 'noopener');
      }
    },
    plugins: { tooltip: { callbacks: { footer: (its) => t('workbench.people.footer', { opened: charted.value[its[0].dataIndex].opened, percent: percent(charted.value[its[0].dataIndex].selfRate) }) } } },
  },
}));

function csv() {
  downloadCsv(`${ h.ctx.project.value?.id }-people.csv`, [
    ['login', 'opened', ...PARTS, 'openRate', 'selfRate'].map((k) => t(`workbench.people.${ k === 'login' ? 'person' : k }`)),
    ...rows.value.map((p) => [p.login, p.opened, p.closedBySelf, p.closedByOthers, p.open, percent(p.openRate), percent(p.selfRate)]),
  ]);
}
</script>

<template>
  <ReportPage
    :h="h"
    :title="t('workbench.nav.people')"
  >
    <template #controls>
      <ButtonGroup
        v-model:value="period"
        :options="PERIODS.map((value) => ({ value, label: t(`workbench.people.periods.${ value }`) }))"
        size="medium"
        data-testid="workbench-period"
      />
      <LabelFilter
        v-model:value="label"
        :items="issues"
      />
      <Checkbox
        v-model:value="bots"
        :label="t('workbench.people.bots')"
      />
    </template>

    <div class="tiles">
      <StatTile
        v-for="[k, v] in tiles"
        :key="k"
        :label="t(`workbench.people.${ k }`)"
        :value="v"
      />
    </div>

    <PanelCard :title="t('workbench.people.title')">
      <template #extra>
        <ButtonGroup
          v-model:value="preset"
          :options="PRESETS.map((value) => ({ value, label: t(`workbench.people.presets.${ value }`) }))"
          size="small"
          data-testid="workbench-preset"
        />
      </template>
      <ChartLegend :items="PARTS.map((k) => ({ label: t(`workbench.people.${ k }`), color: PART_COLORS[k] }))" />
      <ReportChart
        :config="config"
        :label="t('workbench.people.title')"
        :height="340"
      />
      <p class="text-muted text-small">
        {{ t('workbench.people.help') }}
      </p>
    </PanelCard>

    <PanelCard
      :title="t('workbench.people.table')"
      :count="rows.length"
    >
      <template #extra>
        <div class="table-actions">
          <input
            v-model="search"
            type="search"
            class="input-sm"
            :placeholder="t('workbench.people.search')"
            :aria-label="t('workbench.people.search')"
            data-testid="workbench-people-search"
          >
          <RcButton
            variant="secondary"
            size="small"
            @click="csv"
          >
            {{ t('workbench.reports.csv') }}
          </RcButton>
        </div>
      </template>
      <ReportTable
        v-model:sort="sort"
        :columns="columns"
        :rows="rows"
        :row-key="(p) => p.login"
      >
        <template #cell="{ row: p, column: c }">
          <Checkbox
            v-if="c.key === 'pick'"
            :value="included.has(p.login)"
            :aria-label="t('workbench.people.include', { name: p.login })"
            @update:value="toggle(p.login)"
          />
          <a
            v-else-if="c.key === 'login'"
            :href="`https://github.com/${ encodeURIComponent(p.login) }`"
            target="_blank"
            rel="noopener noreferrer"
          >{{ p.login }}</a>
          <template v-else-if="c.key === 'openRate'">
            {{ percent(p.openRate) }}
          </template>
          <span
            v-else-if="c.key === 'selfRate'"
            :class="{ 'under-half': p.underHalf }"
          >{{ percent(p.selfRate) }}</span>
          <a
            v-else-if="c.key === 'open' && p.open"
            :href="github(p, 'open')"
            target="_blank"
            rel="noopener noreferrer"
          >{{ num(p.open) }}</a>
          <template v-else>
            {{ num(p[c.key]) }}
          </template>
        </template>
      </ReportTable>
    </PanelCard>
  </ReportPage>
</template>

<style lang="scss" scoped>
.under-half {
  color: rgb(var(--sizzle-1));
  font-weight: 700;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}

.table-actions {
  display: flex;
  align-items: center;
  gap: 8px;

  input {
    width: 180px;
  }
}

p {
  margin: 8px 0 0;
}
</style>
