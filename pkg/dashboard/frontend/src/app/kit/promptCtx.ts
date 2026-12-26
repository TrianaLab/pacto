// promptCtx: the signed-in person, asOf and completeness the data layer gives every agent prompt (kit/prompts.ts reads
// it). Its own module, so the shell writes it without loading the prompts, which load with the first prompt shown.
export const promptCtx = { actor: '', asOf: '', completeness: '' };
