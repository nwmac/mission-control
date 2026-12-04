<script setup lang="ts">
import { computed } from 'vue';
import type { ChartConfiguration, ChartDataset, Plugin, ScaleOptionsByType } from 'chart.js';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import Select from '@shell/components/form/Select.vue';
import { Checkbox } from '@components/Form/Checkbox';
import { RcButton } from '@components/RcButton';
import BarList from '../components/BarList.vue';
import ChartLegend from '../components/ChartLegend.vue';
import PanelCard from '../components/PanelCard.vue';
import ReportChart from '../components/ReportChart.vue';
import ReportPage from '../components/ReportPage.vue';
import ReportTable from '../components/ReportTable.vue';
import StatTile from '../components/StatTile.vue';
import { useHistory } from '../composables/useHistory';
import { useQuery } from '../composables/useQuery';
import { COLORS, cssColor, Palette } from '../utils/chart';
import { downloadCsv, issueSearchUrl, searchUrl } from '../utils/download';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import {
  dayToDate, isoDay, KINDS, num, round1
} from '../utils/reports/history';
import { Delivery, delivery, perWeek, withWork } from '../utils/reports/delivery';

const t = useTranslation();
const h = useHistory();
const q = useQuery();

const RANGES = ['6', '12', '20', 'all'] as const;
const mode = q.choice('by', ['milestone', 'window'] as const, 'milestone');
const range = q.choice('range', RANGES, '12');
const measure = q.choice('measure', ['total', 'week'] as const, 'total');
const patches = q.flag('patches');
const bots = q.flag('bots');
const unmerged = q.flag('unmerged');
const wanted = q.text('release');

const all = computed(() => (h.history.value ? delivery(h.history.value, {
  mode: mode.value, patches: patches.value, bots: bots.value, unmerged: unmerged.value
}, h.rules.value) : []));
const visible = computed(() => {
  const usable = withWork(all.value);

  return range.value === 'all' ? usable : usable.slice(-Number(range.value));
});
const selected = computed(() => visible.value.find((a) => a.m.key === wanted.value) ?? [...visible.value].reverse().find((a) => !a.m.inProgress) ?? visible.value[visible.value.length - 1]);
const previous = computed(() => all.value[all.value.findIndex((a) => a.m.key === selected.value?.m.key) - 1]);
const noMilestone = computed(() => visible.value.reduce((n, a) => n + a.noMilestone, 0));
const inWeeks = computed(() => measure.value === 'week');

function value(a: Delivery | undefined, k: 'issues' | 'prs' | 'bugs'): number | null {
  if (!a) {
    return null;
  }
  const n = k === 'bugs' ? a.kinds[0] : a[k];

  return inWeeks.value ? (a.weeks ? n / a.weeks : null) : n;
}

const tiles = computed(() => {
  const [a, p] = [selected.value, previous.value];

  if (!a) {
    return [];
  }
  const tile = (key: string, now: number | null, before: number | null, unit: string, upIsGood: boolean | null) => {
    const change = now === null || !before ? null : Math.round((now - before) / before * 100);

    return {
      key, value: num(now), unit, change, good: !change || upIsGood === null ? null : (change > 0) === upIsGood, note: before && now !== null ? t('workbench.delivery.before', { value: num(before) }) : t('workbench.delivery.noBefore')
    };
  };
  const per = inWeeks.value ? t('workbench.delivery.perWeek') : '';
  const days = t('workbench.delivery.days');

  return [
    tile('issues', value(a, 'issues'), value(p, 'issues'), per, true),
    tile('prs', value(a, 'prs'), value(p, 'prs'), per, true),
    tile('bugs', value(a, 'bugs'), value(p, 'bugs'), per, true),
    tile('contributors', a.contributors, p?.contributors ?? null, '', true),
    tile('merge', a.median, p?.median ?? null, days, false),
    tile('cycle', a.m.cycleDays, p?.m.cycleDays ?? null, days, null),
  ];
});

