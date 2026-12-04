import { dayToDate, Item, toDay } from './history';

export type Bucket = 'day' | 'week' | 'month';

export interface Flow { start: number; opened: number; closed: number; net: number }

/** First day of the bucket a day is in; weeks start on Monday. */
export function bucketStart(day: number, type: Bucket): number {
  if (type === 'week') {
    return day - ((day + 3) % 7); // day 0 was a Thursday
  }
  if (type === 'month') {
    const d = dayToDate(day);

    return toDay(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), 1)));
  }

  return day;
}

function nextBucket(start: number, type: Bucket): number {
  if (type === 'month') {
    const d = dayToDate(start);

    return toDay(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1)));
  }

  return start + (type === 'week' ? 7 : 1);
}

/** Opened and closed per bucket, from the one `from` is in to the one `today` is in. */
export function flow(items: Item[], type: Bucket, from: number, today: number): Flow[] {
  const out: Flow[] = [];
  const index = new Map<number, Flow>();

  for (let s = bucketStart(from, type); s <= today; s = nextBucket(s, type)) {
    const f = {
      start: s, opened: 0, closed: 0, net: 0
    };

    out.push(f);
    index.set(s, f);
  }
  items.forEach((it) => {
    const o = index.get(bucketStart(it.created, type));
    const c = it.closed === null ? undefined : index.get(bucketStart(it.closed, type));

    if (o) {
      o.opened++;
      o.net++;
    }
    if (c) {
      c.closed++;
      c.net--;
    }
  });

  return out;
}

/** How many were open at the end of each day from `from` to `today`. */
export function backlog(items: Item[], from: number, today: number): { day: number; open: number }[] {
  const change = new Map<number, number>();
  let open = 0;

  items.forEach((it) => {
    if (it.created <= today && (it.closed === null || it.closed > today)) {
      open++;
    }
    change.set(it.created, (change.get(it.created) ?? 0) + 1);
    if (it.closed !== null) {
      change.set(it.closed, (change.get(it.closed) ?? 0) - 1);
    }
  });
  const out: { day: number; open: number }[] = [];

  for (let d = today; d >= from; d--) {
    out.push({ day: d, open });
    open -= change.get(d) ?? 0;
  }

  return out.reverse();
}

/** First day that `months` before `today` covers; null for everything. */
export function monthsBefore(today: number, months: number): number {
  const d = dayToDate(today);

  // Same overflow rule as Date.setMonth: 31 March minus a month is 3 March
  return toDay(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() - months, d.getUTCDate())));
}
