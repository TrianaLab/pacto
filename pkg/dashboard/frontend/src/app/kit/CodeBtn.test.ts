// One Code entry per page (#600 M16 phase 13e): the Code view opens only from kit/CodeBtn, and only PageHeader draws
// CodeBtn, so no view grows a second Code button or a Form | Code switch of its own (Settings > Advanced once had one).
// The service builder draws its own header in place of the page's (the edit mode of a service page) and the shared Code
// button of the block it shows.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(svelte|ts)$/.test(p) && !/\.test\.ts$/.test(p) ? [p] : []; });
// read once at import, so a loaded runner's file reads never count against one test's timeout
const sources = files(SRC).map((p) => [relative(SRC, p), readFileSync(p, 'utf8')] as const);
const where = (re: RegExp) => sources.filter(([, text]) => re.test(text)).map(([p]) => p).sort();

describe('kit CodeBtn', () => {
  it('is the one place that opens the Code view', () => {
    expect(where(/openDialog\(\{\s*kind:\s*'code'/)).toEqual(['app/kit/CodeBtn.svelte']);
  });
  it('is drawn by the page header only, and by the builder that replaces it', () => {
    expect(where(/import CodeBtn from/)).toEqual(['app/PageHeader.svelte', 'app/views/arrives/ServiceBuilder.svelte']);
  });
  it('leaves no other Code button or Form | Code switch in a view', () => {
    expect(where(/>\s*(?:<span[^>]*>\{'\{ \}'\}<\/span>\s*)?Code<\/button>|data-fc=/)).toEqual(['app/kit/CodeBtn.svelte']);
  });
});
