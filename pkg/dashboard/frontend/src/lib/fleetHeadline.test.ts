import { describe, it, expect } from 'vitest';
import { matchOfCoverage } from './fleetHeadline.ts';

describe('the fleet figures (509-S12)', () => {
  const cm = (sm: number, seo: number, soo: number, si: number, dm = 0, deo = 0, doo = 0, di = 0) => ({
    servicesMatched: sm, servicesExpectedOnly: seo, servicesObservedOnly: soo, servicesInsufficient: si,
    dependenciesMatched: dm, dependenciesExpectedOnly: deo, dependenciesObservedOnly: doo, dependenciesInsufficient: di,
  });

  it('reads a coverage record like the server: matched over observable, observable over all, rounded down', () => {
    expect(matchOfCoverage(cm(5, 1, 1, 2, 1, 0, 1, 0))).toMatchObject({ percent: 66, coverage: 81 });
    expect(matchOfCoverage(null)).toBeNull();
  });

  });
