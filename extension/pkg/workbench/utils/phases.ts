import type { StepKey } from './schedule';

/** A phase is named and coloured after the step it leads up to. --sizzle-N are RGB triplets. */
export const PHASE_COLORS: Record<StepKey, string> = {
  featureComplete: 'rgb(var(--sizzle-5))',
  bugComplete:     'rgb(var(--sizzle-3))',
  codeComplete:    'rgb(var(--sizzle-2))',
  codeFreeze:      'rgb(var(--sizzle-6))',
  release:         'rgb(var(--sizzle-4))',
};

/** Working days of development drawn, fading in, before a plan's first step */
export const LEAD_DAYS = 10;
