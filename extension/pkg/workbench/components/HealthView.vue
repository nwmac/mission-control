<script setup lang="ts">
/** What is wrong on the boards: a list to work through now and then. */
import { computed, ref } from 'vue';
import { RcButton } from '@components/RcButton';
import IssueList from './IssueList.vue';
import PanelCard from './PanelCard.vue';
import ViewNotice from './ViewNotice.vue';
import type { Project } from '../composables/useBackend';
import { useFlows } from '../composables/useFlows';
import { projectRoute } from '../config/nav';
import {
  allRefs, asMarkdown, health, HEALTH, overLimits
} from '../utils/flow/views';
import { useTranslation } from '../utils/i18n';
import { num } from '../utils/reports/history';
import { STUCK_DAYS } from '../utils/workflow';

const props = defineProps<{ projects: Project[]; single?: boolean }>();

const t = useTranslation();
const { flows, error } = useFlows(() => props.projects);
const ready = computed(() => props.projects.filter((p) => flows.value?.[p.id]?.state === 'ok'));
const statuses = computed(() => Object.values(flows.value ?? {})[0]?.statuses ?? []);
const found = computed(() => health(allRefs(ready.value, flows.value ?? {}), flows.value ?? {}));
const over = computed(() => overLimits(ready.value, flows.value ?? {}));
const groups = computed(() => HEALTH.map((key) => ({
  key, title: t(`workbench.health.${ key }`, { count: STUCK_DAYS, status: statuses.value[0]?.name ?? '' }), help: t(`workbench.health.${ key }Help`), refs: found.value[key]
})).filter((g) => g.refs.length));

const copied = ref<'' | 'copied' | 'copyFailed'>('');

async function copy() {
  try {
    await navigator.clipboard.writeText(asMarkdown(groups.value));
    copied.value = 'copied';
  } catch {
    copied.value = 'copyFailed';
  }
  setTimeout(() => {
    copied.value = '';
  }, 3000);
}
</script>

<template>
  <div class="health">
    <ViewNotice
      :projects="projects"
      :flows="flows"
      :error="error"
    />
    <template v-if="flows">
      <div
        v-if="groups.length"
        class="actions"
      >
        <span
          class="text-muted"
          aria-live="polite"
        >{{ copied ? t(`workbench.health.${ copied }`) : '' }}</span>
        <RcButton
          variant="secondary"
          size="small"
          data-testid="workbench-health-copy"
          @click="copy"
        >
          {{ t('workbench.health.copy') }}
        </RcButton>
      </div>
      <p
        v-if="!groups.length && !over.length && ready.length"
        class="text-muted"
      >
        {{ t('workbench.health.good') }}
      </p>
      <PanelCard
        v-if="over.length"
        :title="t('workbench.health.overLimit')"
        :count="over.length"
        data-testid="workbench-health-group"
      >
        <ul>
          <li
            v-for="o in over"
            :key="`${ o.project.id }/${ o.status.id }`"
          >
            <i class="icon icon-warning text-warning" />
            <router-link :to="projectRoute(o.project.id, 'workflow')">
              {{ single ? o.status.name : `${ o.project.name }: ${ o.status.name }` }}
            </router-link>
            {{ t('workbench.health.over', { count: num(o.count), limit: num(o.limit) }) }}
          </li>
        </ul>
      </PanelCard>
      <PanelCard
        v-for="g in groups"
        :key="g.key"
        :title="g.title"
        :count="g.refs.length"
        data-testid="workbench-health-group"
      >
        <p class="text-muted">
          {{ g.help }}
        </p>
        <IssueList
          :refs="g.refs"
          :statuses="statuses"
          :projects="!single"
          :people="true"
          :status="true"
          :limit="5"
        />
      </PanelCard>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.health {
  display: flex;
  flex-direction: column;
  gap: 16px;

  p {
    margin: 0 0 8px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
}

.actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
}
</style>
