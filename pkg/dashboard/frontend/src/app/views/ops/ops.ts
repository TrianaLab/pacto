// The ops area's logic (#600, phase M9): helpers the Metrics, run records, Audit log and Data sources pages share.
import type { components } from '../../../lib/generated/schema';
export type { Stats, StatsRecords, RunRecord, AuditPage, AuditEvent } from '../../data/api/ops.ts';

type Bucket = components['schemas']['StatsBucket'];

// The label under each bucket, newest last: weeks for weekly buckets, days for daily ones.
export function bucketLabels(B: Bucket[]): string[] {
  const n = B.length;
  const weekly = B.some((b) => b.days >= 7);
  return B.map((_, i) => (weekly ? (i === n - 1 ? 'This week' : `${n - 1 - i}w ago`) : i === n - 1 ? 'Today' : `${n - 1 - i}d ago`));
}

// Seconds as hours, one decimal under ten.
export const hours = (s: number) => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };

// The mockup's ago(): how long since an ISO time, in the largest whole unit.
export function ago(iso?: string, now = Date.now()): string {
  if (!iso) return 'never';
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  return s < 60 ? `${s}s ago` : s < 3600 ? `${Math.floor(s / 60)}m ago` : s < 86400 ? `${Math.floor(s / 3600)}h ago` : `${Math.floor(s / 86400)}d ago`;
}

// A run record's gate verdict as the mockup's status word key.
export const verdictTone = (v?: string) => (v === 'clear' ? 'ok' : v === 'blocked' ? 'err' : 'unknown');