const subtitle = computed(() => {
  const m = selected.value?.m;

  if (!m) {
    return '';
  }
  if (m.inProgress) {
    return m.start === null ? '' : t('workbench.delivery.since', { date: calendarDate(dayToDate(m.start)), count: m.cycleDays });
  }

  return t('workbench.delivery.released', { date: calendarDate(dayToDate(m.end)) }) + (m.cycleDays === null ? '' : ` · ${ t('workbench.delivery.cycleOf', { count: m.cycleDays }) }`);
});

// ---- charts ----

type Scale = Partial<ScaleOptionsByType<'linear'>>;

function chart(c: Palette, datasets: ChartDataset<'bar' | 'line'>[], y: object, label: (i: { dataIndex: number; datasetIndex: number; raw: unknown; dataset: { label?: string } }) => string, extra: { footer?: (i: number) => string; stacked?: boolean } = {}): ChartConfiguration {
  const index = visible.value.findIndex((a) => a.m.key === selected.value?.m.key);
  const band: Plugin = {
    id: 'band',
    beforeDatasetsDraw({ ctx, chartArea: a, scales: { x } }) {
      const w = (x.right - x.left) / visible.value.length;

      ctx.save();
      ctx.fillStyle = c('primary', 0.1);
      ctx.fillRect(x.getPixelForValue(index) - w / 2, a.top, w, a.bottom - a.top);
      ctx.restore();
    },
  };

  return {
    type:    'bar',
    data:    { labels: visible.value.map((a) => a.m.key + (a.m.inProgress ? '*' : '')), datasets },
    options: {
      scales: {
        x: {
          grid: { display: false }, ticks: { maxRotation: 0 }, stacked: !!extra.stacked, offset: true
        },
        y: {
          beginAtZero: true, stacked: !!extra.stacked, ...y
        } as Scale
      },
      onClick: (e, _els, ch) => {
        const a = visible.value[Math.round(ch.scales.x.getValueForPixel(e.x ?? 0) ?? -1)];

        if (a) {
          wanted.value = a.m.key;
        }
      },
      onHover: (_e, _els, ch) => {
        ch.canvas.style.cursor = 'pointer';
      },
      plugins: {
        tooltip: {
          callbacks: {
            title: (i) => {
              const m = visible.value[i[0].dataIndex].m;

              return `${ m.key } · ${ m.inProgress ? t('workbench.delivery.inProgress') : calendarDate(dayToDate(m.end)) }`;
            },
            label,
            ...(extra.footer ? { footer: (i: { dataIndex: number }[]) => extra.footer?.(i[0].dataIndex) } : {}),
          }
        }
      },
    },
    plugins: [band],
  } as ChartConfiguration;
}

const fade = (c: Palette, token: string) => visible.value.map((a) => c(token, a.m.inProgress ? 0.4 : 1));
const bar = { maxBarThickness: 28, borderRadius: 3 };

const delivered = computed(() => (c: Palette) => chart(c, (['issues', 'prs'] as const).map((k) => ({
  ...bar, label: t(`workbench.delivery.${ k }`), data: visible.value.map((a) => (inWeeks.value ? perWeek(a, a[k]) : a[k])), backgroundColor: fade(c, COLORS[k])
})), { ticks: { precision: 0 } }, (i) => `${ i.dataset.label }: ${ num(i.raw as number) }${ inWeeks.value ? ` ${ t('workbench.delivery.perWeek') }` : '' }`));

const share = (a: Delivery, k: number) => {
  const total = a.kinds.reduce((s, n) => s + n, 0);

  return total ? round1(a.kinds[k] / total * 100) : null;
};

