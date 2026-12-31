import { describe, it, expect } from 'vitest';
import { envName, knowPlatform } from './envName.svelte.ts';

// U11 (RC10): one environment name everywhere, the platform map's
describe('envName', () => {
  it('writes the platform map name for a synonym, and leaves the rest as written', () => {
    expect(envName('production')).toBe('production');
    knowPlatform(['test', 'prod', 'prod-eu']);
    expect(envName('production')).toBe('prod');
    expect(envName('prod')).toBe('prod');
    expect(envName('staging')).toBe('staging');
    expect(envName('prod-eu')).toBe('prod-eu');
    knowPlatform(['production']);
    expect(envName('prod')).toBe('production');
  });
});
