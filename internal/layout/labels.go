package layout

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/zkrebbekx/go-mermaid/internal/domain"
)

type labelSegment struct {
	start, end domain.Point
}

func (s labelSegment) length() float64 {
	return math.Hypot(s.end.X-s.start.X, s.end.Y-s.start.Y)
}

func (s labelSegment) at(t float64) domain.Point {
	return domain.Point{X: s.start.X + t*(s.end.X-s.start.X), Y: s.start.Y + t*(s.end.Y-s.start.Y)}
}

type labelSpan struct {
	lo, hi float64
}

// labelAxisSpan projects one blocking interval onto the candidate segment's
// parameter. The interval stays open so a label can touch its padded boundary.
func labelAxisSpan(from, to float64, blocked labelSpan) labelSpan {
	if from == to {
		if blocked.lo < from && from < blocked.hi {
			return labelSpan{math.Inf(-1), math.Inf(1)}
		}
		return labelSpan{math.Inf(1), math.Inf(-1)}
	}
	a := (blocked.lo - from) / (to - from)
	b := (blocked.hi - from) / (to - from)
	return labelSpan{min(a, b), max(a, b)}
}

func labelBlock(s labelSegment, box domain.Rect, half domain.Size) labelSpan {
	x := labelAxisSpan(s.start.X, s.end.X, labelSpan{box.Min.X - half.W, box.Min.X + box.Size.W + half.W})
	y := labelAxisSpan(s.start.Y, s.end.Y, labelSpan{box.Min.Y - half.H, box.Min.Y + box.Size.H + half.H})
	return labelSpan{max(x.lo, y.lo), min(x.hi, y.hi)}
}

func availableLabelCenter(blocked []labelSpan) (float64, bool) {
	slices.SortFunc(blocked, func(a, b labelSpan) int { return cmp.Compare(a.lo, b.lo) })
	best := -1.0
	consider := func(lo, hi float64) {
		if lo <= hi {
			t := min(max(0.5, lo), hi)
			if best < 0 || math.Abs(t-0.5) < math.Abs(best-0.5) {
				best = t
			}
		}
	}
	lo := 0.0
	for _, b := range blocked {
		if b.lo >= b.hi || b.hi <= 0 || b.lo >= 1 {
			continue
		}
		consider(lo, b.lo)
		lo = max(lo, b.hi)
	}
	consider(lo, 1)
	return best, best >= 0
}

type labelPlacement struct {
	edge  *domain.Edge
	size  domain.Size
	boxes []domain.Rect
	lines []*domain.Edge
}

func labelLineMargin(edge *domain.Edge) float64 {
	width := 1.5
	if edge.Arrow == domain.ArrowThick {
		width = 3
	}
	if edge.Style != nil {
		value := strings.TrimSuffix(strings.TrimSpace(edge.Style.StrokeWidth), "px")
		if custom, err := strconv.ParseFloat(value, 64); err == nil && custom >= 0 && !math.IsInf(custom, 0) {
			width = custom
		}
	}
	return max(2, width/2+0.5)
}

func (p labelPlacement) positionOn(s labelSegment) (domain.Point, bool) {
	// Leave clearance for strokes and SVG rounding.
	half := domain.Size{W: p.size.W/2 + 1, H: p.size.H/2 + 1}
	var blocked []labelSpan
	addBlock := func(b labelSpan) {
		if b.lo < b.hi && 0 < b.hi && b.lo < 1 {
			blocked = append(blocked, b)
		}
	}
	for _, box := range p.boxes {
		addBlock(labelBlock(s, box, half))
	}
	for _, edge := range p.lines {
		if edge == p.edge {
			continue
		}
		margin := labelLineMargin(edge)
		half := domain.Size{W: p.size.W/2 + margin, H: p.size.H/2 + margin}
		for i := 1; i < len(edge.Points); i++ {
			a, b := edge.Points[i-1], edge.Points[i]
			// The route is orthogonal, so the segment's bounding box is exact.
			box := domain.Rect{
				Min:  domain.Point{X: min(a.X, b.X), Y: min(a.Y, b.Y)},
				Size: domain.Size{W: math.Abs(b.X - a.X), H: math.Abs(b.Y - a.Y)},
			}
			addBlock(labelBlock(s, box, half))
		}
	}
	t, ok := availableLabelCenter(blocked)
	return s.at(t), ok
}

func (p labelPlacement) positionOnPath(segments []labelSegment) (domain.Point, bool) {
	for _, segment := range segments {
		if center, ok := p.positionOn(segment); ok {
			return center, true
		}
	}
	return domain.Point{}, false
}

