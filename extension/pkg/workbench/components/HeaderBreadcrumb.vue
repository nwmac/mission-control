<script setup lang="ts">
/**
 * Where you are, in Rancher's header: the rocket, Mission Control and the project.
 *
 * The header belongs to Rancher, which only lets an extension set a fixed label there. So this
 * is drawn over the header's product label, between the main menu button and the buttons on
 * the right, measured whenever the window or the header changes. If the header is not laid
 * out as expected, it shows at the top of the page instead.
 */
import {
  computed, nextTick, onBeforeUnmount, onMounted, ref, watch
} from 'vue';
import { useRoute } from 'vue-router';
import { HOME_ROUTE, projectRoute } from '../config/nav';
import { useTranslation } from '../utils/i18n';

defineProps<{
  /** The project being looked at */
  project?: { id: string; name: string };
  /** A page that is neither the projects nor a project, such as the settings */
  page?: string;
}>();

// eslint-disable-next-line @typescript-eslint/no-var-requires
const rocket: string = require('../assets/rocket.svg');
/** Space kept free in front of the buttons on the right */
const GAP = 12;
/** Rancher draws its header after the page: how long to wait for it */
const WAIT_MS = 5000;

const t = useTranslation();
const route = useRoute();
const box = ref<{ top: number; left: number; width: number; height: number } | null>(null);
const inHeader = ref(true);
let waited = 0;
let retry: ReturnType<typeof setTimeout> | undefined;

let header: Element | null = null;
let observer: ResizeObserver | undefined;

function measure() {
  header = document.querySelector('header[data-testid="header"]');
  // a product's own pages have a .product area; single-page products a .simple-title
  const product = header?.querySelector(':scope > .product, :scope > .simple-title');
  const right = header?.querySelector(':scope > .rd-header-right');

  if (!header || !product || !right) {
    // not there yet; in the end, the page shows it instead
    if (waited < WAIT_MS) {
      waited += 250;
      retry = setTimeout(() => {
        measure();
        watchHeader();
      }, 250);
    } else {
      inHeader.value = false;
    }

    return;
  }
  const h = header.getBoundingClientRect();
  // the line along the header's bottom stays visible: each part of the header draws its own
  const line = parseFloat(getComputedStyle(product).borderBottomWidth) || 0;
  const left = product.getBoundingClientRect().left;

  inHeader.value = true;
  box.value = {
    top: h.top, height: h.height - line, left, width: Math.max(0, right.getBoundingClientRect().left - GAP - left)
  };
}

function watchHeader() {
  if (!header || observer || typeof ResizeObserver === 'undefined') {
    return;
  }
  observer = new ResizeObserver(measure);
  observer.observe(header);
  const right = header.querySelector(':scope > .rd-header-right');

  if (right) {
    observer.observe(right);
  }
}

onMounted(async() => {
  await nextTick();
  measure();
  watchHeader();
  window.addEventListener('resize', measure);
});

// The header's buttons can change with the page
watch(() => route.fullPath, () => nextTick(measure));

onBeforeUnmount(() => {
  window.removeEventListener('resize', measure);
  observer?.disconnect();
  clearTimeout(retry);
});

const style = computed(() => (box.value ? {
  top: `${ box.value.top }px`, left: `${ box.value.left }px`, width: `${ box.value.width }px`, height: `${ box.value.height }px`
} : {}));
</script>

<template>
  <Teleport
    to="body"
    :disabled="!inHeader"
  >
    <nav
      v-if="!inHeader || box"
      class="mc-breadcrumb"
      :class="{ 'in-header': inHeader }"
      :style="inHeader ? style : undefined"
      :aria-label="t('workbench.breadcrumb.label')"
      data-testid="workbench-breadcrumb"
    >
      <span
        class="rocket"
        :style="{ '--rocket': `url(${ rocket })` }"
        aria-hidden="true"
      />
      <ol>
        <li class="home">
          <router-link
            v-if="project || page"
            :to="{ name: HOME_ROUTE }"
          >
            {{ t('workbench.productLabel') }}
          </router-link>
          <span
            v-else
            aria-current="page"
          >{{ t('workbench.productLabel') }}</span>
        </li>
        <li
          v-if="project"
          class="here"
        >
          <router-link
            v-if="page"
            :to="projectRoute(project.id)"
          >
            {{ project.name }}
          </router-link>
          <span
            v-else
            aria-current="page"
          >{{ project.name }}</span>
        </li>
        <li
          v-if="page"
          class="here"
        >
          <span aria-current="page">{{ page }}</span>
        </li>
      </ol>
    </nav>
  </Teleport>
</template>

<style lang="scss" scoped>
.mc-breadcrumb {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  font-size: 16px;

  // Over Rancher's header (z-index 14), under its menus, dropdowns and dialogs
  &.in-header {
    position: fixed;
    z-index: 15;
    overflow: hidden;
    // hides the header's own label underneath
    background: var(--header-bg);
    font-family: var(--title-font-family, unset);
  }
}

// The sidebar's rocket, in the theme's primary colour
.rocket {
  flex: 0 0 auto;
  width: 24px;
  height: 24px;
  background: var(--primary);
  mask: var(--rocket) center / contain no-repeat;
}

ol {
  display: flex;
  align-items: center;
  min-width: 0;
  margin: 0;
  padding: 0;
  list-style: none;
}

li {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;

  // The project and the page shrink; Mission Control stays whole
  &.home {
    flex: 0 0 auto;
  }

  &.here {
    flex: 0 3 auto;
  }

  & + li::before {
    content: '\203A';
    margin: 0 8px;
    color: var(--input-label);
  }
}

a {
  color: var(--body-text);

  &:hover {
    color: var(--link);
  }
}

</style>
