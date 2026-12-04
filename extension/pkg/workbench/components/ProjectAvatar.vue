<script setup lang="ts">
/** The picture GitHub shows for a repository's owner; the project's initials without one. */
import { ref, watch } from 'vue';
import { initials } from '../utils/format';

const props = withDefaults(defineProps<{ name: string; src?: string; size?: number }>(), { size: 40 });
const failed = ref(false);

watch(() => props.src, () => {
  failed.value = false;
});
</script>

<template>
  <img
    v-if="src && !failed"
    class="project-avatar"
    :src="src"
    :width="size"
    :height="size"
    alt=""
    loading="lazy"
    referrerpolicy="no-referrer"
    @error="failed = true"
  >
  <span
    v-else
    class="project-avatar initials"
    :style="{ width: `${ size }px`, height: `${ size }px` }"
    aria-hidden="true"
  >{{ initials(name) }}</span>
</template>

<style lang="scss" scoped>
.project-avatar {
  flex: 0 0 auto;
  border-radius: var(--border-radius-md);
  // some pictures are white on transparent
  background: var(--body-bg);
  box-shadow: inset 0 0 0 1px var(--border);
  object-fit: cover;
}

.initials {
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--primary);
  box-shadow: none;
  color: var(--primary-text);
  font-weight: 700;
}
</style>
