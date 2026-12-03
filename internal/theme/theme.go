// Package theme holds the color palettes shared by all diagram renderers.
package theme

import (
	"cmp"
	"slices"
	"sync"

	"github.com/zkrebbekx/go-mermaid/internal/svgutil"
)

// Palette holds CSS colors used to render a diagram. Empty optional colors
// use the renderer's original colors.
type Palette struct {
	Background string
	NodeFill   string
	NodeStroke string
	Text       string
	Edge       string

	// TextMuted colors secondary text such as axes, legends, and dates.
	TextMuted string
	// Accent colors highlighted elements such as activations and milestones.
	Accent string
	// GroupFill fills grouping containers such as subgraphs and sections.
	GroupFill string
	// GroupStroke outlines grouping containers.
	GroupStroke string
	// NoteFill fills annotations.
	NoteFill string
	// NoteStroke outlines annotations.
	NoteStroke string
	// NoteText colors annotation text.
	NoteText string
	// Series colors data series and categories, cycling through the slice.
	// An empty slice or entry uses the renderer's original color.
	Series []string
	// OnSeries colors text shown on a series-colored element.
	OnSeries string
}

// SeriesColor returns the cyclic color at index, or fallback for an empty
// slice or entry.
func (p Palette) SeriesColor(index int, fallback string) string {
	if len(p.Series) == 0 {
		return fallback
	}
	return cmp.Or(p.Series[index%len(p.Series)], fallback)
}

// palettes maps theme names to palettes. Unknown names fall back to default.
var palettes = map[string]Palette{
	"default": {
		Background: "#ffffff",
		NodeFill:   "#ECECFF",
		NodeStroke: "#9370DB",
		Text:       "#333333",
		Edge:       "#333333",
	},
	"dark": {
		Background: "#1e1e1e",
		NodeFill:   "#2b2b40",
		NodeStroke: "#8888bb",
		Text:       "#e6e6e6",
		Edge:       "#bbbbbb",
	},
	"neutral": {
		Background: "#ffffff",
		NodeFill:   "#eeeeee",
		NodeStroke: "#999999",
		Text:       "#222222",
		Edge:       "#555555",
	},
	"forest": {
		Background: "#ffffff",
		NodeFill:   "#cde498",
		NodeStroke: "#13540c",
		Text:       "#13540c",
		Edge:       "#3a7a2a",
	},
	"base": {
		Background: "#ffffff",
		NodeFill:   "#e8e8e8",
		NodeStroke: "#666666",
		Text:       "#1a1a1a",
		Edge:       "#444444",
	},
}

// Names returns the available theme names in a stable order.
func Names() []string {
	return []string{"default", "dark", "neutral", "forest", "base"}
}

var (
	mu     sync.RWMutex
	custom = map[string]Palette{}
)

// Register adds or replaces a custom palette under name.
func Register(name string, p Palette) {
	p.Series = slices.Clone(p.Series)
	mu.Lock()
	custom[name] = p
	mu.Unlock()
}

// forName returns the palette for name: a registered custom palette, then a
// built-in, otherwise the default palette.
func forName(name string) Palette {
	mu.RLock()
	p, ok := custom[name]
	mu.RUnlock()
	if ok {
		return p
	}
	if p, ok := palettes[name]; ok {
		return p
	}
	return palettes["default"]
}

// Resolve selects a per-render or named palette and escapes its colors for
// embedding in SVG attributes.
func Resolve(name string, override *Palette) Palette {
	var p Palette
	if override == nil {
		p = forName(name)
	} else {
		p = *override
	}
	for _, color := range []*string{
		&p.Background, &p.NodeFill, &p.NodeStroke, &p.Text, &p.Edge,
		&p.TextMuted, &p.Accent, &p.GroupFill, &p.GroupStroke,
		&p.NoteFill, &p.NoteStroke, &p.NoteText, &p.OnSeries,
	} {
		*color = svgutil.Esc(*color)
	}
	p.Series = slices.Clone(p.Series)
	for i, color := range p.Series {
		p.Series[i] = svgutil.Esc(color)
	}
	return p
}
