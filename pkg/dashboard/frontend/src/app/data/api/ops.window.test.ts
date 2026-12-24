// R9-02 (RC13): the window is kept across the Metrics tabs; This month on the Cost lens reads the last 30 days, said so
import { it, expect } from 'vitest';
import { costWindow, costMonthSaid } from './ops.ts';
it('This month stays on the Cost lens as the 30 days that hold it, said in words', () => {
  expect(costWindow('month')).toBe('30d');
  expect(costMonthSaid('month')).toMatch(/last 30 days/);
  expect([costWindow('7'), costWindow(null), costMonthSaid('7')]).toEqual(['7d', '90d', '']);
});
