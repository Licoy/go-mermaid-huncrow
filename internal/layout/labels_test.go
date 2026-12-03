package layout

import (
	"math"
	"strings"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"github.com/zkrebbekx/go-mermaid/internal/domain"
	"github.com/zkrebbekx/go-mermaid/internal/parser"
)

func TestFlowchartWideLabels(t *testing.T) {
	Convey("Given two left-to-right labels wider than the rank gap", t, func() {
		wide := strings.Repeat("long label ", 8)
		g := graphFrom("flowchart LR\nA -->|" + wide + "| B\nA -->|" + wide + "| B")
		res, err := Compute(g, opts)
		So(err, ShouldBeNil)
		laid := res.Flowchart().Graph
		a, b := laid.Nodes[0], laid.Nodes[1]
		first, _ := labelRect(laid.Edges[0], opts.face(), opts.FontSize)
		second, _ := labelRect(laid.Edges[1], opts.face(), opts.FontSize)
		So(first.Size.W, ShouldBeGreaterThan, b.Pos.X-a.Pos.X-a.Size.W)

		Convey("Then both backgrounds fit clear of each other and the nodes", func() {
			So(overlaps(first, second), ShouldBeFalse)
			for _, n := range laid.Nodes {
				box := domain.Rect{Min: n.Pos, Size: n.Size}
				So(overlaps(first, box), ShouldBeFalse)
				So(overlaps(second, box), ShouldBeFalse)
			}
		})

		Convey("Then each label is centered on a segment without changing the edge ports", func() {
			for _, e := range laid.Edges {
				So(e.Points[0].X, ShouldAlmostEqual, a.Pos.X+a.Size.W, 0.01)
				So(e.Points[len(e.Points)-1].X, ShouldAlmostEqual, b.Pos.X, 0.01)
				r, _ := labelRect(e, opts.face(), opts.FontSize)
				cx, cy := r.Min.X+r.Size.W/2, r.Min.Y+r.Size.H/2
				centered := false
				for i := 1; i < len(e.Points); i++ {
					from, to := e.Points[i-1], e.Points[i]
					So(from.X == to.X || from.Y == to.Y, ShouldBeTrue)
					centered = centered || (math.Abs((from.X+to.X)/2-cx) < 0.01 && math.Abs((from.Y+to.Y)/2-cy) < 0.01)
				}
				So(centered, ShouldBeTrue)
			}
		})
	})
}

func TestFlowchartLabelClearsCustomStroke(t *testing.T) {
	Convey("Given a labeled edge beside a parallel link styled with a 12px stroke", t, func() {
		src, _, _, styles := parser.Preprocess("flowchart LR\nA --> B\nA -->|go| B\nlinkStyle 0 stroke-width:12px")
		g := graphFrom(src)
		g.Edges[0].Style = styles.For(0)
		res, err := Compute(g, opts)
		So(err, ShouldBeNil)
		edges := res.Flowchart().Graph.Edges
		background, _ := labelRect(edges[1], opts.face(), opts.FontSize)
		y := edges[0].Points[0].Y

		Convey("Then the whole stroke clears the label background", func() {
			So(edges[0].Style.StrokeWidth, ShouldEqual, "12")
			So(edges[0].Points[len(edges[0].Points)-1].Y, ShouldEqual, y)
			So(background.Min.Y >= y+6 || background.Min.Y+background.Size.H <= y-6, ShouldBeTrue)
		})
	})
}
