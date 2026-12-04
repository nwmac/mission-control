<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import type { ChartConfiguration, Plugin } from 'chart.js';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import Select from '@shell/components/form/Select.vue';
import { Checkbox } from '@components/Form/Checkbox';
import { RcButton } from '@components/RcButton';
import ChartLegend from '../components/ChartLegend.vue';
import CompareBars from '../components/CompareBars.vue';
import LabelFilter from '../components/LabelFilter.vue';
import PanelCard from '../components/PanelCard.vue';
import ReportChart from '../components/ReportChart.vue';
import ReportPage from '../components/ReportPage.vue';
import ReportTable from '../components/ReportTable.vue';
import StatTile from '../components/StatTile.vue';
import { useHistory } from '../composables/useHistory';
import { useQuery } from '../composables/useQuery';
import { COLORS, cssColor, Palette } from '../utils/chart';
import { downloadCsv, issueRepo } from '../utils/download';
import { calendarDate } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import {
  areaChanges, burnUp, collect, comparable, count, Counted, lastDayShown, Metric, metrics, overlap, weekly
} from '../utils/reports/compare';
import { Minor } from '../utils/reports/cycles';
import { dayToDate, isoDay, num, round1 } from '../utils/reports/history';

const t = useTranslation();
const h = useHistory();
const q = useQuery();

const wantB = q.text('b');
const wantA = q.text('a');
const mode = q.choice('by', ['milestone', 'window'] as const, 'milestone');
const bots = q.flag('bots');
const unmerged = q.flag('unmerged');
const wantMetric = q.text('metric');

const releases = computed(() => (h.history.value ? comparable(h.history.value) : []));
const b = computed<Minor | undefined>(() => releases.value.find((m) => m.key === wantB.value) ?? releases.value[releases.value.length - 1]);
const a = computed<Minor | undefined>(() => releases.value.find((m) => m.key === wantA.value) ?? releases.value[releases.value.findIndex((m) => m.key === b.value?.key) - 1] ?? releases.value[0]);
const ready = computed(() => releases.value.length > 1 && !!a.value && !!b.value);

const opts = computed(() => ({
  mode: mode.value, bots: bots.value, unmerged: unmerged.value
}));
const take = (m?: Minor, o = opts.value) => (h.history.value && m ? collect(h.history.value, m, o) : []);
const listB = computed(() => take(b.value));
const listA = computed(() => take(a.value));
const maxDay = computed(() => lastDayShown(a.value as Minor, b.value as Minor));
const all = computed(() => metrics(h.rules.value));
const metric = computed<Metric>(() => all.value.find((m) => m.id === wantMetric.value) ?? all.value[0]);
const metricName = (m: Metric) => (m.label ? t('workbench.compare.labelled', { name: m.label }) : t(`workbench.compare.${ m.id === 'prs' && unmerged.value ? 'prsClosed' : m.id }`));
const name = (m?: Minor) => (m ? m.key + (m.inProgress ? ` (${ t('workbench.delivery.inProgress') })` : '') : '');

const releaseOptions = computed(() => [...releases.value].reverse().map((m) => ({ value: m.key, label: name(m) })));
const legend = computed(() => [{ label: name(b.value), color: COLORS.current }, { label: name(a.value), color: COLORS.previous }]);

const describe = (m: Minor) => (m.inProgress ? t('workbench.compare.progress', { name: m.key, day: m.cycleDays }) : t('workbench.compare.shipped', {
  name: m.key, date: calendarDate(dayToDate(m.end)), count: m.cycleDays
}));

