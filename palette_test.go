package mermaid_test

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	mermaid "github.com/zkrebbekx/go-mermaid"
)

func TestWithPaletteDiagramColors(t *testing.T) {
	pal, allowed := testPalette(0x11)
	fixtures := []struct {
		name  string
		extra string
		want  []string
	}{
		{name: "subgraph", want: []string{pal.GroupFill, pal.GroupStroke}},
		{
			name:  "sequence",
			extra: "\nA->>+B: Start\nNote right of B: Working\nB-->>-A: Finish\n",
			want:  []string{pal.Accent, pal.NoteFill, pal.NoteStroke, pal.NoteText},
		},
		{name: "class"},
		{
			name:  "state",
			extra: "\nnote right of Still : Waiting\n",
			want:  []string{pal.NoteFill, pal.NoteStroke, pal.NoteText},
		},
		{name: "er"},
		{name: "pie", want: append([]string{pal.TextMuted}, pal.Series...)},
		{name: "journey"},
		{name: "quadrant"},
		{name: "gitgraph"},
		{name: "timeline"},
		{name: "mindmap"},
		{name: "gantt"},
		{name: "c4", want: []string{pal.OnSeries}},
		{name: "requirement"},
		{name: "sankey"},
		{name: "xychart"},
		{name: "block"},
		{name: "kanban"},
		{name: "packet"},
		{name: "radar"},
	}
	if len(fixtures) != len(mermaid.DiagramTypes()) {
		t.Fatalf("%d fixtures for %d diagram types", len(fixtures), len(mermaid.DiagramTypes()))
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", "golden", fixture.name+".mmd"))
			if err != nil {
				t.Fatal(err)
			}
			svg := renderPaletteSVG(t, string(src)+fixture.extra, mermaid.WithPalette(pal))
			requirePaletteColors(t, svg, allowed, append([]string{pal.Background}, fixture.want...))
		})
	}
}

func TestWithPaletteOptionPrecedence(t *testing.T) {
	const src = "graph TD\nA --> B"
	const name = "palette-precedence-test"
	direct, _ := testPalette(0x22)
	named, _ := testPalette(0x33)
	directOption := mermaid.WithPalette(direct)
	namedOption := mermaid.WithCustomTheme(name, named)
	darkOption := mermaid.WithTheme(mermaid.Dark)
	directSVG := renderPaletteSVG(t, src, directOption)
	namedSVG := renderPaletteSVG(t, src, mermaid.WithPalette(named))
	darkSVG := renderPaletteSVG(t, src, darkOption)
	defaultSVG := renderPaletteSVG(t, src)

	tests := []struct {
		name string
		opts []mermaid.Option
		want []byte
	}{
		{"WithTheme after WithPalette", []mermaid.Option{directOption, darkOption}, darkSVG},
		{"WithPalette after WithTheme", []mermaid.Option{darkOption, directOption}, directSVG},
		{"WithCustomTheme after WithPalette", []mermaid.Option{directOption, namedOption}, namedSVG},
		{"WithPalette after WithCustomTheme", []mermaid.Option{namedOption, directOption}, directSVG},
		{"WithTheme after WithCustomTheme", []mermaid.Option{namedOption, darkOption}, darkSVG},
		{"WithTheme selects registered palette", []mermaid.Option{directOption, mermaid.WithTheme(name)}, namedSVG},
		{"WithTheme still selects default", []mermaid.Option{directOption, mermaid.WithTheme(mermaid.Default)}, defaultSVG},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderPaletteSVG(t, src, tt.opts...); !bytes.Equal(got, tt.want) {
				t.Errorf("SVG differs from the expected palette:\n%s", got)
			}
		})
	}
}

