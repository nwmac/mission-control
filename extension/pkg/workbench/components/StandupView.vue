<script setup lang="ts">
/** What changed since yesterday, or a few days ago. */
import { computed } from 'vue';
import ButtonGroup from '@shell/components/ButtonGroup.vue';
import Select from '@shell/components/form/Select.vue';
import IssueList from './IssueList.vue';
import PanelCard from './PanelCard.vue';
import ViewNotice from './ViewNotice.vue';
import type { Project } from '../composables/useBackend';
import { useFlows } from '../composables/useFlows';
import { useQuery } from '../composables/useQuery';
import { allRefs, Since, sinceTime, standup } from '../utils/flow/views';
import { useTranslation } from '../utils/i18n';

const props = defineProps<{ projects: Project[]; single?: boolean }>();

const SINCE: Since[] = ['day', '3', '7'];

const t = useTranslation();
const q = useQuery();
const since = q.choice<Since>('since', SINCE, 'day');
const person = q.text('person');
// the last working day is at most 3 days before today
const { flows, moves, error } = useFlows(() => props.projects, () => (since.value === '7' ? 8 : 4));

const refs = computed(() => allRefs(props.projects, flows.value ?? {}));
const people = computed(() => [
  { label: t('workbench.flow.anyone'), value: '' },
  ...[...new Set([...refs.value.flatMap((r) => r.issue.assignees), ...(person.value ? [person.value] : [])])].sort((a, b) => a.localeCompare(b)).map((value) => ({ value, label: value })),
]);
const mine = computed(() => (person.value ? refs.value.filter((r) => r.issue.assignees.includes(person.value)) : refs.value));
const statuses = computed(() => Object.values(flows.value ?? {})[0]?.statuses ?? []);
const from = computed(() => sinceTime(since.value));
const groups = computed(() => standup(mine.value, moves.value, statuses.value, from.value));
const fromText = computed(() => new Date(from.value).toLocaleDateString(undefined, {
  weekday: 'long', day: 'numeric', month: 'long'
}));
</script>

<template>
  <div class="standup">
    <div class="controls">
      <ButtonGroup
        v-model:value="since"
        :options="SINCE.map((value) => ({ value, label: t(`workbench.views.since.${ value }`) }))"
        size="medium"
        data-testid="workbench-standup-since"
      />
      <Select
        v-model:value="person"
        class="person"
        :options="people"
        :clearable="false"
        :aria-label="t('workbench.flow.assignee')"
        data-testid="workbench-standup-person"
      />
      <span class="text-muted">{{ t('workbench.views.sinceDay', { day: fromText }) }}</span>
    </div>
    <ViewNotice
      :projects="projects"
      :flows="flows"
      :error="error"
    />
    <template v-if="flows">
      <p
        v-if="!groups.length"
        class="text-muted"
      >
        {{ t('workbench.views.nothing') }}
      </p>
      <PanelCard
        v-for="g in groups"
        :key="g.key"
        :title="g.status ? t('workbench.views.movedTo', { status: g.status.name }) : t(`workbench.views.${ g.key }`)"
        :count="g.items.length"
        data-testid="workbench-standup-group"
      >
        <IssueList
          :refs="g.items"
          :statuses="statuses"
          :projects="!single"
          :people="true"
        />
      </PanelCard>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.standup {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.person {
  width: 190px;
}
</style>