const explain = computed(() => {
  if (!a.value || !b.value) {
    return '';
  }
  const parts = [mode.value === 'milestone' ? t('workbench.compare.explainMilestone', { b: b.value.key, a: a.value.key }) : t('workbench.compare.explainWindow', { branch: h.history.value?.defaultBranch })];

  if (b.value.inProgress) {
    parts.push(t('workbench.compare.samePoint', {
      b: b.value.key, a: a.value.key, day: b.value.cycleDays
    }));
  }
  if (!bots.value) {
    // Say how much is hidden, so totals can be reconciled with a GitHub search
    const hidden = (m?: Minor) => take(m, { ...opts.value, bots: true }).filter((x) => x.it.isPr && x.it.bot).length;
    const [nb, na] = [hidden(b.value), hidden(a.value)];

    if (nb || na) {
      parts.push(t('workbench.compare.botsHidden', {
        nb, na, b: b.value.key, a: a.value.key
      }));
    }
  }

  return parts.join(' ');
});

const tiles = computed(() => all.value.map((m) => {
  const [mb, ma] = [b.value as Minor, a.value as Minor];
  const now = count(listB.value, m.test);
  const final = count(listA.value, m.test);
  const then = mb.inProgress ? count(listA.value, m.test, mb.cycleDays as number) : final;
  const change = then ? Math.round((now - then) / then * 100) : null;

  return {
    m,
    value: num(now),
    change,
    good:  change ? change > 0 : null,
    note:  mb.inProgress ? t('workbench.compare.byDay', {
      value: num(then), name: ma.key, day: mb.cycleDays
    }) : t('workbench.compare.vs', { value: num(then), name: ma.key }),
    note2: mb.inProgress ? t('workbench.compare.finished', { value: num(final), name: ma.key }) : t('workbench.compare.weekly', { b: num(round1(now / (mb.cycleDays as number) * 7)), a: num(round1(final / (ma.cycleDays as number) * 7)) }),
  };
}));

const callout = computed(() => {
  const [mb, ma] = [b.value as Minor, a.value as Minor];
  const { test } = metric.value;

  if (!mb.inProgress) {
    return t('workbench.compare.byRelease', {
      b: mb.key, nb: num(count(listB.value, test, mb.cycleDays as number)), db: mb.cycleDays, a: ma.key, na: num(count(listA.value, test, ma.cycleDays as number)), da: ma.cycleDays
    });
  }
  const now = count(listB.value, test);
  const then = count(listA.value, test, mb.cycleDays as number);
  const text = t('workbench.compare.onDay', {
    day: mb.cycleDays, b: mb.key, nb: num(now), a: ma.key, na: num(then), diff: `${ now >= then ? '+' : '' }${ num(now - then) }`
  });

  return then ? `${ text } ${ t('workbench.compare.projected', { b: mb.key, value: num(Math.round(now / then * count(listA.value, test))) }) }` : text;
});
const late = computed(() => [...listA.value, ...listB.value].filter((x) => metric.value.test(x.it) && x.day > maxDay.value).length);

// ---- charts ----

const markers = (c: Palette, list: { at: number; text: string; color: string; row: number }[]): Plugin => ({
  id: 'markers',
  afterDatasetsDraw({ ctx, chartArea: area, scales: { x } }) {
    ctx.save();
    ctx.font = '11px Lato, sans-serif';
    ctx.textBaseline = 'top';
    const labels: (() => void)[] = [];

    list.forEach((m) => {
      const px = x.getPixelForValue(m.at);
      const w = ctx.measureText(m.text).width;

      ctx.strokeStyle = c(m.color);
      ctx.setLineDash([4, 4]);
      ctx.beginPath();
      ctx.moveTo(px, area.top - 30 + m.row * 14);
      ctx.lineTo(px, area.bottom);
      ctx.stroke();
      const tx = px + 4 + w > area.right ? px - 4 - w : px + 4;

      labels.push(() => {
        ctx.fillStyle = c('input-label');
        ctx.fillText(m.text, tx, area.top - 30 + m.row * 14);
      });
    });
    labels.forEach((draw) => draw()); // over the lines
    ctx.restore();
  },
});

const ends = (divide: number) => [b.value as Minor, a.value as Minor].map((m, row) => ({
  at: Math.floor((m.cycleDays as number) / divide), text: t(m.inProgress ? 'workbench.compare.today' : 'workbench.compare.releasedMark', { name: m.key }), color: row ? COLORS.previous : COLORS.current, row
}));

