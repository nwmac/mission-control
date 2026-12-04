<script setup lang="ts">
import { cssColor } from '../utils/chart';

defineProps<{ items: { label: string; color: string; line?: boolean }[] }>();
</script>

<template>
  <div class="chart-legend text-muted">
    <span
      v-for="i in items"
      :key="i.label"
    ><i
      :class="{ line: i.line }"
      :style="{ background: cssColor(i.color) }"
    />{{ i.label }}</span>
  </div>
</template>

<style lang="scss" scoped>
.chart-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin-bottom: 8px;
  font-size: 12px;

  i {
    display: inline-block;
    width: 12px;
    height: 12px;
    margin-right: 6px;
    border-radius: 3px;
    vertical-align: -1px;

    &.line {
      width: 16px;
      height: 3px;
      vertical-align: 3px;
    }
  }
}
</style>
