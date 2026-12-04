<script setup lang="ts">
import { computed } from 'vue';

const props = withDefaults(defineProps<{ percent: number; size?: number; label: string }>(), { size: 112 });

const R = 44;
const LENGTH = 2 * Math.PI * R;
const dash = computed(() => `${ (props.percent / 100) * LENGTH } ${ LENGTH }`);
</script>

<template>
  <svg
    class="ring"
    viewBox="0 0 100 100"
    :width="size"
    :height="size"
    role="img"
    :aria-label="label"
  >
    <circle
      class="rail"
      cx="50"
      cy="50"
      :r="R"
    />
    <circle
      v-if="percent > 0"
      class="value"
      cx="50"
      cy="50"
      :r="R"
      :stroke-dasharray="dash"
      transform="rotate(-90 50 50)"
    />
    <text
      x="50"
      y="51"
    >{{ percent }}%</text>
  </svg>
</template>

<style lang="scss" scoped>
.ring {
  flex: 0 0 auto;
}

circle {
  fill: none;
  stroke-width: 9;
}

.rail {
  stroke: var(--border);
}

.value {
  stroke: var(--success);
  stroke-linecap: round;
  transition: stroke-dasharray 0.5s ease-out;
}

text {
  fill: var(--body-text);
  font-size: 22px;
  font-weight: 700;
  text-anchor: middle;
  dominant-baseline: middle;
}
</style>
