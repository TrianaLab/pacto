/**
 * When this browser last opened the dashboard, before this page load: the line Home and
 * the change feed draw "new since your last visit" at. Read once and replaced by now, so
 * moving between pages keeps the same line. Empty on a first visit or in private mode.
 */
const KEY = 'pacto.lastVisit';

function swap(): string {
  try {
    const prev = localStorage.getItem(KEY) ?? '';
    localStorage.setItem(KEY, new Date().toISOString());
    return prev;
  } catch {
    return '';
  }
}

export const lastVisit = swap();

/** isNew says whether a change happened after the last visit; nothing is new on a first visit. */
export function isNew(at: string, since: string = lastVisit): boolean {
  return !!since && Date.parse(at) > Date.parse(since);
}
