

/**
 * Format an ISO timestamp with its time of day: "Jul 29, 2026, 14:03".
 * For lists ordered by time, where a date alone makes same-day rows look unordered.
 */
export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return '';
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  return new Date(t).toLocaleString('en-US', {
    year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  });
}

