// homes (R17-12, RC101): the one registry of where each action a person takes is offered. One home per action: every
// other place links there. Read twice: statically by src/app/data/oneHome.arch.test.ts (offers: the code that offers it;
// homes: how many modules may, each declaring "home: <id>" in its own code) and at runtime by one-home.mjs (control: the
// control a page draws for it; routes: the route families of its homes), so a page that offers the action anywhere else
// fails in the crawler as in the source.
export const HOMES = [
  // OwnerEdit with no kind is a service record's: a service on its page, and an outside system (its own object) on its own
  { id: 'change-owner', action: 'change the owner of a service', offers: /<OwnerEdit\b(?![^>]*(?:\bkind=|{kind}))|<OwnerEdit\b[^>]*kind="service"/, homes: 2, control: 'button[data-owedit^="service:"]', routes: /^#\/(?:services|externals)\/[^/?#]+(?:\?|$)/ },
  { id: 'remove-service', action: 'remove or retire a service', offers: /(?<!function )svcDelItems\(/, homes: 1, control: '[data-del^="retire:"]:not(a), [data-del^="deprecate:"]:not(a)', routes: /^#\/services\/[^/?#]+(?:\?|$)/ },
  // a pending member is approved where it joins (its lifecycle drawn there); a joined member's acts are the platform's
  // Clusters part's (W5 P2, #706 C2); the cluster page links to both (R7-16)
  { id: 'approve-pending-member', action: 'approve a pending member cluster', offers: /<MemberActs\b(?![^>]*pending=\{false\})/, homes: 1, control: 'button[data-clact="approve"]', routes: /^#\/build\/path\/clusters\/add/ },
  { id: 'approve-joined-member', action: 'approve a joined member cluster again', offers: /<MemberActs\b[^>]*pending=\{false\}/, homes: 1, control: null, routes: null },
  // the decision page's model mints Approve and Reject; the To do's model mints them for its agent prompt only
  { id: 'decide', action: 'approve or reject a decision', offers: /\[`(?:approve|hold):\$\{/, homes: 2, control: 'button[data-act^="approve:"], button[data-act^="hold:"]', routes: /^#\/delivery\/decisions\// },
];
