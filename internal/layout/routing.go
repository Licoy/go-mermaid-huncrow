package layout

import (
	"math"
	"sort"

	"github.com/zkrebbekx/go-mermaid/internal/domain"
)

type flowchartLayout struct {
	layers       [][]*lnode
	chains       map[*domain.Edge][]*lnode
	reversed     []*domain.Edge
	totalPrimary float64
	origin       domain.Point
	opts         Options
}

// Flowchart returns a copy of the result with flowchart-specific edges and
// labels. Renderers which share the ranking stage keep the original geometry.
func (res *Result) Flowchart() *Result {
	f := res.flowchart
	if f.layers == nil {
		return res
	}
	g := *res.Graph
	g.Nodes = make([]*domain.Node, len(res.Graph.Nodes))
	for i, n := range res.Graph.Nodes {
		node := *n
		node.Pos.X -= f.origin.X
		node.Pos.Y -= f.origin.Y
		g.Nodes[i] = &node
	}
	g.Edges = make([]*domain.Edge, len(res.Graph.Edges))
	paths := f.routeEdges(res.Graph)
	for i, e := range res.Graph.Edges {
		edge := *e
		edge.Points = paths[i]
		g.Edges[i] = &edge
	}
	placeFlowchartLabels(&g, f.opts)
	normalizeOrigin(&g, f.opts)
	w, h := bounds(&g, f.opts)
	return &Result{Graph: &g, Width: w, Height: h}
}

type flowAxes struct {
	vertical, flipped bool
	totalPrimary      float64
}

func (a flowAxes) point(primary, cross float64) domain.Point {
	if a.flipped {
		primary = a.totalPrimary - primary
	}
	if a.vertical {
		return domain.Point{X: cross, Y: primary}
	}
	return domain.Point{X: primary, Y: cross}
}

type flowPath struct {
	chain    []*lnode
	from, to *lnode
	cross    []float64
	lanes    []float64
	outer    float64
}

func (f flowchartLayout) routeEdges(g *domain.Graph) [][]domain.Point {
	a := flowAxes{
		vertical:     g.Direction != domain.LeftRight && g.Direction != domain.RightLeft,
		flipped:      g.Direction == domain.BottomTop || g.Direction == domain.RightLeft,
		totalPrimary: f.totalPrimary,
	}
	gaps, outer := f.gaps(a.vertical)
	sideGap := math.Max(f.opts.NodeSep, 2) / 2
	routes, loops := f.buildPaths(g.Edges, outer, sideGap)
	assignFlowPorts(routes, a.vertical)
	assignFlowLanes(routes, gaps)

	paths := make([][]domain.Point, len(routes))
	seenLoops := map[*lnode]int{}
	for i, r := range routes {
		if r.from == nil {
			continue
		}
		if r.from == r.to {
			seenLoops[r.from]++
			frac := float64(seenLoops[r.from]) / float64(loops[r.from]+1)
			paths[i] = flowLoop(r.from, a, sideGap, frac)
			continue
		}
		paths[i] = r.points(a)
	}
	return paths
}

func (f flowchartLayout) buildPaths(edges []*domain.Edge, outer, step float64) ([]flowPath, map[*lnode]int) {
	returning := make(map[*domain.Edge]bool, len(f.reversed))
	for _, e := range f.reversed {
		returning[e] = true
	}
	routes := make([]flowPath, len(edges))
	loops := map[*lnode]int{}
	var returns []*flowPath
	for i, e := range edges {
		chain := f.chains[e]
		if len(chain) < 2 {
			continue
		}
		first, last := chain[0], chain[len(chain)-1]
		switch {
		case first == last:
			routes[i] = flowPath{from: first, to: last}
			loops[first]++
		case returning[e]:
			routes[i] = flowPath{
				from: last, to: first,
				cross: []float64{last.cross, first.cross}, lanes: make([]float64, 2),
			}
			returns = append(returns, &routes[i])
		default:
			r := flowPath{
				chain: chain, from: first, to: last,
				cross: make([]float64, len(chain)), lanes: make([]float64, len(chain)-1),
			}
			for j, n := range chain {
				r.cross[j] = n.cross
			}
			routes[i] = r
		}
	}
	// A return spanning more ranks wraps around the shorter returns.
	sort.SliceStable(returns, func(i, j int) bool {
		a, b := returns[i], returns[j]
		return a.from.rank-a.to.rank < b.from.rank-b.to.rank
	})
	for _, r := range returns {
		outer += step
		r.outer = outer
	}
	return routes, loops
}

type flowPort struct {
	cross     *float64
	toward    float64
	returning bool
}

// The departure and arrival faces are distributed independently. Returns use
// the outermost ports so their short connectors can stay clear of forward edges.
// The longer connectors sit inside the shorter ones at a shared endpoint.
func assignFlowPorts(routes []flowPath, vertical bool) {
	starts, ends := map[*lnode][]flowPort{}, map[*lnode][]flowPort{}
	for _, r := range routes {
		if r.from == r.to {
			continue
		}
		last := len(r.cross) - 1
		startToward, endToward := r.cross[1], r.cross[last-1]
		returning := r.chain == nil
		if returning {
			startToward, endToward = -r.outer, -r.outer
		}
		starts[r.from] = append(starts[r.from], flowPort{&r.cross[0], startToward, returning})
		ends[r.to] = append(ends[r.to], flowPort{&r.cross[last], endToward, returning})
	}
	for _, face := range []map[*lnode][]flowPort{starts, ends} {
		for n, group := range face {
			sort.SliceStable(group, func(i, j int) bool {
				if group[i].returning != group[j].returning {
					return !group[i].returning
				}
				return group[i].toward < group[j].toward
			})
			w := crossSize(n, vertical)
			for i, port := range group {
				frac := float64(i+1)/float64(len(group)+1) - 0.5
				*port.cross = n.cross + w*frac
			}
		}
	}
}

