// One word per concept (#600 M15l, the product DRY audit): every page names the same action or list with the words here,
// so a person never wonders whether two labels mean two things. dry.test.ts fails a page that brings back a retired word.
export const W = {
  // who owns a contract: the one dialog for every kind that has service.owner
  changeOwner: 'Change owner',
  // turning what Pacto inferred into a declared contract, for every inferred kind
  declare: 'Declare',
  // the decisions waiting for you, on every surface and in the palette
  needsYou: 'Needs you',
  // the prediction of who a change breaks; "Changes" and "History" name what already happened
  impact: 'Impact',
  // an offering a service depends on (dependencies.<name> with ref offering:<o>): requested, and the request removed
  requestOffering: 'Request an offering',
  removeRequest: 'Remove request',
  // an unowned external system becomes a team's: never "claim", which names nothing else either
  takeOwnership: 'Take ownership',
  // going back to an earlier version, from any page
  rollBack: 'Roll back',
  // the pending drafts beside the object they change
  pendingDrafts: 'Pending drafts',
  // R4-24 (RC42): one name for making an environment (Build's button, the palette, a goal card and a create link)
  newEnvironment: 'New environment',
  // R8-19 (RC38): what nobody owns is said one way on every page: the lens, a tag and a dot (never Unclaimed)
  noOwner: 'No owner',
} as const;

// What a signed decision or acceptance says once it is written (r4 M5): who signed it, by the name the header shows, and
// where the record is kept; never the record's raw ID
export const signedSaid = (who: string) => `Signed as ${who || 'you'}. The Audit log keeps the record.`;

// The removal verbs (del.ts): Retire a version, Deprecate a service, Delete a block, Withdraw a pending request, Remove a
// request from a contract. The menu
// item and the dialog's button say the same verb.
// Remove takes something out of what holds it without deleting it: a request from a contract, a gate from a step.
export const VERB = { retire: 'Retire', deprecate: 'Deprecate', delete: 'Delete', withdraw: 'Withdraw', remove: 'Remove' } as const;

// Words the audit retired, with the word that replaced them; dry.test.ts fails a page that still says one.
export const RETIRED: [RegExp, string][] = [
  [/>Edit owner</, W.changeOwner],
  [/>Review and accept<|>Accept as golden path<|>Accept and sign</, W.declare],
  [/`Claim \$\{|Claimed \$\{/, W.takeOwnership],
  [/Request \(preview\)|>Use an offering<|Use an offering in|Delete claim|Request: remove|>Use in a service</, `${W.requestOffering} / ${W.removeRequest}`],
  // Decide is back as the attention model's first group (#600 M16 phase 1: Decide, Fix and Review)
  [/'Go to the Inbox'|>Open Inbox<|in the Inbox|Needs a decision|Waiting on this team|>Waiting for you </, W.needsYou],
  // R6-26 (RC56): a service's compare page leads with what changed, so its title is Changes; the prediction beside it is Impact
  [/>Check a change<|'Check a change'|What if it changes\?|What if it becomes unavailable\?/, W.impact],
  [/Promote version \{|Promote settings version/, W.rollBack],
  [/'Create an environment'|'Add an environment'/, W.newEnvironment],
];
// cold test 8 C15: a button that opens a waiting decision names its verb and object ("Approve 1.10.0 into test"), never
// "Review the decision" when two may wait; a day-2 operation names its kind
// R13-07 (RC22): a version that is only a content digest reads as the service's name, never 'Approve sha256:d8a6…'
export const verWord = (ver: string | undefined, svc: string) => (!ver || /^(?:sha256:)?[0-9a-f]{12,}…?$/.test(ver) ? svc : ver);
export const decLabel = (d: { op?: string; ver?: string; env?: string; svc: string }) =>
  d.op ? `Decide the ${d.op} of ${d.svc}${d.env ? ' in ' + d.env : ''}` : `Approve ${verWord(d.ver, d.svc)}${d.env ? ' into ' + d.env : ''}`;

// possessive: a name's possessive in English, the one helper every "<scope>'s" reads (W39: never "all teams's")
export const possessive = (s: string) => (/s$/i.test(s.trim()) ? `${s}'` : `${s}'s`);
// R14-33 (RC-minor): the one indefinite article: 'an' before a vowel sound (an http-route, an offering, an SQL database),
// 'a' before a consonant sound (a user, a cache, a eu-prod cluster)
export const aOf = (w: string) => `${/^(?:eu|u[ns]i|us[ea]|one)/i.test(w) || !/^(?:[aeiou]|(?:http|https|html|ssl|sso|sql|smtp|s3|mqtt|nfs|ldap|rds|xml|fqdn|hsm)\b)/i.test(w) ? 'a' : 'an'} ${w}`;
