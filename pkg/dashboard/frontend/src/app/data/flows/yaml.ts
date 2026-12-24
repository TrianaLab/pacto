// One YAML writer (R8-22, RC58): the Code view of an operation and Review and publish's Show the change write a document
// the same way, so a change a person reads as YAML is YAML, never one line of JSON.
// toYaml: v as YAML, keys as the server names them
export function toYaml(v: unknown, ind = ''): string {
  if (v === null || v === undefined) return 'null';
  if (Array.isArray(v)) return v.length ? v.map((x) => `\n${ind}- ${toYaml(x, ind + '  ').replace(/^\n\s*/, '')}`).join('') : '[]';
  if (typeof v === 'object') { const e = Object.entries(v as object).filter(([, x]) => x !== undefined && x !== '' && x !== null); return e.length ? e.map(([k, x]) => `\n${ind}${k}: ${toYaml(x, ind + '  ')}`.replace(/: \n/, ':\n')).join('') : '{}'; }
  return typeof v === 'string' && (/^[\s\-?:,[\]{}#&*!|>'"%@`]|: |\s#|\s$/.test(v) || /^(true|false|null|~|[-+.\d][\d.eE+-]*)$/i.test(v) || !v) ? JSON.stringify(v) : String(v);
}