type flowGap struct {
	lo, hi float64
	bends  []flowBend
}

type flowBend struct {
	group int // return departure, forward, return arrival
	order float64
	lane  *float64
}

// There is a gap before the first rank and after the last, used by returns.
// Internal gaps are measured between whole rank bands, including taller peers.
func (f flowchartLayout) gaps(vertical bool) ([]flowGap, float64) {
	gaps := make([]flowGap, len(f.layers)+1)
	var outer float64
	for i, layer := range f.layers {
		var half float64
		for _, n := range layer {
			half = math.Max(half, primarySize(n, vertical)/2)
			outer = math.Max(outer, n.cross+crossSize(n, vertical)/2)
		}
		if len(layer) > 0 {
			gaps[i].hi = layer[0].pc - half
			gaps[i+1].lo = layer[0].pc + half
		}
	}
	margin := math.Max(f.opts.RankSep, 2)
	gaps[0].lo = gaps[0].hi - margin
	last := &gaps[len(gaps)-1]
	last.hi = last.lo + margin
	return gaps, outer
}

func assignFlowLanes(routes []flowPath, gaps []flowGap) {
	for _, r := range routes {
		if r.from == r.to {
			continue
		}
		if r.chain == nil {
			source, target := &gaps[r.from.rank+1], &gaps[r.to.rank]
			// Both elbows of an outer return sit beyond the inner return's
			// primary span.
			source.bends = append(source.bends, flowBend{group: -1, order: r.outer, lane: &r.lanes[0]})
			target.bends = append(target.bends, flowBend{group: 1, order: -r.outer, lane: &r.lanes[1]})
			continue
		}
		for i, n := range r.chain[1:] {
			if from, to := r.cross[i], r.cross[i+1]; from != to {
				// Positive bends start from the outermost port first, and
				// negative bends from the innermost first.
				order := from
				if to > from {
					order = -from
				}
				gaps[n.rank].bends = append(gaps[n.rank].bends, flowBend{order: order, lane: &r.lanes[i]})
			}
		}
	}
	for _, g := range gaps {
		sort.SliceStable(g.bends, func(i, j int) bool {
			a, b := g.bends[i], g.bends[j]
			if a.group != b.group {
				return a.group < b.group
			}
			return a.order < b.order
		})
		for i, b := range g.bends {
			frac := float64(i+1) / float64(len(g.bends)+1)
			*b.lane = g.lo + (g.hi-g.lo)*frac
		}
	}
}

func (r flowPath) points(a flowAxes) []domain.Point {
	first, last := r.cross[0], r.cross[len(r.cross)-1]
	pts := []domain.Point{a.point(r.from.pc, first)}
	if r.chain == nil {
		pts = append(pts, a.point(r.lanes[0], first), a.point(r.lanes[0], r.outer),
			a.point(r.lanes[1], r.outer), a.point(r.lanes[1], last), a.point(r.to.pc, last))
	} else {
		for i, n := range r.chain[1:] {
			if from, to := r.cross[i], r.cross[i+1]; from != to {
				pts = append(pts, a.point(r.lanes[i], from), a.point(r.lanes[i], to))
			}
			pts = append(pts, a.point(n.pc, r.cross[i+1]))
		}
	}
	pts[0] = flowchartPort(r.from, a.point(r.from.pc, r.from.cross), pts[0], !a.vertical, !a.flipped)
	pts[len(pts)-1] = flowchartPort(r.to, a.point(r.to.pc, r.to.cross), pts[len(pts)-1], !a.vertical, a.flipped)
	return compactFlowPath(pts)
}

func flowLoop(n *lnode, a flowAxes, gap, frac float64) []domain.Point {
	half := primarySize(n, a.vertical) / 2
	c := a.point(n.pc, n.cross)
	p1 := n.pc - frac*half
	p2 := n.pc + frac*half
	outer := n.cross + crossSize(n, a.vertical)/2 + gap*frac
	return []domain.Point{
		flowchartPort(n, c, a.point(p1, n.cross), a.vertical, true),
		a.point(p1, outer), a.point(p2, outer),
		flowchartPort(n, c, a.point(p2, n.cross), a.vertical, true),
	}
}

// Dummy waypoints on a straight segment do not split it for label placement.
func compactFlowPath(pts []domain.Point) []domain.Point {
	out := pts[:1]
	for _, p := range pts[1:] {
		last := len(out) - 1
		if p == out[last] {
			continue
		}
		if last > 0 && (out[last-1].X == out[last].X && p.X == out[last].X ||
			out[last-1].Y == out[last].Y && p.Y == out[last].Y) {
			out[last] = p
			continue
		}
		out = append(out, p)
	}
	return out
}
