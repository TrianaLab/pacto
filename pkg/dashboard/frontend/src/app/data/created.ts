// The services this tab created from a golden path (#600 M16 phase 10), kept for the session: until the fleet reads a new
// service's published contract its address would say not found, so its page draws what the create wrote and the next
// step instead. The fleet's own answer replaces it as soon as it has one.
export type Created = { name: string; from: string; version: string; ref: string; draft: boolean; cli: string };
const KEY = 'pacto:created';
const all = (): Record<string, Created> => { try { return JSON.parse(sessionStorage.getItem(KEY) || '{}'); } catch { return {}; } };
export const createdNamed = (name: string): Created | null => all()[name] ?? null;
export function remember(c: Created) { try { sessionStorage.setItem(KEY, JSON.stringify({ ...all(), [c.name]: c })); } catch { /* storage off: the page then says not found until the fleet reads it */ } }
// the files the create generated, for Download zip on the new service's page: held in memory only (a reload drops them)
export type CreatedFile = { path: string; text: string };
const FILES = new Map<string, CreatedFile[]>();
export const keepFiles = (name: string, files: CreatedFile[] | null | undefined) => { if (files?.length) FILES.set(name, files); };
export const filesOf = (name: string) => FILES.get(name) ?? [];
