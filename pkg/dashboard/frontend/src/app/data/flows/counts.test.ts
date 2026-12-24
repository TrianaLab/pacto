// R6-04 (RC12), the property: the count sentence counts the scope the grid shows; under a filter it never counts the
// whole catalog
import { it, expect } from 'vitest';
import { offeringsInSaid } from '../figures.ts';

it('under a filter it says what the filter keeps, and names the filter', () => {
  expect(offeringsInSaid(2, 1, 'cache')).toBe('In cache, you can add 1 of the 2 offerings the platform offers; the rest are under Not available to you.');
  expect(offeringsInSaid(0, 0, 'cache')).toBe('The platform offers nothing in cache yet.');
});