const burn = computed(() => (c: Palette): ChartConfiguration => {
  const sides = [[b.value as Minor, listB.value, COLORS.current], [a.value as Minor, listA.value, COLORS.previous]] as [Minor, Counted[], string][];

  return {
    type: 'line',
    data: {
      labels:   Array.from({ length: maxDay.value + 1 }, (_, d) => d),
      datasets: sides.map(([m, list, color]) => ({
        label: m.key, data: burnUp(list, m, metric.value, maxDay.value), borderColor: c(color), backgroundColor: c(color), borderWidth: 2, pointRadius: 0, pointHoverRadius: 4
      })),
    },
    options: {
      layout: { padding: { top: 32 } },
      scales: {
        x: {
          grid:  { display: false },
          title: {
            display: true, text: t('workbench.compare.dayOfCycle'), color: c('input-label')
          },
          ticks: {
            maxRotation: 0, autoSkip: false, callback: (v) => (Number(v) % 14 === 0 ? v : null)
          }
        },
        y: { beginAtZero: true, ticks: { precision: 0 } }
      },
      plugins: {
        tooltip: {
          filter:    (i) => i.raw !== null,
          callbacks: {
            title: (i) => t('workbench.compare.day', { day: i[0]?.dataIndex }),
            label: (i) => `${ i.dataset.label }: ${ num(i.raw as number) } (${ calendarDate(dayToDate((sides[i.datasetIndex][0].start as number) + i.dataIndex)) })`,
          }
        }
      },
    },
    plugins: [markers(c, ends(1))],
  };
});

const week = computed(() => (c: Palette): ChartConfiguration => ({
  type: 'bar',
  data: {
    labels:   Array.from({ length: Math.floor(maxDay.value / 7) + 1 }, (_, i) => t('workbench.compare.weekShort', { week: i + 1 })),
    datasets: ([[b.value, listB.value, COLORS.current], [a.value, listA.value, COLORS.previous]] as [Minor, Counted[], string][]).map(([m, list, color]) => ({
      label: m.key, data: weekly(list, m, metric.value, maxDay.value), backgroundColor: c(color), maxBarThickness: 24, borderRadius: 3
    })),
  },
  options: {
    layout:  { padding: { top: 32 } },
    scales:  { x: { grid: { display: false }, ticks: { maxRotation: 0 } }, y: { beginAtZero: true, ticks: { precision: 0 } } },
    onClick: (e, _els, ch) => {
      const i = Math.round(ch.scales.x.getValueForPixel(e.x ?? 0) ?? -1);

      if (i >= 0 && i * 7 <= maxDay.value) {
        list({
          week: i, type: metric.value.id === 'prs' ? 'pr' : 'issue', label: metric.value.label
        });
      }
    },
    onHover: (_e, _els, ch) => {
      ch.canvas.style.cursor = 'pointer';
    },
    plugins: {
      tooltip: {
        filter:    (i) => i.raw !== null,
        callbacks: {
          title: (i) => t('workbench.compare.weekDays', {
            week: i[0]?.dataIndex + 1, from: i[0]?.dataIndex * 7, to: i[0]?.dataIndex * 7 + 6
          })
        }
      }
    },
  },
  plugins: [markers(c, ends(7))],
}));

// ---- labels ----

const extra = ref<string[]>([]);
const issuesOf = (l: Counted[]) => l.filter((x) => !x.it.isPr);
const labelRows = computed(() => {
  const [ib, ia] = [issuesOf(listB.value), issuesOf(listA.value)];
  const n = (l: Counted[], label: string) => count(l, (it) => it.labels.includes(label));
  const share = (v: number, total: number) => (total ? `${ Math.round(v / total * 100) }%` : '');

  return [...new Set([...h.rules.value.trackedLabels, ...extra.value])].map((label) => {
    const [vb, va] = [n(ib, label), n(ia, label)];

    return {
      name: label, b: vb, a: va, noteB: share(vb, ib.length), noteA: share(va, ia.length), removable: extra.value.includes(label)
    };
  });
});
const areas = computed(() => areaChanges(listB.value, listA.value, h.rules.value));

