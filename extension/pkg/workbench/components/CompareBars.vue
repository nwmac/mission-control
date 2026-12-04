<script setup lang="ts">
import { computed } from 'vue';
import { COLORS, cssColor } from '../utils/chart';
import { num } from '../utils/reports/history';
import { useTranslation } from '../utils/i18n';

interface Row { name: string; b: number; a: number; noteB?: string; noteA?: string; removable?: boolean }

const props = defineProps<{ rows: Row[]; empty: string }>();
const emit = defineEmits<{ select: [name: string]; remove: [name: string] }>();
const t = useTranslation();
const max = computed(() => Math.max(1, ...props.rows.flatMap((r) => [r.b, r.a])));
const change = (r: Row) => `${ r.b > r.a ? '+' : '' }${ num(r.b - r.a) }`;
</script>

<template>
  <p
    v-if="!rows.length"
    class="text-muted"
  >
    {{ empty }}
  </p>
  <div
    v-for="r in rows"
    :key="r.name"
    class="row-wrap"
  >
    <button
      type="button"
      class="compare-row"
      @click="emit('select', r.name)"
    >
      <span
        class="name"
        :title="r.name"
      >{{ r.name }}</span>
      <span class="bars">
        <span class="bar"><i :style="{ width: `${ r.b / max * 100 }%`, background: cssColor(COLORS.current) }" /><span>{{ num(r.b) }}{{ r.noteB ? ` · ${ r.noteB }` : '' }}</span></span>
        <span class="bar"><i :style="{ width: `${ r.a / max * 100 }%`, background: cssColor(COLORS.previous) }" /><span>{{ num(r.a) }}{{ r.noteA ? ` · ${ r.noteA }` : '' }}</span></span>
      </span>
      <strong>{{ change(r) }}</strong>
    </button>
    <button
      v-if="r.removable"
      type="button"
      class="remove"
      :aria-label="t('workbench.compare.removeLabel', { name: r.name })"
      @click="emit('remove', r.name)"
    >
      <i class="icon icon-close" />
    </button>
  </div>
</template>

<style lang="scss" scoped>
.row-wrap {
  display: flex;
  border-bottom: var(--border-width) solid var(--border);
}

.compare-row {
  display: grid;
  flex: 1;
  grid-template-columns: minmax(100px, 32%) 1fr 52px;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 6px 4px;
  background: transparent;
  border: 0;
  color: var(--body-text);
  cursor: pointer;
  font: inherit;
  line-height: 1.3;
  text-align: left;

  &:hover {
    background: var(--sortable-table-hover-bg);
  }

  &:focus-visible {
    @include focus-outline;
  }

  strong {
    text-align: right;
  }
}

.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bars {
  display: grid;
  gap: 3px;
}

.bar {
  display: grid;
  grid-template-columns: 1fr 84px;
  align-items: center;
  gap: 8px;
  font-size: 12px;

  i {
    display: block;
    height: 8px;
    min-width: 2px;
    border-radius: 0 4px 4px 0;
  }

  span {
    color: var(--input-label);
    text-align: right;
  }
}

.remove {
  min-height: 0;
  padding: 0 6px;
  background: transparent;
  border: 0;
  color: var(--input-label);
  cursor: pointer;
}
</style>