const mix = computed(() => (c: Palette) => chart(c, KINDS.map((name, k) => ({
  ...bar, borderRadius: 0, borderColor: c('body-bg'), borderWidth: { top: 1 }, label: t(`workbench.delivery.kinds.${ name }`), data: visible.value.map((a) => share(a, k)), backgroundColor: fade(c, COLORS.kinds[k])
})), { max: 100, ticks: { callback: (v: number) => `${ v }%`, stepSize: 25 } }, (i) => `${ i.dataset.label }: ${ num(i.raw as number) }% (${ num(visible.value[i.dataIndex].kinds[i.datasetIndex]) })`, { stacked: true }));

const merge = computed(() => (c: Palette) => chart(c, [
  {
    type: 'line', label: t('workbench.delivery.median'), data: visible.value.map((a) => (a.median === null ? null : round1(a.median))), borderColor: c('primary'), backgroundColor: c('primary'), borderWidth: 2, pointRadius: 4
  },
  {
    type: 'line', label: t('workbench.delivery.p75'), data: visible.value.map((a) => (a.p75 === null ? null : round1(a.p75))), borderWidth: 0, pointRadius: 0, fill: '+1', backgroundColor: c('primary', 0.15), borderColor: c('primary', 0.15)
  },
  {
    type: 'line', label: t('workbench.delivery.p25'), data: visible.value.map((a) => (a.p25 === null ? null : round1(a.p25))), borderWidth: 0, pointRadius: 0, borderColor: c('primary', 0.15), backgroundColor: c('primary', 0.15)
  },
], {}, (i) => `${ i.dataset.label }: ${ num(i.raw as number) } ${ t('workbench.delivery.days') }`));

const net = computed(() => (c: Palette) => chart(c, [{
  ...bar, label: t('workbench.delivery.backlog'), data: visible.value.map((a) => (a.m.start === null ? null : a.net)), backgroundColor: visible.value.map((a) => c(a.net > 0 ? COLORS.grew : COLORS.shrank, a.m.inProgress ? 0.4 : 1))
}], {}, (i) => `${ i.dataset.label }: ${ Number(i.raw) > 0 ? '+' : '' }${ num(i.raw as number) }`, {
  footer: (i) => {
    const a = visible.value[i];

    return a.m.start === null ? t('workbench.delivery.noBefore') : t('workbench.delivery.openedClosed', { opened: num(a.opened), closed: num(a.closedAll) });
  }
}));

const contributors = computed(() => (c: Palette) => chart(c, [{
  ...bar, label: t('workbench.delivery.contributors'), data: visible.value.map((a) => a.contributors), backgroundColor: fade(c, COLORS.prs)
}], { ticks: { precision: 0 } }, (i) => `${ i.dataset.label }: ${ num(i.raw as number) }`));

// ---- table ----

const COLUMNS: [string, (a: Delivery) => string | number | null][] = [
  ['release', (a) => a.m.key],
  ['releasedOn', (a) => (a.m.date === null ? null : isoDay(a.m.date))],
  ['cycle', (a) => a.m.cycleDays],
  ['issues', (a) => a.issues],
  ['prs', (a) => a.prs],
  ['issuesPerWeek', (a) => perWeek(a, a.issues)],
  ['prsPerWeek', (a) => perWeek(a, a.prs)],
  ...KINDS.map((k, i): [string, (a: Delivery) => number] => [`kinds.${ k }`, (a) => a.kinds[i]]),
  ['contributors', (a) => a.contributors],
  ['merge', (a) => (a.median === null ? null : round1(a.median))],
  ['opened', (a) => (a.m.start === null ? null : a.opened)],
  ['backlog', (a) => (a.m.start === null ? null : a.net)],
];
const getters = Object.fromEntries(COLUMNS);
const columns = computed(() => COLUMNS.map(([key], i) => ({
  key, label: t(`workbench.delivery.${ key }`), left: i === 0
})));
const rows = computed(() => [...visible.value].reverse());

function cell(a: Delivery, key: string): string {
  const v = getters[key](a);

  if (key === 'release' && a.m.inProgress) {
    return `${ v } (${ t('workbench.delivery.inProgress') })`;
  }

  return typeof v === 'number' ? (key === 'backlog' && v > 0 ? '+' : '') + num(v) : v ?? '—';
}

