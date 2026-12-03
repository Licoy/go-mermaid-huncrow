package render_test

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	mermaid "github.com/zkrebbekx/go-mermaid"
	"github.com/zkrebbekx/go-mermaid/internal/domain"
	"github.com/zkrebbekx/go-mermaid/internal/lexer"
	"github.com/zkrebbekx/go-mermaid/internal/parser"
)

const loginFlowchart = `flowchart LR
  A[开始] --> B{是否登录?}
  B -- 是 --> C[进入工作台]
  B -- 否 --> D[登录页]
  D --> B
  C --> E((结束))`

func TestFlowchartEdgeGeometry(t *testing.T) {
	Convey("Given flowcharts with labeled branches and back edges", t, func() {
		for _, tc := range []struct{ name, source, fixture string }{
			{name: "the login flowchart", source: loginFlowchart},
			{name: "the simple golden flowchart", fixture: "../../testdata/golden/simple.mmd"},
			{name: "the styled golden flowchart", fixture: "../../testdata/golden/styled.mmd"},
		} {
			Convey("When rendering "+tc.name, func() {
				source := tc.source
				if tc.fixture != "" {
					data, err := os.ReadFile(tc.fixture)
					So(err, ShouldBeNil)
					source = string(data)
				}
				graph := parseSourceOrder(source)
				out, err := mermaid.Render(source)
				So(err, ShouldBeNil)
				drawing := readFlowchartSVG(out)
				So(drawing.paths, ShouldHaveLength, len(graph.Edges))
				So(drawing.nodes, ShouldHaveLength, len(graph.Nodes))
				labels := labelBackgrounds(graph, drawing.labels)

				Convey("Then the label backgrounds clear other labels and node bounds", func() {
					So(drawing.labelOverlaps(graph, labels), ShouldBeEmpty)
				})
				Convey("Then the label backgrounds leave the other paths visible", func() {
					So(drawing.coveredPaths(graph, labels), ShouldBeEmpty)
				})
				Convey("Then each path ends within one pixel of its target outline", func() {
					So(drawing.missedTargets(graph), ShouldBeEmpty)
				})
				if tc.fixture == "" {
					Convey("Then the B to D and D to B paths stay disjoint", func() {
						So(drawing.paths[2].crosses(drawing.paths[3]), ShouldBeFalse)
					})
				}
			})
		}
	})
}

func parseSourceOrder(source string) *domain.Graph {
	body, _, _, _ := parser.Preprocess(source)
	tokens, err := lexer.Lex(body)
	So(err, ShouldBeNil)
	graph, err := parser.Parse(tokens)
	So(err, ShouldBeNil)
	return graph
}

type drawnLabel struct {
	edge int
	box  svgBox
}

func labelBackgrounds(graph *domain.Graph, boxes []svgBox) []drawnLabel {
	labels := make([]drawnLabel, 0, len(boxes))
	for index, edge := range graph.Edges {
		if edge.Label != "" {
			So(len(labels), ShouldBeLessThan, len(boxes))
			labels = append(labels, drawnLabel{edge: index, box: boxes[len(labels)]})
		}
	}
	So(boxes, ShouldHaveLength, len(labels))
	return labels
}

type svgBox struct{ left, top, right, bottom float64 }

func (b svgBox) intersects(other svgBox) bool {
	return b.left <= other.right && other.left <= b.right && b.top <= other.bottom && other.top <= b.bottom
}

// clips reports intersection with the closed box by clipping the segment's
// parameter range against each coordinate interval.
func (b svgBox) clips(a, end domain.Point) bool {
	from, to := 0.0, 1.0
	for _, axis := range [][4]float64{
		{a.X, end.X - a.X, b.left, b.right},
		{a.Y, end.Y - a.Y, b.top, b.bottom},
	} {
		start, delta, low, high := axis[0], axis[1], axis[2], axis[3]
		if delta == 0 {
			if start < low || start > high {
				return false
			}
			continue
		}
		enter, exit := (low-start)/delta, (high-start)/delta
		from, to = math.Max(from, math.Min(enter, exit)), math.Min(to, math.Max(enter, exit))
	}
	return from <= to
}

type nodeOutline struct {
	box      svgBox
	vertices []domain.Point
	radius   float64
}

func (n nodeOutline) distance(point domain.Point) float64 {
	if len(n.vertices) > 0 {
		result := math.Inf(1)
		for i, a := range n.vertices {
			b := n.vertices[(i+1)%len(n.vertices)]
			dx, dy := b.X-a.X, b.Y-a.Y
			along := ((point.X-a.X)*dx + (point.Y-a.Y)*dy) / (dx*dx + dy*dy)
			along = math.Max(0, math.Min(1, along))
			result = math.Min(result, math.Hypot(point.X-(a.X+along*dx), point.Y-(a.Y+along*dy)))
		}
		return result
	}
	// A circle is also a rounded square whose corner radius equals half its side.
	halfWidth, halfHeight := (n.box.right-n.box.left)/2, (n.box.bottom-n.box.top)/2
	x := math.Abs(point.X-(n.box.left+halfWidth)) - (halfWidth - n.radius)
	y := math.Abs(point.Y-(n.box.top+halfHeight)) - (halfHeight - n.radius)
	return math.Abs(math.Hypot(math.Max(x, 0), math.Max(y, 0)) + math.Min(math.Max(x, y), 0) - n.radius)
}

