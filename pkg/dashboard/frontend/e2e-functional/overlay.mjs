// A control under an overlay the route itself opens (the drill of home-drill, the accept dialog of offering-accept) is not
// reachable by design while that overlay is open, and a row re-rendered between listing and exercising is not a control
// that failed: crawl.mjs files no finding for either, and asym.mjs counts neither as a control the page draws.
export const UNREACHABLE = /covered by .* in #(drill-root|dlg-root)|covered by div\.drawer|vanished before/;

// self-check: the errors the crawler writes for each case match, a plain failure does not
for (const e of ['cannot click: covered by div.drawer', 'cannot click: covered by div.dlg in #dlg-root', 'vanished before it was exercised']) if (!UNREACHABLE.test(e)) throw new Error(`overlay.mjs: ${e} is not read as unreachable`);
if (UNREACHABLE.test('cannot click: covered by span.tip in #app')) throw new Error('overlay.mjs: a control covered on the page is read as unreachable');
