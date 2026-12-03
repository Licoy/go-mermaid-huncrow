package layout

import (
	"math"
	"testing"

	"github.com/zkrebbekx/go-mermaid/internal/domain"
)

func TestFlowchartFanChannels(t *testing.T) {
	for _, direction := range []string{"TD", "BT", "LR", "RL"} {
		t.Run(direction, func(t *testing.T) {
			g := graphFrom("flowchart " + direction + "\nA --> B & C & D\nB & C & D --> E")
			res, err := Compute(g, opts)
			if err != nil {
				t.Fatal(err)
			}
			edges := res.Flowchart().Graph.Edges
			if len(edges) != 6 {
				t.Fatalf("expected six edges, got %d", len(edges))
			}
			axes := func(p domain.Point) (primary, cross float64) { return p.Y, p.X }
			if direction == "LR" || direction == "RL" {
				axes = func(p domain.Point) (primary, cross float64) { return p.X, p.Y }
			}
			for group := 0; group < 2; group++ {
				ports := map[float64]bool{}
				channels := map[float64]bool{}
				for _, edge := range edges[group*3 : (group+1)*3] {
					index, step := 0, 1
					if group == 1 {
						index, step = len(edge.Points)-1, -1
					}
					_, port := axes(edge.Points[index])
					if ports[port] {
						t.Fatalf("edge %s → %s shares port %g", edge.From, edge.To, port)
					}
					ports[port] = true
					if len(edge.Points) < 4 {
						continue
					}
					channel, _ := axes(edge.Points[index+step])
					if channels[channel] {
						t.Fatalf("edge %s → %s shares bend channel %g", edge.From, edge.To, channel)
					}
					channels[channel] = true
				}
				if len(channels) < 2 {
					t.Fatalf("expected at least two bend channels for three branches, got %v", channels)
				}
			}
		})
	}
}

func TestFlowchartReturnAndLoopPorts(t *testing.T) {
	for _, direction := range []string{"TD", "BT", "LR", "RL"} {
		t.Run(direction, func(t *testing.T) {
			src := "flowchart " + direction + "\nA{Choice} --> B((Return))\nB --> A\nB --> B"
			res, err := Compute(graphFrom(src), opts)
			if err != nil {
				t.Fatal(err)
			}
			g := res.Flowchart().Graph
			for _, edge := range g.Edges {
				if len(edge.Points) < 2 {
					t.Fatalf("edge %s → %s is missing a routed segment", edge.From, edge.To)
				}
				for i, next := range edge.Points[1:] {
					cur := edge.Points[i]
					if cur == next || cur.X != next.X && cur.Y != next.Y {
						t.Fatalf("edge %s → %s has non-orthogonal segment %v to %v", edge.From, edge.To, cur, next)
					}
				}
				checkPort := func(id string, point domain.Point) {
					t.Helper()
					node := g.NodeByID(id)
					center := node.Center()
					dx, dy := math.Abs(point.X-center.X), math.Abs(point.Y-center.Y)
					ratio := dx/(node.Size.W/2) + dy/(node.Size.H/2)
					if node.Shape == domain.ShapeCircle {
						ratio = math.Hypot(dx, dy) / (node.Size.W / 2)
					}
					if math.Abs(ratio-1) > 0.001 {
						t.Errorf("edge %s → %s port %v misses %s outline", edge.From, edge.To, point, id)
					}
				}
				checkPort(edge.From, edge.Points[0])
				checkPort(edge.To, edge.Points[len(edge.Points)-1])
			}
		})
	}
}

func TestFlowchartNestedReturns(t *testing.T) {
	for _, tc := range []struct{ name, source string }{
		{"same pair", "A --> B\nB --> A\nB --> A"},
		{"shared source", "A --> B --> C\nC --> A\nC --> B"},
		{"shared target", "A --> B --> C\nB --> A\nC --> A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Compute(graphFrom("flowchart TD\n"+tc.source), opts)
			if err != nil {
				t.Fatal(err)
			}
			edges := res.Flowchart().Graph.Edges
			a, b := edges[len(edges)-2], edges[len(edges)-1]
			overlaps := func(p, q, r, s float64) bool {
				return min(p, q) <= max(r, s) && min(r, s) <= max(p, q)
			}
			for i, aEnd := range a.Points[1:] {
				for j, bEnd := range b.Points[1:] {
					aStart, bStart := a.Points[i], b.Points[j]
					if overlaps(aStart.X, aEnd.X, bStart.X, bEnd.X) &&
						overlaps(aStart.Y, aEnd.Y, bStart.Y, bEnd.Y) {
						t.Fatalf("return paths cross: %v and %v", a.Points, b.Points)
					}
				}
			}
		})
	}
}
