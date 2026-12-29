package architecture

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The brand palette is the dashboard's tokens (visual direction A): every
// colour a docs or brand asset carries must be one of them. The docs favicon
// once stayed indigo after the move to terracotta because favicon.ico, the file
// browsers request, was never redrawn; raster assets are therefore held to the
// palette by their dominant colours, not only the vector ones by their literals.

var (
	hexColour = regexp.MustCompile(`#([0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b`)
	rgbColour = regexp.MustCompile(`rgba?\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})`)
)

type rgb struct{ r, g, b int }

func (c rgb) String() string { return fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b) }

// colours lists every colour literal in text: #rgb, #rgba, #rrggbb, #rrggbbaa
// and rgb()/rgba(), alpha dropped.
func colours(text string) []rgb {
	var out []rgb
	for _, m := range hexColour.FindAllStringSubmatch(text, -1) {
		h := m[1]
		if len(h) <= 4 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		v, _ := strconv.ParseUint(h[:6], 16, 32)
		out = append(out, rgb{int(v >> 16), int(v >> 8 & 0xff), int(v & 0xff)})
	}
	for _, m := range rgbColour.FindAllStringSubmatch(text, -1) {
		r, _ := strconv.Atoi(m[1])
		g, _ := strconv.Atoi(m[2])
		b, _ := strconv.Atoi(m[3])
		out = append(out, rgb{r, g, b})
	}
	return out
}

func brandPalette(t *testing.T) map[rgb]bool {
	t.Helper()
	p := map[rgb]bool{{255, 255, 255}: true, {0, 0, 0}: true}
	for _, c := range colours(readRepoFile(t, "pkg", "dashboard", "frontend", "src", "app", "styles", "tokens.css")) {
		p[c] = true
	}
	if len(p) < 20 {
		t.Fatalf("the dashboard tokens name %d colours; the palette cannot be read", len(p))
	}
	return p
}

// near is the palette colour closest to c and its distance in RGB.
func near(p map[rgb]bool, c rgb) (rgb, int) {
	best, bestD := rgb{}, 1<<30
	for q := range p {
		dr, dg, db := q.r-c.r, q.g-c.g, q.b-c.b
		if d := dr*dr + dg*dg + db*db; d < bestD {
			best, bestD = q, d
		}
	}
	return best, bestD
}

// dominantOffPalette returns the colours that cover at least 2% of an image's
// opaque pixels and sit farther than a small rendering tolerance from every
// palette colour. Antialiased edges cover less than that and never count.
func dominantOffPalette(p map[rgb]bool, img image.Image) []string {
	counts, total := map[rgb]int{}, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 0xf000 {
				continue
			}
			counts[rgb{int(r >> 8), int(g >> 8), int(bl >> 8)}]++
			total++
		}
	}
	var bad []string
	for c, n := range counts {
		if n*50 < total {
			continue
		}
		if q, d := near(p, c); d > 24*24 {
			bad = append(bad, fmt.Sprintf("%s (%d%% of the pixels, nearest palette colour %s)", c, n*100/total, q))
		}
	}
	sort.Strings(bad)
	return bad
}

// rasterImages decodes a PNG, or every PNG entry of an ICO.
func rasterImages(name string, data []byte) ([]image.Image, error) {
	if !strings.HasSuffix(name, ".ico") {
		img, err := png.Decode(bytes.NewReader(data))
		return []image.Image{img}, err
	}
	if len(data) < 6 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return nil, fmt.Errorf("not an icon")
	}
	var out []image.Image
	for i := range int(binary.LittleEndian.Uint16(data[4:6])) {
		e := data[6+16*i:]
		size, off := binary.LittleEndian.Uint32(e[8:12]), binary.LittleEndian.Uint32(e[12:16])
		if int(off+size) > len(data) {
			return nil, fmt.Errorf("entry %d runs past the file", i)
		}
		img, err := png.Decode(bytes.NewReader(data[off : off+size]))
		if err != nil {
			return nil, fmt.Errorf("entry %d is no PNG (a BMP entry cannot be checked): %w", i, err)
		}
		out = append(out, img)
	}
	return out, nil
}

func rasterProblems(p map[rgb]bool, name string, data []byte) []string {
	imgs, err := rasterImages(name, data)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", name, err)}
	}
	var out []string
	for i, img := range imgs {
		for _, c := range dominantOffPalette(p, img) {
			out = append(out, fmt.Sprintf("%s image %d (%dpx): %s", name, i, img.Bounds().Dx(), c))
		}
	}
	return out
}

func TestBrandAssetsUseThePalette(t *testing.T) {
	root := repoRoot(t)
	p := brandPalette(t)
	glob := func(pattern string) []string {
		m, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(m) == 0 {
			t.Fatalf("%s matches nothing: %v", pattern, err)
		}
		return m
	}
	var vector, raster []string
	for _, g := range []string{"docs/*.svg", "docs/assets/images/*.svg", "docs/stylesheets/*.css"} {
		vector = append(vector, glob(g)...)
	}
	for _, g := range []string{"docs/*.ico", "docs/assets/images/*.png"} {
		raster = append(raster, glob(g)...)
	}
	for _, f := range vector {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[rgb]bool{}
		for _, c := range colours(string(b)) {
			if !p[c] && !seen[c] {
				seen[c] = true
				q, _ := near(p, c)
				t.Errorf("%s: %s is not a palette colour (nearest %s); take it from pkg/dashboard/frontend/src/app/styles/tokens.css", rel(root, f), c, q)
			}
		}
	}
	for _, f := range raster {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range rasterProblems(p, rel(root, f), b) {
			t.Error(problem)
		}
	}
	// GitHub Marketplace takes a colour name, not a value: orange is the
	// nearest to the terracotta accent.
	if !regexp.MustCompile(`(?m)^branding:\n(?:\s+\w+: .*\n)*?\s+color: orange$`).MatchString(readRepoFile(t, "action.yml")) {
		t.Error("action.yml: branding.color must be orange, the Marketplace name nearest the terracotta accent")
	}
}

// TestBrandPaletteCheckBitesOnTheIndigoFavicon: the 16px image of the favicon
// that stayed indigo (#6366f1), wrapped in an ICO as browsers request it, fails.
func TestBrandPaletteCheckBitesOnTheIndigoFavicon(t *testing.T) {
	img, err := os.ReadFile(filepath.Join("testdata", "indigo-favicon-16.png"))
	if err != nil {
		t.Fatal(err)
	}
	ico := make([]byte, 22, 22+len(img))
	binary.LittleEndian.PutUint16(ico[2:], 1)
	binary.LittleEndian.PutUint16(ico[4:], 1)
	ico[6], ico[7] = 16, 16
	binary.LittleEndian.PutUint32(ico[14:], uint32(len(img)))
	binary.LittleEndian.PutUint32(ico[18:], 22)
	ico = append(ico, img...)
	got := rasterProblems(brandPalette(t), "favicon.ico", ico)
	if len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), "#6366f1") {
		t.Fatalf("the indigo favicon passed the palette check: %v", got)
	}
	if bad := colours("fill: #6366F1; stroke: rgba(99, 102, 241, .5)"); len(bad) != 2 || brandPalette(t)[bad[0]] || brandPalette(t)[bad[1]] {
		t.Fatalf("the vector check reads indigo as a palette colour: %v", bad)
	}
}

func rel(root, f string) string {
	r, _ := filepath.Rel(root, f)
	return filepath.ToSlash(r)
}
