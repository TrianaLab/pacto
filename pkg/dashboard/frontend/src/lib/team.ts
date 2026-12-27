// ── the one identity record of a team (unified audit round 3, M6, RC38) ──
// A team is read under one key whatever spelling names it (team-bookings, team bookings, team/commerce, Team Bookings,
// payments-team, team:payments). RC38: the one client team normaliser, held to pkg/contract TeamName by
// team-name.golden.test.ts over the table both read; TestNoLocalTeamTrim fails a team trim written anywhere else.
export const teamKey = (t: string): string => t.trim().toLowerCase().replace(/^(?:team[-/:\s]+)+/, '').replace(/(?:[-/\s]+team)+$/, '').replace(/\s+/g, '-');
