<script setup lang="ts">
import { computed } from 'vue';
import Select from '@shell/components/form/Select.vue';
import { Item, labelCounts } from '../utils/reports/history';
import { useTranslation } from '../utils/i18n';

const props = defineProps<{ items: Pick<Item, 'labels'>[]; value: string; placeholder?: string }>();
const emit = defineEmits<{ 'update:value': [value: string] }>();
const t = useTranslation();

const options = computed(() => [
  { label: props.placeholder || t('workbench.reports.anyLabel'), value: '' },
  ...labelCounts(props.items).map(([value, n]) => ({ value, label: `${ value } (${ n.toLocaleString() })` })),
]);
</script>

<template>
  <Select
    class="label-filter"
    :value="value"
    :options="options"
    :searchable="true"
    :clearable="false"
    :aria-label="t('workbench.reports.label')"
    data-testid="workbench-label-filter"
    @update:value="emit('update:value', $event ?? '')"
  />
</template>

<style lang="scss" scoped>
.label-filter {
  width: 230px;
}
</style>