func TestWithPaletteConcurrent(t *testing.T) {
	const src = "pie\n\"A\" : 3\n\"B\" : 2"
	for i := 1; i <= 8; i++ {
		pal, allowed := testPalette(byte(i))
		options := []struct {
			name string
			opt  mermaid.Option
		}{
			{"direct", mermaid.WithPalette(pal)},
			{"registered", mermaid.WithCustomTheme("palette-concurrency-test", pal)},
		}
		for _, option := range options {
			t.Run(fmt.Sprintf("%s-%d", option.name, i), func(t *testing.T) {
				t.Parallel()
				for range 16 {
					svg := renderPaletteSVG(t, src, option.opt)
					requirePaletteColors(t, svg, allowed, []string{pal.Background, pal.Series[0], pal.Series[1]})
				}
			})
		}
	}
}

func TestWithPaletteSeries(t *testing.T) {
	const src = "pie\n\"A\" : 4\n\"B\" : 3\n\"C\" : 2\n\"D\" : 1"
	const name = "palette-series-test"
	const color = `var(--series\&color, color(display-p3 0.25 0.4 0.8))`
	pal, allowed := testPalette(0x44)
	pal.Series = []string{color, ""}
	direct := mermaid.WithPalette(pal)
	named := mermaid.WithCustomTheme(name, pal)
	pal.Series[0] = "tomato"

	// A sparse series cycles, keeping each original color for its empty slots.
	want := []string{color, "#61DDAA", color, "#F6BD16"}
	for _, opt := range []mermaid.Option{direct, named, mermaid.WithTheme(name)} {
		svg := renderPaletteSVG(t, src, opt)
		var got []string
		for _, c := range svgColors(t, svg) {
			if !slices.Contains(allowed, c) {
				got = append(got, c)
			}
		}
		if !slices.Equal(got, append(slices.Clone(want), want...)) {
			t.Errorf("wedge and legend colors = %q, want %q twice", got, want)
		}
	}
}

func testPalette(prefix byte) (mermaid.Palette, []string) {
	colors := make([]string, 16)
	for i := range colors {
		colors[i] = fmt.Sprintf("#%02x%04x", prefix, i+1)
	}
	return mermaid.Palette{
		Background: colors[0], NodeFill: colors[1], NodeStroke: colors[2],
		Text: colors[3], Edge: colors[4], TextMuted: colors[5], Accent: colors[6],
		GroupFill: colors[7], GroupStroke: colors[8], NoteFill: colors[9],
		NoteStroke: colors[10], NoteText: colors[11], OnSeries: colors[12],
		Series: colors[13:],
	}, colors
}

func renderPaletteSVG(t *testing.T, src string, opts ...mermaid.Option) []byte {
	t.Helper()
	svg, err := mermaid.Render(src, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return svg
}

func requirePaletteColors(t *testing.T, svg []byte, allowed, want []string) {
	t.Helper()
	colors := svgColors(t, svg)
	for _, color := range colors {
		if !slices.Contains(allowed, color) {
			t.Errorf("SVG uses color %q outside the palette", color)
		}
	}
	for _, color := range want {
		if !slices.Contains(colors, color) {
			t.Errorf("SVG is missing palette color %q", color)
		}
	}
}

func svgColors(t *testing.T, svg []byte) []string {
	t.Helper()
	var colors []string
	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return colors
		}
		if err != nil {
			t.Fatalf("invalid SVG: %v", err)
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		for _, attr := range el.Attr {
			if attr.Name.Local == "style" {
				for decl := range strings.SplitSeq(attr.Value, ";") {
					prop, val, ok := strings.Cut(decl, ":")
					if ok {
						colors = appendSVGColor(colors, strings.TrimSpace(prop), val)
					}
				}
			} else {
				colors = appendSVGColor(colors, attr.Name.Local, attr.Value)
			}
		}
	}
}

func appendSVGColor(colors []string, prop, value string) []string {
	if prop != "fill" && prop != "stroke" && prop != "color" && !strings.HasSuffix(prop, "-color") {
		return colors
	}
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "none", "transparent", "currentcolor":
		return colors
	}
	if _, rest, ok := strings.Cut(value, ")"); strings.HasPrefix(value, "url(#") && ok && rest == "" {
		return colors
	}
	return append(colors, value)
}
