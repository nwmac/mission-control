/** Resolves theme colours for canvas charts, which cannot use CSS variables. */
export type Palette = (token: string, alpha?: number) => string;

/** `sizzle-N` tokens hold RGB triplets, all others a colour. */
export function palette(el: Element): Palette {
  const style = getComputedStyle(el);
  const ctx = document.createElement('canvas').getContext('2d');

  return (token, alpha = 1) => {
    const raw = style.getPropertyValue(`--${ token }`).trim();

    if (/^\d+\s*,/.test(raw)) {
      return `rgba(${ raw }, ${ alpha })`;
    }
    if (!ctx || !raw) {
      return raw;
    }
    ctx.fillStyle = '#000';
    ctx.fillStyle = raw; // normalises to #rrggbb, or rgba() when translucent
    const c = ctx.fillStyle;

    if (alpha === 1 || !c.startsWith('#')) {
      return c;
    }
    const n = parseInt(c.slice(1), 16);

    return `rgba(${ (n >> 16) & 255 }, ${ (n >> 8) & 255 }, ${ n & 255 }, ${ alpha })`;
  };
}

/** The same meaning has the same colour in every report. */
export const COLORS = {
  issues: 'sizzle-3', prs: 'sizzle-4', opened: 'sizzle-4', closed: 'sizzle-5', net: 'body-text', kinds: ['sizzle-1', 'sizzle-6', 'sizzle-3', 'disabled-text'], closedBySelf: 'sizzle-5', closedByOthers: 'sizzle-6', stillOpen: 'sizzle-4', grew: 'sizzle-1', shrank: 'sizzle-5', current: 'primary', previous: 'disabled-text'
};

/** A CSS colour for a token, for legends and bars outside of charts. */
export const cssColor = (token: string) => (token.startsWith('sizzle') ? `rgb(var(--${ token }))` : `var(--${ token })`);
