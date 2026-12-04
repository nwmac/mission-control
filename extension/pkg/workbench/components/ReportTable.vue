<script setup lang="ts">
/** A plain table for report numbers: sortable columns, selectable rows, more on demand. */
import { computed, ref, watch } from 'vue';
import { useTranslation } from '../utils/i18n';

const PAGE = 100;

/* eslint-disable @typescript-eslint/no-explicit-any -- rows are whatever the page passes; only its slot reads them */
const props = defineProps<{
  columns: { key: string; label: string; left?: boolean; sortable?: boolean }[];
  rows: any[];
  rowKey:(row: any) => string;
  sort?: { key: string; desc: boolean };
  selected?: string;
  selectable?: boolean;
}>();

const emit = defineEmits<{ 'update:sort': [sort: { key: string; desc: boolean }]; select: [key: string] }>();

defineSlots<{ cell:(p: { row: any; column: { key: string } }) => unknown }>();
/* eslint-enable @typescript-eslint/no-explicit-any */

const t = useTranslation();
const limit = ref(PAGE);
const shown = computed(() => props.rows.slice(0, limit.value));

watch(() => props.rows, () => {
  limit.value = PAGE;
});

function sortBy(key: string) {
  emit('update:sort', { key, desc: props.sort?.key === key ? !props.sort.desc : key !== 'login' });
}

const ariaSort = (key: string) => (props.sort?.key !== key ? undefined : props.sort.desc ? 'descending' : 'ascending');
</script>

<template>
  <div class="report-table">
    <table>
      <thead>
        <tr>
          <th
            v-for="c in columns"
            :key="c.key"
            :class="{ left: c.left }"
            :aria-sort="ariaSort(c.key)"
          >
            <button
              v-if="sort && c.sortable !== false"
              type="button"
              @click="sortBy(c.key)"
            >
              {{ c.label }} {{ sort.key === c.key ? (sort.desc ? '▾' : '▴') : '' }}
            </button>
            <template v-else>
              {{ c.label }}
            </template>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="r in shown"
          :key="rowKey(r)"
          :class="{ selectable, selected: selectable && rowKey(r) === selected }"
          :tabindex="selectable ? 0 : undefined"
          @click="selectable && emit('select', rowKey(r))"
          @keydown.enter="selectable && emit('select', rowKey(r))"
        >
          <td
            v-for="c in columns"
            :key="c.key"
            :class="{ left: c.left }"
          >
            <slot
              name="cell"
              :row="r"
              :column="c"
            />
          </td>
        </tr>
      </tbody>
    </table>
    <p
      v-if="!rows.length"
      class="none text-muted"
    >
      {{ t('workbench.reports.noRows') }}
    </p>
    <button
      v-if="rows.length > limit"
      type="button"
      class="btn role-link"
      @click="limit += PAGE * 3"
    >
      {{ t('workbench.reports.more', { count: rows.length - limit }) }}
    </button>
  </div>
</template>

<style lang="scss" scoped>
.report-table {
  max-height: 560px;
  overflow: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th,
td {
  padding: 6px 10px;
  border-bottom: var(--border-width) solid var(--border);
  text-align: right;
  white-space: nowrap;
}

.left {
  text-align: left;
}

th {
  position: sticky;
  z-index: 1;
  top: 0;
  background: var(--sortable-table-header-bg);
  color: var(--body-text);
  font-weight: 400;

  button {
    min-height: 0;
    padding: 0;
    background: none;
    border: 0;
    color: inherit;
    cursor: pointer;
    font: inherit;
    line-height: inherit;
    white-space: nowrap;
  }
}

.selectable {
  cursor: pointer;

  &:hover {
    background: var(--sortable-table-hover-bg);
  }

  &:focus-visible {
    @include focus-outline;
    outline-offset: -2px;
  }

  &.selected {
    background: var(--sortable-table-selected-bg);
  }
}

.none {
  padding: 24px;
  text-align: center;
}
</style>
