// M3 (unified audit round 3, RC05): one validation result per form drives its message, every action that uses the input
// and its Review. The lint: a component that builds a validation result or draws a <form> registers use:form; the action
// test: a refusing result disables every consuming control, names the field beside it and stops the submit.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { validation, form } from './validation.ts';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));
// other lanes' forms, each moving to use:form; this list only shrinks (a file leaves it once it registers use:form)
const HAND_OFF = new Set(['views/arrives/ImplEdit.svelte', 'views/ops/AudSaved.svelte']);

it('every form registers use:form with its one validation result', () => {
  // a form a person fills to change something: it builds a validation result, or its <form> leads to a write (the one
  // write path, a ChangeFlow, a sign-in); a search, jump or compare box changes nothing and is no such form
  const isForm = (s: string) => /\bvalidation\(/.test(s) || (/<form\b/.test(s) && /\bsend\(|\bwrite\(|<ChangeFlow|signInWithToken/.test(s));
  const bad = files.filter((f) => isForm(f.src) && !/use:form=\{/.test(f.src) && !HAND_OFF.has(f.rel)).map((f) => f.rel);
  expect(bad, "register use:form={result} (kit/validation.ts form) on the form's element").toEqual([]);
  for (const h of HAND_OFF) expect(/use:form=\{/.test(files.find((f) => f.rel === h)?.src ?? 'use:form={'), `${h} registers use:form now: take it off HAND_OFF`).toBe(false);
});

it('a refusing result disables every consuming control, names the field beside it and stops the submit', () => {
  const el = document.createElement('form');
  el.innerHTML = '<input data-field="name"><button type="button" data-form-uses>Copy</button><a href="#/x" data-form-uses>Continue</a><button type="submit">Add</button>';
  document.body.append(el);
  const bad = validation([['name', true, 'Give it a name.']]);
  const a = form(el, bad);
  const [copy, cont, add] = [el.querySelector('button[data-form-uses]') as HTMLButtonElement, el.querySelector('a') as HTMLAnchorElement, el.querySelector('button[type=submit]') as HTMLButtonElement];
  expect([copy.disabled, add.disabled, cont.getAttribute('aria-disabled')]).toEqual([true, true, 'true']);
  const why = el.querySelector('[data-form-why]')!;
  expect(why.textContent).toBe('Give it a name.');
  expect(copy.getAttribute('aria-describedby')).toBe(why.id);
  // the field reads invalid only once it was left or an action was tried, never on arrival
  expect(el.querySelector('[data-field="name"]')!.hasAttribute('aria-invalid')).toBe(false);
  el.querySelector('[data-field="name"]')!.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
  expect(el.querySelector('[data-field="name"]')!.getAttribute('aria-invalid')).toBe('true');
  let sent = false; el.addEventListener('submit', (e) => { e.preventDefault(); sent = true; });
  el.dispatchEvent(new Event('submit', { cancelable: true }));
  expect(sent).toBe(false);
  a.update(validation([]));
  expect([copy.disabled, add.disabled, cont.hasAttribute('aria-disabled'), !!el.querySelector('[data-form-why]')]).toEqual([false, false, false, false]);
  a.destroy(); el.remove();
});

// R6-19 (RC05), the class: every reason a record keeps (a field bound to reason or why) reads the one reason rule
// (validation.ts reasonWhy) inside its form's one validation result, so no form accepts a one-character reason
it('every reason input reads reasonWhy in its validation result', () => {
  const reasons = files.filter((f) => /<(textarea|input)\b[^>]*bind:value=\{(reason|why)\}/.test(f.src));
  expect(reasons.length, 'the detector sees the reason inputs').toBeGreaterThan(0);
  expect(reasons.filter((f) => !/reasonWhy\(/.test(f.src) || !/use:form=\{/.test(f.src)).map((f) => f.rel)).toEqual([]);
});

// R14-36 (RC05): one rule per field type. A Kubernetes name (a cluster, a data source, an environment, a team) is held to
// the 63 characters the server holds it to by kit/validation.ts alone (NAME_PATTERN, validName, nameWhy): no other file
// writes the name pattern again, so no form accepts an 83-character Argo CD name while another stops at 63.
it('no file but kit/validation.ts writes the Kubernetes name rule (R14-36)', () => {
  const walkAll = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walkAll(join(dir, e.name)) : /\.(svelte|ts)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(dir, e.name)] : []));
  const K8S_NAME = /\/\^\[a-z0-9\]\(\[-a-z0-9\]|'\^\[a-z0-9\]\(\[-a-z0-9\]\{0,61\}/;
  const bad = walkAll(APP).filter((f) => !f.endsWith('kit/validation.ts') && K8S_NAME.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
  expect(bad, 'import NAME_PATTERN, validName or nameWhy from kit/validation.ts').toEqual([]);
});
