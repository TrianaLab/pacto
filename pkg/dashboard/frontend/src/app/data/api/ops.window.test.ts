// R9-02 (RC13): the window is kept across the Metrics tabs; This month on the Cost lens reads the last 30 days, said so
import { it, expect } from 'vitest';
import { costWindow, costMonthSaid } from './ops.ts';
it('This month stays on the Cost lens as the 30 days that hold it, said in words', () => {
  expect(costWindow('month')).toBe('30d');
  expect(costMonthSaid('month')).toMatch(/last 30 days/);
  expect([costWindow('7'), costWindow(null), costMonthSaid('7')]).toEqual(['7d', '90d', '']);
});

// the Audit log's figures (audit.events and its parts) are taken over the very read the page lists: its query as get-audit's
// query string, keys sorted, lists comma-joined, the page and cursor left out
import { auditFilters } from './ops.ts';
it('names the Audit log read as one stable query string', () => {
  expect(auditFilters({ action: ['promoted', 'approved'], since: '2026-01-01T00:00:00.000Z', limit: 50, cursor: 'x', match: '', scope: 'teams', teams: 'team:a' } as never))
    .toBe('action=promoted%2Capproved&scope=teams&since=2026-01-01T00%3A00%3A00.000Z&teams=team%3Aa');
  expect(auditFilters({})).toBe('');
});
