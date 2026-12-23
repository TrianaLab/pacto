// The class check of U14 (RC13) across every object page: each embeds the same Metrics and Audit log sections (kit/Metrics,
// kit/AuditSection), which open Metrics or the Audit log filtered to the object. A page left out names why.
import { describe, it, expect } from 'vitest';
import fs from 'fs';
import path from 'path';

const app = path.join(__dirname, '..', '..');
const pages = ['views/entity', 'views/offerings', 'views/delivery'].flatMap((d) => fs.readdirSync(path.join(app, d)).filter((f) => /^View.*\.svelte$/.test(f)).map((f) => `${d}/${f}`));
// pages with no run records of their own: the Audit log section alone
const NO_RECORDS: Record<string, string> = {
  'views/entity/ViewContract.svelte': 'a revision: its service page holds the run records',
  'views/entity/ViewExternal.svelte': 'an outside system has no run records',
  'views/entity/ViewInferred.svelte': 'a found service has no run records until it is declared',
  'views/offerings/ViewOffering.svelte': 'an offering keeps no run records; its consumers do',
  'views/offerings/ViewGoldenPath.svelte': 'a golden path keeps no run records',
};
// lists and flows, no one object: neither section
const NOT_AN_OBJECT: Record<string, string> = {
  'views/entity/ViewContributed.svelte': 'a contributed record shows its source document',
  'views/entity/ViewPerson.svelte': 'a person: their teams carry the sections',
  'views/entity/ViewTarget.svelte': 'a target: its Stage carries the sections',
  'views/offerings/ViewChooser.svelte': 'a chooser flow',
  'views/offerings/ViewOfferings.svelte': 'the catalog list',
  'views/offerings/ViewRequestResult.svelte': 'a request result',
  'views/offerings/ViewMyRequests.svelte': 'a list of the reader\'s requests, each opening its own page',
  'views/delivery/ViewDelivery.svelte': 'the delivery overview, which opens Metrics in its header',
};

describe('every object page embeds the Metrics and Audit log sections', () => {
  it.each(pages)('%s', (f) => {
    if (NOT_AN_OBJECT[f]) return;
    const src = fs.readFileSync(path.join(app, f), 'utf8');
    expect(src, 'the Audit log section').toMatch(/<AuditSection\b/);
    if (!NO_RECORDS[f]) expect(src, 'the Metrics section').toMatch(/<Metrics\b/);
  });
});
