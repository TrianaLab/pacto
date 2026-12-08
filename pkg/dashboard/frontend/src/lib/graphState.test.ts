import { describe, it, expect } from 'vitest';
import { differenceLabel } from './graphState.ts';

describe('difference vocabulary (backend-authoritative, never color-only)', () => {
  it('gives every difference a distinct text label', () => {
    const labels = ['matched', 'expected-not-observed', 'observed-not-expected', 'insufficient'].map(differenceLabel);
    expect(new Set(labels).size).toBe(4); // all distinct
    expect(labels.every((l) => l.length > 0)).toBe(true);
  });
    // An inferred-only edge has no difference on the wire; it reads as inferred, never blank.

  // A call a source saw where one end has no contract reads as runtime, never as configuration.

  // The two attention states are NOT interchangeable, and a second copy of this
  // mapping in entityLabels.ts had them swapped: undeclared runtime traffic is the
  // thing to act on (warn), a declared edge nobody witnessed is only informational
  // (info) -- silence is not proof it is unused. The cytoscape stylesheet
  // (lib/graph.ts) paints edges from these same two tones.
    // IdentityBadge draws its pill border whether or not there is a label, so an
  // unrecognised wire value must print as itself rather than as an empty box.
  it('prints an unrecognised difference instead of a blank badge', () => {
    expect(differenceLabel('teleported')).toBe('teleported');
    expect(differenceLabel(undefined)).toBe('Unknown');
  });
});

