<script setup lang="ts">
defineProps<{
  label: string;
  value: string;
  unit?: string;
  /** Change against something: shown with an arrow, coloured by `good` */
  change?: number | null;
  good?: boolean | null;
  note?: string;
  note2?: string;
  selectable?: boolean;
  selected?: boolean;
}>();

const emit = defineEmits<{ select: [] }>();
</script>

<template>
  <component
    :is="selectable ? 'button' : 'div'"
    class="stat-tile"
    :class="{ selectable, selected }"
    :type="selectable ? 'button' : undefined"
    :aria-pressed="selectable ? !!selected : undefined"
    data-testid="workbench-tile"
    @click="selectable && emit('select')"
  >
    <span class="text-muted">{{ label }}</span>
    <span class="value">{{ value }}<small v-if="unit">&nbsp;{{ unit }}</small></span>
    <span class="text-small text-muted">
      <strong
        v-if="change !== undefined && change !== null"
        class="change"
      ><span :class="{ better: good === true, worse: good === false }">{{ change > 0 ? '▲' : change < 0 ? '▼' : '●' }}</span> {{ Math.abs(change) }}%</strong>
      {{ note }}
    </span>
    <span
      v-if="note2"
      class="text-small text-muted"
    >{{ note2 }}</span>
  </component>
</template>

<style lang="scss" scoped>
.stat-tile {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: flex-start;
  min-width: 0;
  padding: 12px 16px;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-lg, 8px);
  color: var(--body-text);
  font: inherit;
  line-height: 1.4;
  text-align: left;
}

.value {
  font-size: 26px;
  font-weight: 700;

  small {
    font-size: 14px;
    font-weight: 400;
  }
}

.change {
  color: var(--body-text);
}

.better {
  color: rgb(var(--sizzle-5));
}

.worse {
  color: rgb(var(--sizzle-1));
}

.selectable {
  cursor: pointer;

  &:hover {
    background: var(--sortable-table-hover-bg);
  }

  &:focus-visible {
    @include focus-outline;
  }

  &.selected {
    border-color: var(--primary);
    box-shadow: inset 0 0 0 1px var(--primary);
  }
}
</style>
