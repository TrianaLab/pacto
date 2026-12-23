// The one name index (RC68): every existence or duplicate check (a new environment's name, a route's object, a connect
// form's name) compares exact identities through here. A near miss (staging-2, staging-eu, stagingx, prod-3) is a
// different object and never reads as a duplicate. Names compare case-insensitively, trimmed: Kubernetes names are
// lowercase, so "Staging" can only mean staging.
export const nameKey = (v: string): string => v.trim().toLowerCase();
export const sameName = (a: string, b: string): boolean => !!nameKey(a) && nameKey(a) === nameKey(b);
// findByName: the one entry of list whose name is exactly v, or undefined
export function findByName<T>(list: readonly T[], v: string, name: (t: T) => string = (t) => (t as { name: string }).name): T | undefined {
  return list.find((t) => sameName(name(t), v));
}
export const exists = (names: Iterable<string>, v: string): boolean => [...names].some((n) => sameName(n, v));

// the registered fact (factRegistry.ts): an object exists only on an exact name match
import type { Fact } from './factRegistry.ts';
export const FACT: Fact = { id: 'name.exists', kind: 'name', selector: 'data/names.ts#exists', read: '', surfaces: ['data-dup'] };
