// listOf: rows and their count as one {rows, total}; total: the server's own count when the rows are one page of more. A
// leaf module with no import, so the shell's modules (data/flows/states.ts) read it without loading the count registry.
export type RowsOf<T> = { rows: T[]; total: number };
export const listOf = <T>(r: readonly T[] | null | undefined, total?: number): RowsOf<T> => ({ rows: [...(r ?? [])], total: total ?? r?.length ?? 0 });
