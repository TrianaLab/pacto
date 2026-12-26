// The new environment entry's one option set (unified audit round 9, R9-08, RC69): what each mode of EnvCreate offers and
// checks. R12-31 (RC69): create (+ New environment) and insert (a ladder's +) are two doors into one form and offer the
// same lifetimes; the form says that a temporary environment is no step on the path, where the path field goes; reuse (Use it here) adds an environment that exists, so its taken name is no
// refusal; edit changes a temporary environment that exists. envModes.test.ts walks every mode x option. Pure.
export type EnvMode = 'create' | 'insert' | 'reuse' | 'edit';
export type Lifetime = 'persistent' | 'temporary';
export type EnvOptions = { lifetimes: Lifetime[]; uniqueName: boolean };
const OPTIONS: Record<EnvMode, EnvOptions> = {
  create: { lifetimes: ['persistent', 'temporary'], uniqueName: true },
  insert: { lifetimes: ['persistent', 'temporary'], uniqueName: true },
  reuse: { lifetimes: ['persistent'], uniqueName: false },
  edit: { lifetimes: ['temporary'], uniqueName: false },
};
export const ENV_MODES = Object.keys(OPTIONS) as EnvMode[];
export const envModeOptions = (m: EnvMode): EnvOptions => OPTIONS[m];
