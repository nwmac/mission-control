import { Item } from './history';

export interface Person {
  login: string;
  opened: number;
  closedBySelf: number;
  closedByOthers: number;
  open: number;
  selfRate: number;
  openRate: number;
  /** Closed fewer than half of the issues they opened */
  underHalf: boolean;
}

/** Issues opened since `from`, by who opened them and what became of them. Most opened first. */
export function people(items: Item[], from: number): Person[] {
  const out = new Map<string, Person>();

  items.forEach((it) => {
    if (it.isPr || !it.author || it.created < from) {
      return;
    }
    const p = out.get(it.author) ?? {
      login: it.author, opened: 0, closedBySelf: 0, closedByOthers: 0, open: 0, selfRate: 0, openRate: 0, underHalf: false
    };

    p.opened++;
    if (it.closed === null) {
      p.open++;
    } else if (it.closer === it.author) {
      p.closedBySelf++;
    } else {
      p.closedByOthers++;
    }
    out.set(it.author, p);
  });

  return [...out.values()].map((p) => ({
    ...p, selfRate: p.closedBySelf / p.opened, openRate: p.open / p.opened, underHalf: p.closedBySelf * 2 < p.opened
  })).sort((a, b) => b.opened - a.opened);
}
