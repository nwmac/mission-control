<script setup lang="ts">
import { computed } from 'vue';
import { num } from '../utils/reports/history';

const props = defineProps<{ rows: [string, number][]; color: string; empty: string }>();
const max = computed(() => Math.max(1, ...props.rows.map((r) => r[1])));
</script>

<template>
  <p
    v-if="!rows.length"
    class="text-muted"
  >
    {{ empty }}
  </p>
  <ul
    v-else
    class="bar-list"
  >
    <li
      v-for="[name, n] in rows"
      :key="name"
    >
      <span
        class="name"
        :title="name"
      >{{ name }}</span>
      <span class="track"><span :style="{ width: `${ n / max * 100 }%`, background: color }" /></span>
      <strong>{{ num(n) }}</strong>
    </li>
  </ul>
</template>

<style lang="scss" scoped>
.bar-list {
  margin: 0;
  padding: 0;
  list-style: none;

  li {
    display: grid;
    grid-template-columns: minmax(90px, 40%) 1fr 48px;
    align-items: center;
    gap: 12px;
    min-height: 28px;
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

.track span {
  display: block;
  height: 10px;
  min-width: 2px;
  border-radius: 0 5px 5px 0;
}
</style>
