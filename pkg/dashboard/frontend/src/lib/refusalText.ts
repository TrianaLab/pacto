// The one person form of a served refusal (R6-14 rule 1.3, W28 RC22, r5-c copy-lint): the server words a refusal or a
// finding for the CLI and MCP too, so its message may end on what it adds for an agent (a pacto block get call, its MCP
// form, a pinned oci:// reference) or name a command or a snake_case key. A person reads none of that. lib/api.ts unwrap
// puts every {code, message} an answer carries through personMessage, so no renderer (kit/Refusal, SchemaForm, a field's
// message, a plan row) can draw the agent's words; the command itself stays in the refusal's cli, behind Code.

// withoutAgentHints: the message without what the server adds for an agent; the field to fill in stays
export const withoutAgentHints = (m: string) => m
  .replace(/;\s*the adapter's fields and their values:[^;]*?(?=;\s*also\b|$)/, '')
  // the parameters hint a next step ends with (refusal.ParamsHint: "; pacto block get <ref> --detail input_schema lists the parameters")
  .replace(/;\s*pacto block get \S+ --detail \S+[^;]*/g, '')
  .replace(/\s*\(pacto_[a-z_]+\s*\{[^}]*\}\)/g, '')
  .replace(/\boci:\/\/[^\s,;)]+/g, 'the block');

// a command the message still names (pacto, a command, its subcommand, its arguments and flags) reads as the CLI; its
// exact form is the refusal's served cli. A lower-case pacto followed by a word is always the command: the product is Pacto,
// and a reference or a file (ghcr.io/trianalab/pacto/…, pacto.yaml) is no word after a space.
const SUB = 'get|plan|publish|list|test|starter|status|explain|propose|approve|search|scan|pins|generate|offerings|record|helm|undo|types|trust|ladder|candidates|lifecycle|preview|drafts|config|affected|run|install|init|sign|verify|send|serve|update|usage|versions|history|entity|entities|map|reconcile|cancel|confirm|snapshot|stats|targets|probe';
const ARG = String.raw`(?: (?:<[^>]+>|the block|-{1,2}[a-z][\w-]*(?:[= ](?!-)(?:<[^>]+>|[^\s;,]+))?))*`;
const CLI = new RegExp(String.raw`(?<![\w/.-])\`?pacto [a-z][a-z-]*(?: (?:${SUB})\b)?${ARG}\`?`, 'g');
// a snake_case key or enum (input_schema, not_affected) in words; a path, a file or a reference keeps its form
const SNAKE = /(?<![\w./:@-])[a-z]+_[a-z]+(?:_[a-z]+)*(?![\w./-])/g;

// a refusal code a served line starts a clause with (the plan's "The conflict: ReasonRequired: reason: …", its conflicts):
// the code is the refusal's data-code, never its words; the words after it stay. A brand in camel case (GitHub: …) is a name
const RAW_CODE = /(?<![\w./:@-])(?!(?:GitHub|GitLab|JavaScript|TypeScript|PagerDuty|OpenTelemetry):)[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+: /g;

export const personMessage = (m: string) => withoutAgentHints(m).replace(RAW_CODE, '').replace(CLI, 'the CLI').replace(SNAKE, (w) => w.replace(/_/g, ' '));

// the lines an answer serves for a person to read beside its refusals (a plan's next steps and its conflicts, each a
// "Code: message" the server words for the CLI too): the same person form as a refusal's message
const PERSON_LINES = new Set(['next', 'conflicts']);
// personForm: every {code, message} inside an answer, at any depth, in its person form, and every person line (in place:
// the answer is a fresh parse)
export function personForm<T>(v: T): T {
  const stack: unknown[] = [v];
  while (stack.length) {
    const o = stack.pop();
    if (!o || typeof o !== 'object') continue;
    if (Array.isArray(o)) { for (const x of o) if (x && typeof x === 'object') stack.push(x); continue; }
    const r = o as Record<string, unknown>;
    if (typeof r.code === 'string' && typeof r.message === 'string') r.message = personMessage(r.message);
    for (const k in r) { const x = r[k]; if (PERSON_LINES.has(k) && Array.isArray(x)) x.forEach((l, i) => { if (typeof l === 'string') x[i] = personMessage(l); }); if (x && typeof x === 'object') stack.push(x); }
  }
  return v;
}