type svgPrimitive struct {
	XMLName     xml.Name
	Stroke      string  `xml:"stroke,attr"`
	StrokeWidth float64 `xml:"stroke-width,attr"`
	Path        string  `xml:"d,attr"`
	Points      string  `xml:"points,attr"`
	X           float64 `xml:"x,attr"`
	Y           float64 `xml:"y,attr"`
	Width       float64 `xml:"width,attr"`
	Height      float64 `xml:"height,attr"`
	RX          float64 `xml:"rx,attr"`
	CX          float64 `xml:"cx,attr"`
	CY          float64 `xml:"cy,attr"`
	R           float64 `xml:"r,attr"`
}

type drawnPath struct {
	points []domain.Point
	stroke float64
}

func (p drawnPath) intersects(box svgBox) bool {
	for i, end := range p.points[1:] {
		if box.clips(p.points[i], end) {
			return true
		}
	}
	return false
}

func (p drawnPath) crosses(other drawnPath) bool {
	for i, end := range p.points[1:] {
		start := p.points[i]
		// An axis-aligned segment occupies its entire (degenerate) bounding box.
		So(start.X == end.X || start.Y == end.Y, ShouldBeTrue)
		segment := svgBox{min(start.X, end.X), min(start.Y, end.Y), max(start.X, end.X), max(start.Y, end.Y)}
		if other.intersects(segment) {
			return true
		}
	}
	return false
}

type flowchartDrawing struct {
	labels []svgBox
	nodes  []nodeOutline
	paths  []drawnPath
}

func readFlowchartSVG(out []byte) flowchartDrawing {
	var svg struct {
		Group struct {
			Primitives []svgPrimitive `xml:",any"`
		} `xml:"g"`
	}
	So(xml.Unmarshal(out, &svg), ShouldBeNil)
	var drawing flowchartDrawing
	for _, primitive := range svg.Group.Primitives {
		switch primitive.XMLName.Local {
		case "path":
			points := parseDrawnPoints(primitive.Path, true)
			So(len(points), ShouldBeGreaterThanOrEqualTo, 2)
			drawing.paths = append(drawing.paths, drawnPath{points: points, stroke: primitive.StrokeWidth})
		case "rect":
			box := svgBox{primitive.X, primitive.Y, primitive.X + primitive.Width, primitive.Y + primitive.Height}
			if primitive.Stroke == "" {
				drawing.labels = append(drawing.labels, box)
			} else {
				drawing.nodes = append(drawing.nodes, nodeOutline{box: box, radius: primitive.RX})
			}
		case "circle":
			x, y, r := primitive.CX, primitive.CY, primitive.R
			box := svgBox{x - r, y - r, x + r, y + r}
			drawing.nodes = append(drawing.nodes, nodeOutline{box: box, radius: r})
		case "polygon":
			vertices := parseDrawnPoints(primitive.Points, false)
			So(len(vertices), ShouldBeGreaterThanOrEqualTo, 3)
			box := svgBox{vertices[0].X, vertices[0].Y, vertices[0].X, vertices[0].Y}
			for _, point := range vertices[1:] {
				box.left, box.right = math.Min(box.left, point.X), math.Max(box.right, point.X)
				box.top, box.bottom = math.Min(box.top, point.Y), math.Max(box.bottom, point.Y)
			}
			drawing.nodes = append(drawing.nodes, nodeOutline{box: box, vertices: vertices})
		}
	}
	return drawing
}

func parseDrawnPoints(raw string, path bool) []domain.Point {
	var points []domain.Point
	for i, word := range strings.Fields(raw) {
		if path {
			So(word[0] == "ML"[min(i, 1)], ShouldBeTrue)
			word = word[1:]
		}
		xText, yText, _ := strings.Cut(word, ",")
		x, xErr := strconv.ParseFloat(xText, 64)
		y, yErr := strconv.ParseFloat(yText, 64)
		So(xErr, ShouldBeNil)
		So(yErr, ShouldBeNil)
		points = append(points, domain.Point{X: x, Y: y})
	}
	return points
}

func (d flowchartDrawing) labelOverlaps(graph *domain.Graph, labels []drawnLabel) []string {
	var overlaps []string
	for i, label := range labels {
		name := graph.Edges[label.edge].Label
		for _, other := range labels[i+1:] {
			if label.box.intersects(other.box) {
				overlaps = append(overlaps, fmt.Sprintf("%q at %+v and %q at %+v overlap", name, label.box, graph.Edges[other.edge].Label, other.box))
			}
		}
		for j, node := range d.nodes {
			if label.box.intersects(node.box) {
				overlaps = append(overlaps, fmt.Sprintf("%q at %+v overlaps node %s at %+v", name, label.box, graph.Nodes[j].ID, node.box))
			}
		}
	}
	return overlaps
}

func (d flowchartDrawing) coveredPaths(graph *domain.Graph, labels []drawnLabel) []string {
	var covered []string
	for _, label := range labels {
		for i, path := range d.paths {
			if i == label.edge {
				continue
			}
			half := path.stroke / 2
			box := svgBox{label.box.left - half, label.box.top - half, label.box.right + half, label.box.bottom + half}
			if path.intersects(box) {
				edge := graph.Edges[i]
				covered = append(covered, fmt.Sprintf("%q at %+v covers %s → %s", graph.Edges[label.edge].Label, label.box, edge.From, edge.To))
			}
		}
	}
	return covered
}

func (d flowchartDrawing) missedTargets(graph *domain.Graph) []string {
	nodes := make(map[string]nodeOutline, len(d.nodes))
	for i, node := range graph.Nodes {
		nodes[node.ID] = d.nodes[i]
	}
	var missed []string
	for i, edge := range graph.Edges {
		points := d.paths[i].points
		end := points[len(points)-1]
		if distance := nodes[edge.To].distance(end); distance > 1 {
			missed = append(missed, fmt.Sprintf("%s → %s ends at %v, %.2fpx from target outline", edge.From, edge.To, end, distance))
		}
	}
	return missed
}
