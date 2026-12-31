// the types of copy-lint.mjs, the copy rules the crawler and the journeys judge a page by (src/lib/refusalText.test.ts reads them too)
export declare const RULES: [string, RegExp][];
export declare const HEAD_RULES: [string, RegExp][];
export declare const PROSE: Set<string>;
export declare function lint(c: { text?: string; prose?: string; heads?: string[] }): { rule: string; sample: string }[];
export declare function hrefLint(href: string): string;
export declare function hrefNames(href: string): string[];
export declare function controlName(x: Element): string;
export declare function siblingGaps(): { key: string; card: string }[];
