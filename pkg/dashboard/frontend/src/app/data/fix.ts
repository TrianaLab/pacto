// The contract line a Fix changes (#600 M16 phase 6): a finding Pacto can fix in place names the dependency, the one line
// of the contract it sets (dependencies.<name>.compatibility, a lifecycle edit path), what it reads now and the range that
// fixes it. Any other finding has no line Pacto changes from here yet: the Fix says what to do and asks an agent. Pure.
import type { ProductAttentionList } from '../../lib/api.ts';
import { svcOf } from './api/findings.ts';

type AttRaw = NonNullable<ProductAttentionList['items']>[number];
export type FixLine = { svc: string; dep: string; path: string; from: string; to: string };

// the range that also takes version v: the major it starts ('^17.0.0' for 17.0.0), after what the contract accepts now
const widen = (from: string, v: string) => { const m = v.match(/^v?(\d+)\./); const r = m ? `^${m[1]}.0.0` : v; return from ? `${from} || ${r}` : r; };

export function fixLineOf(it: AttRaw): FixLine | null {
  const dep = it.provider?.label, svc = svcOf(it);
  if (!dep || !svc) return null;
  const v = it.code === 'SUCCESSOR_OUT_OF_RANGE' ? it.successor : it.category === 'out-of-range' ? it.providerVersions?.[0] : undefined;
  if (!v) return null;
  const from = it.accepts ?? '';
  return { svc, dep, path: `dependencies.${dep}.compatibility`, from, to: widen(from, v) };
}

// the line as the contract holds it, under its dependency
export const lineText = (f: Pick<FixLine, 'dep' | 'from'>) => `dependencies:\n  - name: ${f.dep}\n    compatibility: ${f.from || '(none)'}`;
