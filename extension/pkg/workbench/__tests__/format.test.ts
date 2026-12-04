import { compactNumber, initials, relativeTime, shortDate } from '../utils/format';

describe('format helpers', () => {
  it('builds initials', () => {
    expect(initials('Rancher Dashboard')).toBe('RD');
    expect(initials('ui-plugin-examples')).toBe('UP');
    expect(initials('fleet')).toBe('FL');
    expect(initials('  ')).toBe('?');
  });

  it('formats relative times', () => {
    const now = new Date('2026-11-20T12:00:00Z');

    expect(relativeTime('2026-11-17T12:00:00Z', now)).toMatch(/3 days ago/);
    expect(relativeTime('2026-11-20T10:00:00Z', now)).toMatch(/2 hours ago/);
    expect(relativeTime('', now)).toBe('');
    expect(relativeTime('0001-01-01T00:00:00Z', now)).toBe('');
  });

  it('formats numbers and dates', () => {
    expect(compactNumber(1234)).toMatch(/^1\.2\s?k$/i);
    expect(shortDate('not a date')).toBe('');
  });
});