// outsideLabelPath reserves a new segment when the label cannot fit anywhere
// on the routed edge. The detour meets the old segment at two points inside
// the gap between nodes, preserving the source and target ports.
func (p labelPlacement) outsideLabelPath(segments []labelSegment) domain.Point {
	for _, segment := range segments {
		swap := segment.start.X == segment.end.X
		if !swap && segment.start.Y != segment.end.Y {
			continue
		}
		start, end := labelAxes(segment.start, swap), labelAxes(segment.end, swap)
		half := labelAxes(domain.Point{X: p.size.W / 2, Y: p.size.H / 2}, swap)
		lo, hi := p.labelExtents(swap)
		outer := [2]float64{lo - half.Y - 2, hi + half.Y + 2}
		if start.Y-outer[0] > outer[1]-start.Y {
			outer[0], outer[1] = outer[1], outer[0]
		}
		for _, cross := range outer {
			if points, center, ok := p.labelDetour(labelSegment{start, end}, cross, swap); ok {
				p.insertLabelDetour(segment, points)
				return center
			}
		}
	}

	// If every approach is occupied, reserve an exterior lane so the label
	// stays readable. Its connectors can cross occupied space.
	segment := labelSegment{p.edge.Points[0], p.edge.Points[1]}
	if len(segments) > 0 {
		segment = segments[0]
	}
	swap := segment.start.X == segment.end.X
	center := labelAxes(segment.at(0.5), swap)
	half := labelAxes(domain.Point{X: p.size.W / 2, Y: p.size.H / 2}, swap)
	_, hi := p.labelExtents(swap)
	a, b := labelAxes(segment.at(0.25), swap), labelAxes(segment.at(0.75), swap)
	center.Y = hi + half.Y + 2
	p.insertLabelDetour(segment, [4]domain.Point{
		labelAxes(a, swap), labelAxes(domain.Point{X: a.X, Y: center.Y}, swap),
		labelAxes(domain.Point{X: b.X, Y: center.Y}, swap), labelAxes(b, swap),
	})
	return labelAxes(center, swap)
}

func labelAxes(point domain.Point, swap bool) domain.Point {
	if swap {
		return domain.Point{X: point.Y, Y: point.X}
	}
	return point
}

func (p labelPlacement) labelExtents(swap bool) (float64, float64) {
	low, high := math.Inf(1), math.Inf(-1)
	include := func(a, b domain.Point) {
		low = min(low, labelAxes(a, swap).Y)
		high = max(high, labelAxes(b, swap).Y)
	}
	for _, box := range p.boxes {
		include(box.Min, domain.Point{X: box.Min.X + box.Size.W, Y: box.Min.Y + box.Size.H})
	}
	for _, edge := range p.lines {
		margin := labelLineMargin(edge)
		for _, pt := range edge.Points {
			include(domain.Point{X: pt.X - margin, Y: pt.Y - margin}, domain.Point{X: pt.X + margin, Y: pt.Y + margin})
		}
	}
	return low, high
}

func (p labelPlacement) labelDetour(segment labelSegment, outside float64, swap bool) ([4]domain.Point, domain.Point, bool) {
	// Leave a distinct channel for each connector, even on short segments.
	halfRun := min(segment.length()/4, 4)
	step := math.Copysign(halfRun, segment.end.X-segment.start.X)
	start, end := segment.start, segment.end
	low, high := min(start.Y, outside), max(start.Y, outside)
	var blocked []labelSpan
	for _, box := range p.boxes {
		a := labelAxes(box.Min, swap)
		b := labelAxes(domain.Point{X: box.Min.X + box.Size.W, Y: box.Min.Y + box.Size.H}, swap)
		if a.Y < high && low < b.Y {
			blocked = append(blocked, labelAxisSpan(start.X+step, end.X-step, labelSpan{a.X - halfRun - 1, b.X + halfRun + 1}))
		}
	}
	t, ok := availableLabelCenter(blocked)
	if !ok {
		return [4]domain.Point{}, domain.Point{}, false
	}
	center := start.X + step + t*(end.X-start.X-2*step)
	left, right := center-step, center+step
	points := [4]domain.Point{{X: left, Y: start.Y}, {X: left, Y: outside}, {X: right, Y: outside}, {X: right, Y: end.Y}}
	for i, pt := range points {
		points[i] = labelAxes(pt, swap)
	}
	return points, labelAxes(domain.Point{X: center, Y: outside}, swap), true
}

func (p labelPlacement) insertLabelDetour(segment labelSegment, detour [4]domain.Point) {
	for i := 1; i < len(p.edge.Points); i++ {
		if p.edge.Points[i-1] == segment.start && p.edge.Points[i] == segment.end {
			p.edge.Points = slices.Insert(p.edge.Points, i, detour[:]...)
			return
		}
	}
}

func placeFlowchartLabels(g *domain.Graph, opts Options) {
	boxes := make([]domain.Rect, 0, len(g.Nodes)+len(g.Edges))
	for _, node := range g.Nodes {
		boxes = append(boxes, domain.Rect{Min: node.Pos, Size: node.Size})
	}
	face := opts.face()
	for _, edge := range g.Edges {
		if edge.Label == "" || len(edge.Points) < 2 {
			continue
		}
		segments := make([]labelSegment, 0, len(edge.Points)-1)
		for i := 1; i < len(edge.Points); i++ {
			if edge.Points[i-1] != edge.Points[i] {
				segments = append(segments, labelSegment{edge.Points[i-1], edge.Points[i]})
			}
		}
		slices.SortStableFunc(segments, func(a, b labelSegment) int { return cmp.Compare(b.length(), a.length()) })
		placement := labelPlacement{edge: edge, size: labelSize(edge.Label, face, opts.FontSize), boxes: boxes, lines: g.Edges}
		center, ok := placement.positionOnPath(segments)
		if !ok {
			center = placement.outsideLabelPath(segments)
		}
		// Convert the background's center to the renderer's last-line baseline.
		edge.LabelPos = domain.Point{X: center.X, Y: center.Y + placement.size.H/2 - 4}
		box, _ := labelRect(edge, face, opts.FontSize)
		boxes = append(boxes, box)
	}
}
