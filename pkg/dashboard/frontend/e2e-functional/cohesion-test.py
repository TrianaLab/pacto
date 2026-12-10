# Mockup cohesion gate: literals only inside :root/[data-theme] tokens; bounded type scale; no !important.
import re,sys
import os
def _src():  # the page source: SRC (a file, or a directory read as one text), F kept as an alias
  p=os.environ.get('SRC') or os.environ.get('F')
  if not p: sys.exit('SRC is not set (see env.mjs)')
  if not os.path.isdir(p): return open(p).read()
  return '\n'.join(open(os.path.join(r,n)).read() for r,_,fs in sorted(os.walk(p)) for n in sorted(fs))
h=_src(); css="\n".join(re.findall(r'<style[^>]*>([\s\S]*?)</style>',h))
blocks=re.findall(r'(?::root|\[data-theme[^\]]*\])[^{]*\{[^}]*\}',css); rest=css
for b in blocks: rest=rest.replace(b,'')
bad=[]
cols=sorted(set(re.findall(r'#[0-9a-fA-F]{3,8}\b|rgba?\([^)]*\)|hsla?\([^)]*\)',rest)))
if cols: bad.append(f'literal colors outside tokens: {cols[:10]}')
fs=sorted(set(v.strip() for v in re.findall(r'font-size:\s*([^;}!]+)',rest)) - {'inherit','100%'})
lit=[v for v in fs if not v.startswith('var(')]
if lit: bad.append(f'font-size literals (use --text-*): {lit}')
for prop in ['font-weight','border-radius','box-shadow','z-index','font-family']:
    vals=sorted(set(v.strip() for v in re.findall(prop+r':\s*([^;}!]+)',rest)))
    l=[v for v in vals if not v.startswith('var(') and v not in ('0','none','inherit')]
    if l: bad.append(f'{prop} literals: {l[:8]}')
imp=rest.count('!important')
if imp: bad.append(f'!important: {imp}')
inl=re.findall(r'style="[^"]*(?:color|background|font-size)[^"]*"',h)
if inl: bad.append(f'inline style with color/font: {len(inl)}')
# Layers: page content never uses the top-bar layer or anything above it. Only fixed overlays (dialogs, drawers, toasts,
# portaled menus and tooltips) and the app chrome (top bar, sidebar, scrim, skip link, mockup bar) may.
ABOVE={'topbar','scrim','nav','pop','tip','dropdown','popover','drawer','overlay','toast','mock','palette','dialog','tooltip','skip'}
CHROME=re.compile(r'^\s*(\.topbar|\.side\b|.*\.side-col|.*\.side a|\.scrim|\.skip:focus|\.drawer-bg|#search|#mock-|#dlg-root|#toast|#chart-tip|#gloss-tip|\.dd-lb)')
for sel,body in [(m.group(1),m.group(2)) for m in re.finditer(r'([^{}]+)\{([^{}]*)\}',rest) if re.search(r'z-index:\s*var\(--z-([a-z]+)\)',m.group(2))]:  # one linear pass (the old findall pre-check backtracked for minutes on large CSS)
    layer=re.search(r'z-index:\s*var\(--z-([a-z]+)\)',body).group(1)
    if layer in ABOVE and 'position: fixed' not in body and not CHROME.match(sel.strip().split('\n')[-1]):
        bad.append(f'page content on the {layer} layer (above the top bar): {sel.strip()[-70:]}')
# copy: people see the concrete kind (offering, golden path, gate…); "building block" is banned in the UI
bb=[m.start() for m in re.finditer(r'(?i)building blocks?', h)]
if bb: bad.append(f'banned UI phrase "building block": {len(bb)} (name the kind; "Block" lives only in the glossary)')
print('\n'.join(bad) if bad else 'cohesion: ALL PASS'); print(f'cohesion: {"FAILS "+str(len(bad)) if bad else "ALL PASS"}'); sys.exit(1 if bad else 0)
