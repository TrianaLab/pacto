// ── the one identity record of a team (unified audit round 3, M6, RC38) ──
// A team is read under one key whatever spelling names it (team-bookings, team bookings, team/commerce, Team Bookings,
// payments-team, team:payments). RC38: the one client team module, held to pkg/contract TeamName by
// team-name.golden.test.ts over the table both read; team.rule.test.ts fails a team trimmed, tested, keyed or compared
// anywhere else.
export const teamKey = (t: string): string => t.trim().toLowerCase().replace(/^(?:team[-/:\s]+|teams\/+)+/, '').replace(/(?:[-/\s]+team)+$/, '').replace(/\s+/g, '-');
// teamOwnerKey: the owner key of a team in any spelling (team:payments), the one way a page builds one
export const teamOwnerKey = (t: string): `team:${string}` => `team:${teamKey(t)}`;
// sameTeam: whether two team references (a label, a key, any spelling) name one team, the one team comparison
export const sameTeam = (a: string | null | undefined, b: string | null | undefined): boolean => !!a && !!b && !!teamKey(a) && teamKey(a) === teamKey(b);
// inTeamForm: whether a team is written in teamKey's one form already (payments, not payments-team), pkg/contract InTeamForm
export const inTeamForm = (t: string): boolean => teamKey(t) === t;
// sameOwner: whether two owner keys name one owner, the one owner comparison (pkg/contract SameOwnerKey): the same kind,
// and for a team the same team in any spelling (team:payments-team is team:payments), for a DRI the same value; two
// references that are no owner keys compare as written
export const sameOwner = (a: string | null | undefined, b: string | null | undefined): boolean => {
  if (!a || !b) return false;
  const ka = /^(team|dri):(.+)$/.exec(a), kb = /^(team|dri):(.+)$/.exec(b);
  if (!ka || !kb) return a === b;
  return ka[1] === kb[1] && (ka[1] === 'team' ? sameTeam(ka[2], kb[2]) : ka[2] === kb[2]);
};
// isTeamKey, isOwnerKey: whether a reference is a team's owner key (team:payments), or any owner's (a DRI's dri:alice too)
export const isTeamKey = (k: string): boolean => k.startsWith('team:');
export const isOwnerKey = (k: string): boolean => isTeamKey(k) || k.startsWith('dri:');
// ownerName: the name an owner key names (team:payments-team reads payments, dri:alice reads alice)
export const ownerName = (k: string): string => (k.startsWith('dri:') ? k.slice(4) : teamKey(k));
// ownerKind: the kind an owner key names, team or dri; '' for a reference that is no owner key
export const ownerKind = (k: string): '' | 'team' | 'dri' => (isTeamKey(k) ? 'team' : k.startsWith('dri:') ? 'dri' : '');
// uniqueOwners, uniqueTeams: a list of owners (or teams) with each named once, by sameOwner (or sameTeam), in its first
// spelling: team:payments and team:payments-team are one owner, never two rows
export const uniqueOwners = (l: readonly string[]): string[] => l.filter((o, i) => l.findIndex((x) => sameOwner(x, o)) === i);
export const uniqueTeams = (l: readonly string[]): string[] => l.filter((t, i) => l.findIndex((x) => sameTeam(x, t) || x === t) === i);
// teamSaid: a team in words, one way (team payments)
export const teamSaid = (t: string): string => (teamKey(t) ? `team ${teamKey(t)}` : '');
// teamsSaid (R11-18, RC38): several teams said once, each under its one key (team payments or orders); '' for none
export const teamsSaid = (ts: readonly string[], sep = ', '): string => { const ks = [...new Set(ts.map(teamKey).filter(Boolean))]; return ks.length ? `team ${ks.join(sep)}` : ''; };
// externalVendor: the external system an owner team names as its vendor (external/stripe, team:external/stripe read stripe), ''
// for a team (pkg/contract ExternalVendorID)
export const externalVendor = (t: string): string => { const n = teamKey(t); return n.startsWith('external/') ? n.slice(9) : ''; };
// TEAM_KEYS: every team owner key in a served sentence (team:payments), for a page that says each in words (teamSaid)
export const TEAM_KEYS = /\bteam:[a-z0-9][\w-]*/g;
