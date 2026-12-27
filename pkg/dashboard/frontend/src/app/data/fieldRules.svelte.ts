// The field rules' bounds (R15-forms): served by GET /api/field-rules (pkg/validation, pkg/k8sname, pkg/delivery and each
// source type's schema), never a copy kept here. A form states them as native hints (a schema pattern, a maxlength, a
// date picker's last day, a field's label); the verdict on a value is always the server's (POST /api/field-check).
// fieldRules() is null until the answer lands, so a hint is simply absent meanwhile; a failed read is asked again on the
// next call.
import { api, type FieldRules } from '../../lib/api.ts';
import { onClear } from './core.ts';

let rules = $state<FieldRules | null>(null);
let asked: Promise<void> | null = null;
export const fieldRules = (): FieldRules | null => {
  if (!asked) { const p: Promise<void> = api.fieldRules().then((r) => { if (asked === p) rules = r; }, () => { if (asked === p) asked = null; }); asked = p; }
  return rules;
};
// srcLabel: the label a source type's schema gives a field (its title), the words every refusal about it names; the key
// itself until the rules land
export const srcLabel = (type: string, key: string): string => fieldRules()?.sourceFields?.[type]?.[key]?.title ?? key;
// a test starting over (resetCore) asks again; the bounds never change with a snapshot
onClear((hard) => { if (hard) { rules = null; asked = null; } });
