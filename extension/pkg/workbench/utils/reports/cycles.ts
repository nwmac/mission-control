import { History } from './history';

/** A minor release (2.15) and its cycle: after the previous .0, up to and including its own. */
export interface Minor {
  key: string;
  maj: number;
  min: number;
  /** Day the .0 shipped; null while in progress */
  date: number | null;
  inProgress: boolean;
  start: number | null;
  end: number;
  cycleDays: number | null;
}

export interface ReleaseVersion { maj: number; min: number; patch: number }

/** Versions of releases and milestones need three parts; the last may be "x" (patch -1). */
export function releaseVersion(s: string): ReleaseVersion | null {
  const m = /^v?(\d+)\.(\d+)\.(\d+|x)\b/i.exec(s);

  return m ? {
    maj: Number(m[1]), min: Number(m[2]), patch: /x/i.test(m[3]) ? -1 : Number(m[3])
  } : null;
}

const compare = (a: { maj: number; min: number }, b: { maj: number; min: number }) => a.maj - b.maj || a.min - b.min;

export const minorKey = (v: { maj: number; min: number }) => `${ v.maj }.${ v.min }`;

/**
 * Shipped minors, plus the next one if its milestone already has closed work.
 * `strict`: only its .0 milestone counts as such, and any closed work does.
 */
export function minors(h: History, strict: boolean): Minor[] {
  const shipped = new Map<string, Minor>();

  h.releases.forEach(([tag, date]) => {
    const v = releaseVersion(tag);

    if (!v || v.patch !== 0) {
      return;
    }
    const key = minorKey(v);
    const prev = shipped.get(key);

    if (!prev || date < (prev.date as number)) {
      shipped.set(key, {
        key, maj: v.maj, min: v.min, date, inProgress: false, start: null, end: date, cycleDays: null
      });
    }
  });
  const out = [...shipped.values()].sort(compare);
  const last = out[out.length - 1];
  const cache = new Map<string, ReleaseVersion | null>();
  let next: ReleaseVersion | null = null;

  h.items.forEach((it) => {
    if (it.closed === null || (strict ? false : it.status !== 'c' && it.status !== 'm')) {
      return;
    }
    let v = cache.get(it.milestone);

    if (v === undefined) {
      v = releaseVersion(it.milestone);
      cache.set(it.milestone, v);
    }
    if (v && (!strict || v.patch === 0) && (!last || compare(v, last) > 0) && (!next || compare(v, next) < 0)) {
      next = v;
    }
  });
  if (next) {
    const { maj, min } = next as ReleaseVersion;

    out.push({
      key: minorKey({ maj, min }), maj, min, date: null, inProgress: true, start: null, end: h.today, cycleDays: null
    });
  }
  out.forEach((m, i) => {
    m.start = out[i - 1]?.date ?? null;
    m.cycleDays = m.start === null ? null : m.end - m.start;
  });

  return out;
}
