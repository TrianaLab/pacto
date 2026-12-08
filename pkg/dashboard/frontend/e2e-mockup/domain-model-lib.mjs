// The enum-shape rules domain-model-test.mjs and its real-build half (domain-model-test.real.mjs) share.
// enum-shape: every value a user writes in YAML/JSON is an identifier (lowerCamelCase, no spaces); human wording lives in a label.
// Not identifiers at all, so out of scope: URLs, object refs (namespace/name[:key]), numbers, versions, durations, <placeholders>.
export const NOT_IDENT = /^(https?:\/\/|oci:\/\/|\/|<|\$\{)|^[a-z0-9.-]+\/[\w./-]+(:\w+)?$|^\d[\d.]*[a-zA-Z]*$/;
// allow_upstream: values that mirror an upstream API keep its spelling. Keep this list explicit and small.
export const UPSTREAM = new Set([
  'Orphan', 'Delete', // Crossplane deletionPolicy
  'Observe', // Crossplane managementPolicies
  'IfNotPresent', 'Always', 'Never', 'ClusterIP', 'NodePort', 'LoadBalancer', 'Container', 'Pod', 'PersistentVolumeClaim', // Kubernetes (LimitRange types too)
  'B_Standard_B1ms', 'GP_Standard_D2s_v3', // Azure Database for PostgreSQL SKUs
  'ECDSA', 'RSA', // cert-manager privateKey.algorithm
  'A', 'CNAME', // DNS record types (external-dns)
  'EUR', 'USD', 'GBP', // ISO 4217 currency codes (OpenCost)
]);
export const badValue = (v, re, upstream = true) => { v = String(v).trim(); if (v === '') return null; if (/\s/.test(v)) return 'has a space'; if (/^idp$/i.test(v)) return 'says idp (the word is platform)';
  if (NOT_IDENT.test(v) || (upstream && UPSTREAM.has(v))) return null; return re.test(v) ? null : 'is not lowerCamelCase'; };
// Scan a Code view (YAML, flow maps, JSON, CLI flags) for values of enum keys. keys: Set of field names (last dotted segment, lowerCamelCase).
export function codeEnumHits(text, keys, re, upstream) {
  const hits = []; const camel = (k) => k.replace(/-([a-z])/g, (m, c) => c.toUpperCase()); const unq = (x) => x.trim().replace(/^(['"])(.*)\1$/, '$2');
  const vals = (raw) => { raw = raw.replace(/\s+#.*$/, '').trim(); return raw.startsWith('[') ? raw.replace(/^\[|\]$/g, '').split(',').map(unq) : [unq(raw)]; };
  const take = (k, raw) => { const key = camel(k.split('.').pop()); if (key === 'idp') hits.push(`key ${k} says idp (the key is platform)`); if (!keys.has(key)) return; for (const v of vals(raw)) { const why = badValue(v, re, upstream); if (why) hits.push(`${k}: "${v}" ${why}`); } };
  for (const line of text.split('\n')) { let m;
    if ((m = line.match(/^\s*-?\s*([A-Za-z][\w.-]*):\s*(\S.*)$/)) && !/^[{]/.test(m[2])) take(m[1], m[2]); else if (m = line.match(/^\s*-?\s*([A-Za-z][\w.-]*):\s*$/)) take(m[1], '');
    for (const f of line.matchAll(/[{,]\s*"?([A-Za-z][\w.-]*)"?:\s*("[^"]*"|'[^']*'|\[[^\]]*\]|[^,}\]]+)/g)) take(f[1], f[2]);
    for (const f of line.matchAll(/--([a-z][\w-]*)[= ]('[^']*'|"[^"]*"|[^\s\\'"]+)/g)) take(f[1], f[2]); }
  return [...new Set(hits)];
}
{ // proof: the rule catches the old values, in a field model and in a rendered Code view, and passes their identifiers
  const re = new RegExp('^[a-z][a-zA-Z0-9.-]*$'), K = new Set(['scope', 'readAs']);
  console.assert(badValue('whole cluster', re) === 'has a space' && badValue('wholeCluster', re) === null && badValue('IfNotPresent', re) === null && badValue('IfNotPresent', re, false), 'enum-shape classifier');
  console.assert(codeEnumHits('spec:\n  scope: "whole cluster"\n  readAs: federatedIdentity', K, re).length === 1 && codeEnumHits('pacto x --scope \'one namespace\'', K, re).length === 1 && codeEnumHits('scope: wholeCluster', K, re).length === 0, 'enum-shape Code scan');
  if (badValue('whole cluster', re) !== 'has a space' || codeEnumHits('scope: "whole cluster"', K, re).length !== 1) throw new Error('enum-shape self-check failed');
}