const wantOverlap = q.text('overlap');
const kinds = computed(() => [h.rules.value.bugLabels[0], h.rules.value.featureLabels[0]]);
const overlapLabel = computed(() => wantOverlap.value || [...h.rules.value.trackedLabels].reverse().find((l) => !kinds.value.includes(l)) || '');
const overlaps = computed(() => ([[b.value, listB.value], [a.value, listA.value]] as [Minor, Counted[]][]).map(([m, l]) => ({ m, rows: overlap(l, overlapLabel.value, kinds.value) })));
const overlapName = (k: string) => (k === '*' ? t('workbench.compare.allIssues') : k || t('workbench.compare.otherKind'));

// ---- items ----

const items = ref({
  side: 'b', type: 'all', label: '', week: null as number | null, search: ''
});
const itemsPanel = ref<HTMLElement | null>(null);

async function list(filter: Partial<typeof items.value>) {
  items.value = {
    ...items.value, side: 'b', week: null, ...filter
  };
  await nextTick();
  itemsPanel.value?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

watch(() => [h.ctx.project.value?.id, a.value?.key, b.value?.key].join(), () => {
  items.value = { ...items.value, week: null };
});

const itemRows = computed(() => {
  const f = items.value;
  const s = f.search.trim().toLowerCase().replace(/^#/, '');
  const sides = ([['b', b.value, listB.value], ['a', a.value, listA.value]] as ['a' | 'b', Minor, Counted[]][]).filter(([side]) => f.side === 'both' || f.side === side);

  return sides.flatMap(([side, m, l]) => l.map((x) => ({
    side, m, ...x
  })))
    .filter(({ it, day }) => (f.type === 'all' || it.isPr === (f.type === 'pr')) &&
      (!f.label || it.labels.includes(f.label)) &&
      (f.week === null || Math.floor(day / 7) === f.week) &&
      (!s || String(it.number).startsWith(s) || it.title.toLowerCase().includes(s)))
    .sort((x, y) => (y.it.closed as number) - (x.it.closed as number) || y.it.number - x.it.number);
});
const bothLists = computed(() => [...listB.value, ...listA.value].map((x) => x.it));
const columns = computed(() => ['release', 'number', 'title', 'type', 'labels', 'closed', 'cycleDay'].map((key) => ({
  key, label: t(`workbench.compare.columns.${ key }`), left: ['release', 'title', 'type', 'labels'].includes(key)
})));
const url = (it: Counted['it']) => {
  const p = h.ctx.project.value;

  return p ? (it.isPr ? `${ p.github.htmlUrl }/pull/${ it.number }` : `${ issueRepo(p).url }/issues/${ it.number }`) : '';
};

const csv = () => downloadCsv(`${ h.ctx.project.value?.id }-${ b.value?.key }-vs-${ a.value?.key }.csv`, [
  [...columns.value.map((c) => c.label), 'URL'],
  ...itemRows.value.map(({ m, it, day }) => [m.key, it.number, it.title, it.isPr ? 'PR' : 'Issue', it.labels.join('; '), isoDay(it.closed as number), day, url(it)]),
]);
</script>

<template>
  <ReportPage
    :h="h"
    :title="t('workbench.nav.compare')"
    :labels="true"
  >
    <template #controls>
      <template v-if="ready">
        <Select
          class="release"
          :value="b?.key"
          :options="releaseOptions"
          :searchable="false"
          :clearable="false"
          data-testid="workbench-compare-b"
          @update:value="wantB = $event"
        />
        <span class="text-muted">{{ t('workbench.compare.with') }}</span>
        <Select
          class="release"
          :value="a?.key"
          :options="releaseOptions"
          :searchable="false"
          :clearable="false"
          data-testid="workbench-compare-a"
          @update:value="wantA = $event"
        />
      </template>
      <ButtonGroup
        v-model:value="mode"
        :options="['milestone', 'window'].map((value) => ({ value, label: t(`workbench.reports.by.${ value }`) }))"
        size="medium"
        data-testid="workbench-by"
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

    <p
      v-if="!ready"
      class="text-muted"
    >
      {{ t('workbench.compare.notEnough') }}
    </p>
    <template v-else-if="a && b">
      <p class="text-muted explain">
        {{ t('workbench.compare.versus', { b: describe(b), a: describe(a) }) }} {{ explain }}
      </p>

      <div
        class="tiles"
        role="group"
        :aria-label="t('workbench.compare.choose')"
      >
        <StatTile
          v-for="x in tiles"
          :key="x.m.id"
          :label="metricName(x.m)"
          :value="x.value"
          :change="x.change"
          :good="x.good"
          :note="x.note"
          :note2="x.note2"
          :selectable="true"
          :selected="x.m.id === metric.id"
          @select="wantMetric = x.m.id"
        />
      </div>

      <PanelCard :title="t('workbench.compare.burn', { name: metricName(metric) })">
        <ChartLegend :items="legend.map((l) => ({ ...l, line: true }))" />
        <p class="callout">
          {{ callout }}
        </p>
        <ReportChart
          :config="burn"
          :label="t('workbench.compare.burn', { name: metricName(metric) })"
          :height="340"
        />
        <p
          v-if="late"
          class="text-muted text-small"
        >
          {{ t('workbench.compare.late', { count: late }) }}
        </p>
      </PanelCard>

      <PanelCard :title="t('workbench.compare.weeks', { name: metricName(metric) })">
        <template #extra>
          <span class="text-muted text-small">{{ t('workbench.compare.weeksHelp') }}</span>
        </template>
        <ChartLegend :items="legend" />
        <ReportChart
          :config="week"
          :label="t('workbench.compare.weeks', { name: metricName(metric) })"
        />
      </PanelCard>

      <div class="grid">
        <PanelCard :title="t('workbench.compare.labels')">
          <template #extra>
            <LabelFilter
              :items="issuesOf([...listB, ...listA]).map((x) => x.it)"
              value=""
              :placeholder="t('workbench.compare.addLabel')"
              @update:value="(l) => l && extra.push(l)"
            />
          </template>
          <ChartLegend :items="legend" />
          <CompareBars
            :rows="labelRows"
            :empty="t('workbench.delivery.nothing')"
            @select="(l) => list({ label: l, type: 'issue' })"
            @remove="(l) => extra = extra.filter((x) => x !== l)"
          />
        </PanelCard>
        <PanelCard :title="t('workbench.compare.areas')">
          <ChartLegend :items="legend" />
          <CompareBars
            :rows="areas"
            :empty="t('workbench.compare.noAreas')"
            @select="(l) => list({ label: l, type: 'all' })"
          />
        </PanelCard>
      </div>

      <PanelCard
        v-if="overlapLabel"
        :title="t('workbench.compare.overlap', { name: overlapLabel })"
      >
        <template #extra>
          <LabelFilter
            :items="issuesOf([...listB, ...listA]).map((x) => x.it)"
            :value="overlapLabel"
            @update:value="(l) => wantOverlap = l"
          />
        </template>
        <div class="grid overlap">
          <table
            v-for="(o, i) in overlaps"
            :key="o.m.key + i"
          >
            <thead>
              <tr>
                <th><i :style="{ background: cssColor(i ? COLORS.previous : COLORS.current) }" />{{ name(o.m) }}</th>
                <th>{{ t('workbench.compare.withLabel') }}</th>
                <th>{{ t('workbench.compare.withoutLabel') }}</th>
                <th>{{ t('workbench.compare.share') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="r in o.rows"
                :key="r.kind"
                :class="{ total: r.kind === '*' }"
              >
                <td>{{ overlapName(r.kind) }}</td>
                <td>{{ num(r.with) }}</td>
                <td>{{ num(r.without) }}</td>
                <td>{{ r.with + r.without ? `${ Math.round(r.with / (r.with + r.without) * 100) }%` : '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </PanelCard>

      <div ref="itemsPanel">
        <PanelCard
          :title="t('workbench.compare.items')"
          :count="itemRows.length"
        >
          <template #extra>
            <RcButton
              variant="secondary"
              size="small"
              @click="csv"
            >
              {{ t('workbench.reports.csv') }}
            </RcButton>
          </template>
          <div class="item-controls">
            <ButtonGroup
              v-model:value="items.side"
              :options="[{ value: 'b', label: b.key }, { value: 'a', label: a.key }, { value: 'both', label: t('workbench.compare.both') }]"
              size="small"
            />
            <ButtonGroup
              v-model:value="items.type"
              :options="['all', 'issue', 'pr'].map((value) => ({ value, label: t(`workbench.compare.types.${ value }`) }))"
              size="small"
            />
            <LabelFilter
              v-model:value="items.label"
              :items="bothLists"
            />
            <input
              v-model="items.search"
              type="search"
              class="input-sm"
              :placeholder="t('workbench.compare.search')"
              :aria-label="t('workbench.compare.search')"
              data-testid="workbench-item-search"
            >
            <RcButton
              v-if="items.week !== null"
              variant="link"
              size="small"
              data-testid="workbench-clear-week"
              @click="items.week = null"
            >
              {{ t('workbench.compare.clearWeek', { week: items.week + 1 }) }}
            </RcButton>
          </div>
          <ReportTable
            :columns="columns"
            :rows="itemRows"
            :row-key="(r) => `${ r.side }${ r.it.number }`"
          >
            <template #cell="{ row: r, column: c }">
              <template v-if="c.key === 'release'">
                <i
                  class="dot"
                  :style="{ background: cssColor(r.side === 'b' ? COLORS.current : COLORS.previous) }"
                />{{ r.m.key }}
              </template>
              <a
                v-else-if="c.key === 'number'"
                :href="url(r.it)"
                target="_blank"
                rel="noopener noreferrer"
              >#{{ r.it.number }}</a>
              <span
                v-else-if="c.key === 'title'"
                class="title"
              >{{ r.it.title }}</span>
              <template v-else-if="c.key === 'type'">
                {{ t(`workbench.compare.type.${ r.it.isPr ? 'pr' : 'issue' }`) }}
              </template>
              <span
                v-else-if="c.key === 'labels'"
                class="labels"
                :title="r.it.labels.join(', ')"
              >{{ r.it.labels.slice(0, 3).join(', ') }}{{ r.it.labels.length > 3 ? ` +${ r.it.labels.length - 3 }` : '' }}</span>
              <template v-else-if="c.key === 'closed'">
                {{ calendarDate(dayToDate(r.it.closed)) }}
              </template>
              <template v-else>
                {{ r.day }}
              </template>
            </template>
          </ReportTable>
        </PanelCard>
      </div>
    </template>
  </ReportPage>
</template>

<style lang="scss" scoped>
.release {
  width: 190px;
}

.explain {
  max-width: 980px;
  margin: 0;
}

.callout,
p {
  margin: 4px 0 8px;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 12px;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(400px, 1fr));
  gap: 24px;
}

.overlap {
  table {
    width: 100%;
    border-collapse: collapse;
  }

  th,
  td {
    padding: 6px 8px;
    border-bottom: var(--border-width) solid var(--border);
    font-weight: 400;
    text-align: right;

    &:first-child {
      text-align: left;
    }
  }

  .total td {
    font-weight: 700;
  }
}

.overlap i,
.dot {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-right: 6px;
  border-radius: 2px;
}

.item-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-bottom: 12px;

  input {
    width: 220px;
  }
}

.title {
  display: block;
  min-width: 260px;
  white-space: normal;
}

.labels {
  display: block;
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
