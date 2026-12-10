// A comparable form of a DOM tree for the kit's character-for-character tests: attributes sorted, class tokens sorted
// (an empty class dropped), a style attribute in its parsed form (Svelte writes styles through the CSSOM, the recorded
// markup as strings; the declarations are what counts), runs of whitespace collapsed and whitespace-only text dropped. <x-raw> is a test wrapper
// around markup a builder took as an HTML string; it is unwrapped. data-tour is dropped: it is the anchor the browser
// demo's guided tour lights, not markup a page draws.
export function canon(n: Node): string {
  if (n.nodeType === Node.TEXT_NODE) { const t = (n.textContent ?? '').replace(/\s+/g, ' '); return t.trim() ? t : ''; }
  if (n.nodeType !== Node.ELEMENT_NODE) return '';
  const el = n as Element;
  const tag = el.tagName.toLowerCase();
  if (tag === 'x-raw') return canonAll(el);
  const attrs = [...el.attributes]
    .map((a) => (a.name === 'class' ? ['class', a.value.split(/\s+/).filter(Boolean).sort().join(' ')] : a.name === 'style' ? ['style', css(a.value)] : [a.name, a.value]))
    .filter(([k, v]) => (k !== 'class' || v) && k !== 'data-tour')
    .map(([k, v]) => `${k}="${v}"`).sort().join(' ');
  return `<${tag}${attrs ? ' ' + attrs : ''}>${canonAll(el)}</${tag}>`;
}
const scratch = () => (css.el ??= document.createElement('i'));
function css(v: string) { const el = scratch(); el.setAttribute('style', v); return el.style.cssText; }
css.el = null as HTMLElement | null;
export const canonAll = (root: ParentNode) => [...root.childNodes].map(canon).join('');
