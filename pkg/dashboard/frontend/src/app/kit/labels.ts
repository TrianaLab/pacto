// A field's label in plain words, one rule for every form, review and draft title (SchemaForm re-exports it).
// the short names a person reads in capitals (cpuMillis reads "CPU", egressCIDRs "Egress CIDRs")
const ACRONYMS = new Set(['api', 'cpu', 'dns', 'gpu', 'http', 'https', 'id', 'ip', 'oidc', 'tls', 'ttl', 'ui', 'uri', 'url', 'wal']);
// network words a newcomer does not know, in plain ones (cold test 3, M24)
const PLAIN: Record<string, string> = { egress: 'outbound', ingress: 'inbound', cidrs: 'address ranges', cidr: 'address range' };
export function labelOf(k: string): string {
  const leaf = (k.split('.').pop() ?? k).replace(/(Gi|GiB|Mi|MiB|KiB|Millis|Minutes|Hours|Days|Seconds|Percent|Ratio|GB)$/, '');
  const ws = leaf.replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/[-_]/g, ' ').trim().split(/\s+/).filter(Boolean)
    .map((w) => PLAIN[w.toLowerCase()] ?? (ACRONYMS.has(w.toLowerCase()) ? w.toUpperCase() : /[A-Z].*[A-Z]/.test(w) ? w : w.toLowerCase()));
  const w = ws.join(' ');
  return w ? w[0].toUpperCase() + w.slice(1) : k;
}
// a label inside a sentence: its first letter small, unless it is a short name in capitals
export const inSentence = (l: string) => (/^[A-Z]{2}/.test(l) ? l : l[0].toLowerCase() + l.slice(1));
