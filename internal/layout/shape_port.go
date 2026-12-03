package layout

import (
	"math"

	"github.com/zkrebbekx/go-mermaid/internal/domain"
)

// flowchartPort intersects the painted outline with the horizontal or vertical
// line through p. Shifting only along the line keeps the endpoint orthogonal.
func flowchartPort(n *lnode, center, p domain.Point, horizontal, positive bool) domain.Point {
	hw, hh := n.w/2, n.h/2
	offset := p.X - center.X
	if horizontal {
		offset = p.Y - center.Y
	}
	poly := portPolygon(n.real.Shape, hw, hh)
	if len(poly) > 0 {
		boundary := polygonPort(poly, offset, horizontal, positive)
		if horizontal {
			p.X = center.X + boundary
		} else {
			p.Y = center.Y + boundary
		}
		return p
	}

	var rx, ry float64
	switch n.real.Shape {
	case domain.ShapeCircle:
		hh, rx, ry = hw, hw, hw
	case domain.ShapeRound:
		rx, ry = math.Min(hw, 6), math.Min(hh, 6)
	case domain.ShapeStadium:
		rx, ry = math.Min(hw, hh), hh
	case domain.ShapeCylinder:
		rx, ry = hw, n.h*0.12
	}
	sign := 1.0
	if !positive {
		sign = -1
	}
	if horizontal {
		p.X = center.X + sign*roundedPort(hw, hh, rx, ry, offset)
	} else {
		p.Y = center.Y + sign*roundedPort(hh, hw, ry, rx, offset)
	}
	return p
}

func roundedPort(primary, cross, rp, rc, offset float64) float64 {
	corner := math.Abs(offset) - (cross - rc)
	if corner <= 0 || rc == 0 {
		return primary
	}
	t := corner / rc
	return primary - rp + rp*math.Sqrt(math.Max(0, 1-t*t))
}

// Vertices are centered and follow the outlines drawn by render.writeNode.
func portPolygon(shape domain.Shape, hw, hh float64) []domain.Point {
	switch shape {
	case domain.ShapeDiamond:
		return []domain.Point{{Y: -hh}, {X: hw}, {Y: hh}, {X: -hw}}
	case domain.ShapeHexagon:
		return []domain.Point{
			{X: -hw}, {X: -hw + hh, Y: -hh}, {X: hw - hh, Y: -hh},
			{X: hw}, {X: hw - hh, Y: hh}, {X: -hw + hh, Y: hh},
		}
	case domain.ShapeParallelogram:
		return []domain.Point{{X: -hw + hh, Y: -hh}, {X: hw, Y: -hh}, {X: hw - hh, Y: hh}, {X: -hw, Y: hh}}
	case domain.ShapeParallelogramAlt:
		return []domain.Point{{X: -hw, Y: -hh}, {X: hw - hh, Y: -hh}, {X: hw, Y: hh}, {X: -hw + hh, Y: hh}}
	case domain.ShapeTrapezoid:
		return []domain.Point{{X: -hw + hh, Y: -hh}, {X: hw - hh, Y: -hh}, {X: hw, Y: hh}, {X: -hw, Y: hh}}
	case domain.ShapeTrapezoidAlt:
		return []domain.Point{{X: -hw, Y: -hh}, {X: hw, Y: -hh}, {X: hw - hh, Y: hh}, {X: -hw + hh, Y: hh}}
	default:
		return nil
	}
}

func polygonPort(poly []domain.Point, offset float64, horizontal, positive bool) float64 {
	extreme, pick := math.Inf(1), math.Min
	if positive {
		extreme, pick = math.Inf(-1), math.Max
	}
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if !horizontal {
			a.X, a.Y = a.Y, a.X
			b.X, b.Y = b.Y, b.X
		}
		if a.Y == b.Y || offset < math.Min(a.Y, b.Y) || offset > math.Max(a.Y, b.Y) {
			continue
		}
		at := (offset - a.Y) / (b.Y - a.Y)
		extreme = pick(extreme, a.X+at*(b.X-a.X))
	}
	return extreme
}
