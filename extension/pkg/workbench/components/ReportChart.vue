<script setup lang="ts">
import {
  onBeforeUnmount, onMounted, ref, shallowRef, watchEffect
} from 'vue';
import type { Chart, ChartConfiguration } from 'chart.js';
import { Palette, palette } from '../utils/chart';

const props = withDefaults(defineProps<{
  /**
   * Builds the chart. Called again whenever something reactive it read changes, or the theme
   * does. What Chart.js callbacks and plugins read later is not noticed: read it up front.
   */
  config:(colors: Palette) => ChartConfiguration;
  label: string;
  height?: number;
}>(), { height: 300 });

const canvas = ref<HTMLCanvasElement | null>(null);
const chart = shallowRef<Chart | null>(null);
let alive = true;
let drawing = 0;

async function draw(el: HTMLCanvasElement, c: Palette, cfg: ChartConfiguration) {
  const mine = ++drawing;
  const { Chart: Lib, registerables } = await import('chart.js');

  if (!alive || mine !== drawing) {
    return;
  }
  Lib.register(...registerables);
  const font = getComputedStyle(el).fontFamily;
  const { plugins, scales, ...rest } = cfg.options ?? {};

  Object.values(scales ?? {}).forEach((s) => {
    const axis = s as Record<string, object>;

    axis.ticks = {
      color: c('input-label'), font: { family: font, size: 12 }, ...axis.ticks
    };
    axis.grid = { color: c('border'), ...axis.grid };
    axis.border = { display: false, ...axis.border };
  });
  chart.value?.destroy();
  chart.value = new Lib(el, {
    ...cfg,
    options: {
      responsive:          true,
      maintainAspectRatio: false,
      animation:           false,
      interaction:         { mode: 'index', intersect: false },
      font:                { family: font, size: 12 },
      ...rest,
      scales,
      plugins:             {
        ...plugins,
        legend:  { display: false },
        tooltip: {
          backgroundColor: c('body-bg'),
          borderColor:     c('border'),
          borderWidth:     1,
          titleColor:      c('body-text'),
          bodyColor:       c('body-text'),
          footerColor:     c('input-label'),
          footerFont:      { weight: 'normal' },
          padding:         10,
          ...plugins?.tooltip,
        },
      },
    },
  } as ChartConfiguration);
}

// the theme is a class of the body
const themed = ref(0);
const theme = new MutationObserver(() => themed.value++);

onMounted(() => theme.observe(document.body, { attributes: true, attributeFilter: ['class'] }));

// The config has to be built in here, and not after an await: only what is read synchronously
// is tracked. The reports pass functions, which stay the same when what they read changes.
watchEffect(() => {
  const el = canvas.value;

  if (el && themed.value >= 0) {
    const c = palette(el);

    draw(el, c, props.config(c));
  }
}, { flush: 'post' });

onBeforeUnmount(() => {
  alive = false;
  theme.disconnect();
  chart.value?.destroy();
});
</script>

<template>
  <div
    class="report-chart"
    :style="{ height: `${ height }px` }"
  >
    <canvas
      ref="canvas"
      role="img"
      :aria-label="label"
    />
  </div>
</template>

<style lang="scss" scoped>
.report-chart {
  position: relative;
  min-width: 0;
}
</style>
