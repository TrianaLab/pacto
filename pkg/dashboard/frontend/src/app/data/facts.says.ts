// The words a figure of a key counts by, one and many (FactDef.says in facts.registry.ts), where the server's unit names a
// thing several keys count: todo.fix (what the reader may fix), problems.open (every open problem: a view-only reader's
// Fix list) and services.problem (services that have one) are counted in problems or services, three populations. Every
// figure and sentence of such a key says them (kit/FactFig, and factSaid through fromWire), so two of them never read as
// one count (facts.population.test.ts). A leaf: the facts client, the registry and the page state read it at load.
export const SAYS = {
  'todo.fix': ['thing you can fix', 'things you can fix'],
  'problems.open': ['open problem', 'open problems'],
  'services.problem': ['service with problems', 'services with problems'],
} as const satisfies Record<string, readonly [one: string, many: string]>;
// saysOf: the words a figure of key counts by, none for a key its server unit names alone
export const saysOf = (key: string): readonly [string, string] | undefined => (SAYS as Record<string, readonly [string, string]>)[key];
