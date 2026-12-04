<script setup lang="ts">
defineProps<{ title: string; count?: number }>();
</script>

<template>
  <section class="panel-card">
    <div class="panel-head">
      <h3>{{ title }}</h3>
      <span
        v-if="count !== undefined"
        class="text-muted"
      >{{ count }}</span>
      <div class="extra">
        <slot name="extra" />
      </div>
    </div>
    <slot />
  </section>
</template>

<style lang="scss" scoped>
.panel-card {
  min-width: 0;
  padding: 20px;
  background: var(--body-bg);
  border: var(--border-width) solid var(--border);
  border-radius: var(--border-radius-lg, 8px);
}

.panel-head {
  display: flex;
  align-items: baseline;
  gap: var(--gap, 8px);
  margin-bottom: 16px;

  h3 {
    margin: 0;
  }
}

.extra {
  margin-left: auto;
}
</style>
