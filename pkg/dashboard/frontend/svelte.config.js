import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

// Svelte drops the spaces that open or close a block's text: `<b>{a}</b>{#if b} · {b}{/if}` renders "a· b" and
// `{a}, {/if}more` renders "a,more". The spaces an author writes on one line between a block tag and text or an
// expression are copy, so they are kept as an expression Svelte does not trim; a line break, or a space beside an element
// or another tag, is layout and Svelte still trims it. <script> and <style> are left alone.
const OPEN = String.raw`(\{[#:][^{}\n]*\})([ \t]+)(?=[^\s<{]|\{[^#:/@])`;
const CLOSE = String.raw`(?<!\{[#:/@][^{}\n]*\})(?<=[^\s>])([ \t]+)(\{[/:][^{}\n]*\})`;
export const keepBlockSpace = {
  name: 'keep-block-space',
  markup: ({ content }) => ({
    code: content.split(/(<script[\s\S]*?<\/script[^>]*>|<style[\s\S]*?<\/style[^>]*>)/i).map((part, i) => (i % 2 ? part
      : part.replace(new RegExp(OPEN, 'g'), "$1{'$2'}").replace(new RegExp(CLOSE, 'g'), "{'$1'}$2"))).join(''),
  }),
};

export default {
  preprocess: [keepBlockSpace, vitePreprocess()],
};
