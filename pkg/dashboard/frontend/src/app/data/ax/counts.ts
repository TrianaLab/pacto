// The contract page's declared state section in words (its persistence, not a status). Every count the target, contract
// and Changes pages show is a served fact (pkg/facts pagefigs.go: contract.*, target.*, history.*), read with fact().
// persistenceSaid: the contract's declared state section (its persistence, not a status) in words, 'not declared' without one
export const persistenceSaid = (st: { type: string; scope?: string; durability?: string; criticality?: string } | null | undefined): string =>
  !st ? 'not declared' : `${st.type}${st.scope || st.durability ? ` · persistence ${[st.scope, st.durability].filter(Boolean).join(', ')}` : ''}${st.criticality ? ` · data criticality ${st.criticality}` : ''}`;
