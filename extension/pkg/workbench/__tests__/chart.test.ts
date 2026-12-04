import { defineComponent, h, nextTick, ref } from 'vue';
import { flushPromises, mount } from '@vue/test-utils';
import type { ChartConfiguration } from 'chart.js';
import ReportChart from '../components/ReportChart.vue';

const mockDrawn: number[] = [];
const mockDestroyed: number[] = [];

jest.mock('chart.js', () => ({
  registerables: [],
  Chart:         class {
    static register() {}
    constructor(_el: unknown, private cfg: { data: { datasets: { data: number[] }[] } }) {
      mockDrawn.push(cfg.data.datasets[0].data[0]);
    }

    destroy() {
      mockDestroyed.push(this.cfg.data.datasets[0].data[0]);
    }
  },
}));

describe('report chart', () => {
  it('redraws when something its config reads changes, though the function stays the same', async() => {
    const value = ref(1);
    const config = (): ChartConfiguration => ({ type: 'bar', data: { labels: [], datasets: [{ data: [value.value] }] } });
    const w = mount(defineComponent({ setup: () => () => h(ReportChart, { config, label: 'x' }) }));

    await flushPromises();
    expect(mockDrawn).toStrictEqual([1]);
    value.value = 2;
    await nextTick();
    await flushPromises();
    expect(mockDrawn).toStrictEqual([1, 2]);
    expect(mockDestroyed).toStrictEqual([1]);

    document.body.classList.add('theme-dark');
    await flushPromises();
    expect(mockDrawn).toStrictEqual([1, 2, 2]);

    w.unmount();
    value.value = 3;
    await flushPromises();
    expect(mockDrawn).toStrictEqual([1, 2, 2]);
    expect(mockDestroyed).toStrictEqual([1, 2, 2]);
  });
});