const csv = () => downloadCsv(`${ h.ctx.project.value?.id }-delivery-${ mode.value }.csv`, [columns.value.map((c) => c.label), ...visible.value.map((a) => COLUMNS.map(([, get]) => get(a)))]);

const links = computed(() => {
  const p = h.ctx.project.value;
  const m = selected.value?.m;

  if (!p || !m) {
    return [];
  }
  const link = (key: string, query: string) => ({ key, url: query.startsWith('is:issue') ? issueSearchUrl(p, query) : searchUrl(p.owner, p.repo, query) });

  if (mode.value === 'milestone') {
    return [link('linkIssues', `is:issue is:closed milestone:v${ m.key }.0`), link('linkPrs', `is:pr is:merged milestone:v${ m.key }.0`)];
  }
  if (m.start === null) {
    return [];
  }
  const span = `${ isoDay(m.start + 1) }..${ isoDay(m.end) }`;

  return [link('linkIssues', `is:issue is:closed closed:${ span }`), link('linkPrs', `is:pr is:merged base:${ h.history.value?.defaultBranch } merged:${ span }`)];
});
</script>

<template>
  <ReportPage
    :h="h"
    :title="t('workbench.nav.delivery')"
    :labels="true"
  >
    <template #controls>
      <ButtonGroup
        v-model:value="mode"
        :options="['milestone', 'window'].map((value) => ({ value, label: t(`workbench.reports.by.${ value }`) }))"
        size="medium"
        data-testid="workbench-by"
      />
      <ButtonGroup
        v-model:value="measure"
        :options="['total', 'week'].map((value) => ({ value, label: t(`workbench.delivery.measures.${ value }`) }))"
        size="medium"
      />
      <Select
        v-model:value="range"
        class="range"
        :options="RANGES.map((value) => ({ value, label: t(`workbench.delivery.ranges.${ value }`) }))"
        :searchable="false"
        :clearable="false"
      />
      <Checkbox
        v-if="mode === 'milestone'"
        v-model:value="patches"
        :label="t('workbench.delivery.patches')"
      />
      <Checkbox
        v-model:value="bots"
        :label="t('workbench.reports.bots')"
      />
      <Checkbox
        v-model:value="unmerged"
        :label="t('workbench.reports.unmerged')"
      />
    </template>

    <p class="text-muted explain">
      {{ mode === 'window' ? t('workbench.delivery.explainWindow', { branch: h.history.value?.defaultBranch }) : t(patches ? 'workbench.delivery.explainPatches' : 'workbench.delivery.explainMilestone') }}
      {{ mode === 'milestone' && noMilestone ? t('workbench.delivery.noMilestone', { count: noMilestone }) : '' }}
    </p>

    <p
      v-if="!selected"
      class="text-muted"
    >
      {{ t('workbench.delivery.none') }}
    </p>
    <template v-else>
      <section>
        <div class="heading">
          <h2>{{ t('workbench.delivery.heading', { name: selected.m.key }) }}</h2>
          <span class="text-muted">{{ subtitle }}</span>
        </div>
        <div class="tiles">
          <StatTile
            v-for="x in tiles"
            :key="x.key"
            :label="t(`workbench.delivery.${ x.key }`)"
            :value="x.value"
            :unit="x.unit"
            :change="x.change"
            :good="x.good"
            :note="x.note"
          />
        </div>
      </section>

      <PanelCard :title="t('workbench.delivery.delivered')">
        <template #extra>
          <span class="text-muted text-small">{{ t('workbench.delivery.click') }}</span>
        </template>
        <ChartLegend :items="[{ label: t('workbench.delivery.issues'), color: COLORS.issues }, { label: t('workbench.delivery.prs'), color: COLORS.prs }]" />
        <ReportChart
          :config="delivered"
          :label="t('workbench.delivery.delivered')"
          :height="320"
        />
      </PanelCard>

      <div class="grid">
        <PanelCard :title="t('workbench.delivery.mix')">
          <ChartLegend :items="KINDS.map((k, i) => ({ label: t(`workbench.delivery.kinds.${ k }`), color: COLORS.kinds[i] }))" />
          <ReportChart
            :config="mix"
            :label="t('workbench.delivery.mix')"
          />
        </PanelCard>
        <PanelCard :title="t('workbench.delivery.mergeTitle')">
          <ChartLegend :items="[{ label: t('workbench.delivery.median'), color: 'primary', line: true }, { label: t('workbench.delivery.middle'), color: 'primary-banner-bg' }]" />
          <ReportChart
            :config="merge"
            :label="t('workbench.delivery.mergeTitle')"
          />
        </PanelCard>
        <PanelCard :title="t('workbench.delivery.netTitle')">
          <ChartLegend :items="[{ label: t('workbench.delivery.grew'), color: COLORS.grew }, { label: t('workbench.delivery.shrank'), color: COLORS.shrank }]" />
          <ReportChart
            :config="net"
            :label="t('workbench.delivery.netTitle')"
          />
          <p class="text-muted text-small">
            {{ t('workbench.delivery.netHelp') }}
          </p>
        </PanelCard>
        <PanelCard :title="t('workbench.delivery.contributors')">
          <ChartLegend :items="[{ label: t('workbench.delivery.contributorsHelp'), color: COLORS.prs }]" />
          <ReportChart
            :config="contributors"
            :label="t('workbench.delivery.contributors')"
          />
        </PanelCard>
        <PanelCard :title="t('workbench.delivery.areas', { name: selected.m.key })">
          <BarList
            :rows="selected.areas.slice(0, 10)"
            :color="cssColor(COLORS.issues)"
            :empty="t('workbench.delivery.nothing')"
          />
        </PanelCard>
        <PanelCard :title="t('workbench.delivery.authors', { name: selected.m.key })">
          <BarList
            :rows="selected.authors.slice(0, 10)"
            :color="cssColor(COLORS.prs)"
            :empty="t('workbench.delivery.nothing')"
          />
        </PanelCard>
      </div>
      <p class="links">
        <a
          v-for="l in links"
          :key="l.key"
          :href="l.url"
          target="_blank"
          rel="noopener noreferrer"
        >{{ t(`workbench.delivery.${ l.key }`, { name: selected.m.key }) }}&nbsp;<i class="icon icon-external-link" /></a>
      </p>

      <PanelCard
        :title="t('workbench.delivery.all')"
        :count="rows.length"
      >
        <template #extra>
          <RcButton
            variant="secondary"
            size="small"
            data-testid="workbench-delivery-csv"
            @click="csv"
          >
            {{ t('workbench.reports.csv') }}
          </RcButton>
        </template>
        <ReportTable
          :columns="columns"
          :rows="rows"
          :row-key="(a) => a.m.key"
          :selectable="true"
          :selected="selected.m.key"
          @select="(k) => wanted = k"
        >
          <template #cell="{ row, column }">
            <span :class="column.key === 'backlog' && row.m.start !== null ? (row.net > 0 ? 'grew' : 'shrank') : ''">{{ cell(row, column.key) }}</span>
          </template>
        </ReportTable>
      </PanelCard>
    </template>
  </ReportPage>
</template>

<style lang="scss" scoped>
.grew {
  color: rgb(var(--sizzle-1));
}

.shrank {
  color: rgb(var(--sizzle-5));
}

.range {
  width: 180px;
}

.explain {
  max-width: 900px;
  margin: 0;
}

.heading {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-bottom: 12px;

  h2 {
    margin: 0;
  }
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(400px, 1fr));
  gap: 24px;

  p {
    margin: 8px 0 0;
  }
}

.links {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 24px;
  margin: 0;
}
</style>
