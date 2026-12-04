<script setup lang="ts">
/** Issues of one or more projects, the first ones at first. */
import { computed, ref } from 'vue';
import { RcButton } from '@components/RcButton';
import type { Ref } from '../utils/flow/views';
import { relativeTime } from '../utils/format';
import { useTranslation } from '../utils/i18n';
import { daysSince, statusColors } from '../utils/workflow';
import type { WorkflowStatus } from '../composables/useBackend';

const props = withDefaults(defineProps<{
  refs:(Ref & { at?: string; from?: WorkflowStatus })[];
  statuses: WorkflowStatus[];
  /** Name the project of each issue */
  projects?: boolean;
  people?: boolean;
  status?: boolean;
  limit?: number;
}>(), { limit: 10 });

const t = useTranslation();
const more = ref(0);
const shown = computed(() => props.refs.slice(0, props.limit + more.value));
const colors = computed(() => statusColors(props.statuses));
</script>

<template>
  <div class="issue-list">
    <ul>
      <li
        v-for="r in shown"
        :key="r.key"
      >
        <span class="text-muted number">{{ projects ? `${ r.project.name } ` : '' }}#{{ r.issue.number }}</span>
        <a
          :href="r.issue.htmlUrl"
          target="_blank"
          rel="noopener noreferrer"
          :title="r.issue.title"
        >{{ r.issue.title }}</a>
        <span class="meta text-small">
          <span
            v-if="r.from"
            class="text-muted"
          >{{ t('workbench.views.from', { status: r.from.name }) }}</span>
          <span v-if="status && r.status"><i
            class="dot"
            :style="{ background: colors[r.status.id] }"
          />{{ r.status.name }}</span>
          <span v-if="people && r.issue.assignees.length">{{ r.issue.assignees.join(', ') }}</span>
          <span
            class="text-muted"
          ><i
            v-if="r.stuck"
            class="icon icon-warning text-warning"
          /> {{ r.at ? relativeTime(r.at) : t('workbench.flow.days', { count: daysSince(r.issue.since) }) }}</span>
        </span>
      </li>
    </ul>
    <RcButton
      v-if="refs.length > shown.length"
      variant="link"
      size="small"
      @click="more += 50"
    >
      {{ t('workbench.flow.more', { count: refs.length - shown.length }) }}
    </RcButton>
  </div>
</template>

<style lang="scss" scoped>
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

li {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 4px 0;

  > a {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.number {
  white-space: nowrap;
}

.meta {
  display: flex;
  gap: 12px;
  white-space: nowrap;
}

.dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-right: 4px;
  border-radius: 50%;
}
</style>
