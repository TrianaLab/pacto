// The scope's reactive half (kit/scope.ts is the API): the session's teams as $state, so every label, query and link
// that reads them follows a switch of person without a reload (flow audit B2).
export const scope = $state({ teams: [] as string[], keys: [] as string[] });
