/** Up to two initials for a project badge: "Rancher Dashboard" -> "RD", "fleet" -> "FL". */
export function initials(name: string): string {
  const words = name.trim().split(/[\s_-]+/).filter(Boolean);

  if (words.length >= 2) {
    return (words[0][0] + words[1][0]).toUpperCase();
  }

  return (words[0] || '?').slice(0, 2).toUpperCase();
}

/** 1234 -> "1.2K" */
export function compactNumber(n: number): string {
  return new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(n);
}

/** "3 days ago" / "in 2 hours"; empty string for a missing or zero date. */
export function relativeTime(iso: string | undefined, now: Date = new Date()): string {
  if (!iso) {
    return '';
  }
  const then = new Date(iso);

  if (isNaN(then.getTime()) || then.getUTCFullYear() < 2000) {
    return '';
  }

  const seconds = Math.round((then.getTime() - now.getTime()) / 1000);
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 31536000], ['month', 2592000], ['week', 604800], ['day', 86400], ['hour', 3600], ['minute', 60],
  ];
  const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) {
      return rtf.format(Math.round(seconds / size), unit);
    }
  }

  return rtf.format(seconds, 'second');
}

/** "16 Dec 2026" */
export function shortDate(iso: string | undefined): string {
  if (!iso) {
    return '';
  }
  const d = new Date(iso);

  return isNaN(d.getTime()) ? '' : d.toLocaleDateString(undefined, {
    day: 'numeric', month: 'short', year: 'numeric'
  });
}

/**
 * Release and schedule dates are calendar dates held as UTC midnight, so format them in
 * UTC: otherwise viewers west of Greenwich see the day before.
 */
export function calendarDate(d: string | Date | undefined, style: 'full' | 'day' | 'weekday' | 'long' = 'full'): string {
  const date = d ? new Date(d) : undefined;

  if (!date || isNaN(date.getTime())) {
    return '';
  }

  return date.toLocaleDateString(undefined, {
    timeZone: 'UTC',
    day:      'numeric',
    month:    'short',
    ...(style === 'full' || style === 'long' ? { year: 'numeric' } : {}),
    ...(style === 'weekday' || style === 'long' ? { weekday: 'short' } : {}),
  });
}
