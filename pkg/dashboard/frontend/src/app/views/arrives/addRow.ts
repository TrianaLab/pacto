// #706 W3 P2: an Add-list row is one line: the name, which is its accessible name, and at most one chip. The chip is the
// short state of a muted entry (not available to you, not offered yet), "added" for an offering the service already
// uses (a click opens that block, never a second copy), else what it is (its interface family). A group shows
// ROW_PAGE rows at a time, more on request.
export const ROW_PAGE = 50;
export const chipOf = (muted: string | undefined, added: boolean, kind = '') => (muted ? muted.split(':')[0].trim() : added ? 'added' : kind);
export const pageOf = <T>(rows: readonly T[], shown: number | undefined) => rows.slice(0, shown ?? ROW_PAGE);
