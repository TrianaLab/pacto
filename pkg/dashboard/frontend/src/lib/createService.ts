/**
 * The words, links and request body of the Create service panel (515-S6): which
 * refusal sits at which field, the bounds of an offering field, the offering values a
 * person typed as the typed request, and where a signing login comes back to. Pure,
 * so the panel only draws.
 */

// The contract schema's service.name and owner.team patterns; a namespace is a DNS label.
const NAME = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/;
const TEAM = /^[a-zA-Z0-9._/-]+$/;

/** createFieldError is the first essential field that is wrong, and why; field ''
 *  when the plan may be asked for. */
export function createFieldError(name: string, owner: string, namespace: string): { field: '' | 'name' | 'owner' | 'namespace'; message: string } {
  if (!name) return { field: 'name', message: 'Name the new service' };
  if (name.length > 63 || !NAME.test(name)) return { field: 'name', message: 'A service name uses lower-case letters, digits and dashes, at most 63' };
  if (owner && (owner.length > 253 || !TEAM.test(owner))) return { field: 'owner', message: 'A team uses letters, digits, dots, dashes, underscores and slashes' };
  if (!namespace) return { field: 'namespace', message: 'Name the namespace you create the service in' };
  if (namespace.length > 63 || !NAME.test(namespace)) return { field: 'namespace', message: 'A namespace uses lower-case letters, digits and dashes, at most 63' };
  return { field: '', message: '' };
}

/** templateVariables reads the golden path's template variables as typed, one name=value a line: a value that reads
 *  as JSON (3, true, "x") keeps its type, anything else is text. undefined when none is set; a line with no name
 *  comes back as the error. */
export function templateVariables(text: string): { values?: Record<string, unknown>; error?: string } {
  const values: Record<string, unknown> = {};
  for (const raw of text.split('\n')) {
    const line = raw.trim();
    if (!line) continue;
    const i = line.indexOf('=');
    const k = i > 0 ? line.slice(0, i).trim() : '';
    if (!k) return { error: `Write each template variable as name=value: ${line}` };
    const v = line.slice(i + 1).trim();
    try { values[k] = JSON.parse(v); } catch { values[k] = v; }
  }
  return Object.keys(values).length ? { values } : {};
}
