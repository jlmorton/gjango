package gis

import (
	"math"
	"sort"
	"unsafe"
)

// Buffer style constants matching GEOS.
const (
	BufferCapRound  = 1
	BufferCapFlat   = 2
	BufferCapSquare = 3

	BufferJoinRound = 1
	BufferJoinMitre = 2
	BufferJoinBevel = 3
)

// --- Metrics: Area, Length, Perimeter, Distance, HausdorffDistance ---

func ringSignedArea(cs []Coord) float64 {
	if len(cs) < 3 {
		return 0
	}
	sum := 0.0
	for i := 0; i < len(cs)-1; i++ {
		sum += cs[i].X*cs[i+1].Y - cs[i+1].X*cs[i].Y
	}
	return 0.5 * sum
}

// Area returns the planar area of g.
func (g *GEOSGeometry) Area() float64 {
	if g == nil || g.Empty() {
		return 0
	}
	switch g.typeID {
	case GeomTypePolygon:
		if len(g.rings) == 0 {
			return 0
		}
		a := math.Abs(ringSignedArea(g.rings[0].coords.coords))
		for _, h := range g.rings[1:] {
			a -= math.Abs(ringSignedArea(h.coords.coords))
		}
		if a < 0 {
			return 0
		}
		return a
	case GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		total := 0.0
		for _, ch := range g.geoms {
			total += ch.Area()
		}
		return total
	default:
		return 0
	}
}

func lineLength2D(cs []Coord) float64 {
	if len(cs) < 2 {
		return 0
	}
	total := 0.0
	for i := 0; i < len(cs)-1; i++ {
		total += math.Hypot(cs[i+1].X-cs[i].X, cs[i+1].Y-cs[i].Y)
	}
	return total
}

func lineLength3D(cs []Coord) float64 {
	if len(cs) < 2 {
		return 0
	}
	total := 0.0
	for i := 0; i < len(cs)-1; i++ {
		dx := cs[i+1].X - cs[i].X
		dy := cs[i+1].Y - cs[i].Y
		dz := cs[i+1].Z - cs[i].Z
		total += math.Sqrt(dx*dx + dy*dy + dz*dz)
	}
	return total
}

// Length returns the 2D length (or perimeter for Polygon).
func (g *GEOSGeometry) Length() float64 {
	if g == nil || g.Empty() {
		return 0
	}
	switch g.typeID {
	case GeomTypeLineString, GeomTypeLinearRing:
		return lineLength2D(g.coords.coords)
	case GeomTypePolygon:
		total := 0.0
		for _, r := range g.rings {
			total += lineLength2D(r.coords.coords)
		}
		return total
	case GeomTypeMultiLineString, GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		total := 0.0
		for _, ch := range g.geoms {
			total += ch.Length()
		}
		return total
	default:
		return 0
	}
}

// Length3D returns 3D length when Z coordinates are present.
func (g *GEOSGeometry) Length3D() float64 {
	if g == nil || g.Empty() {
		return 0
	}
	if !g.HasZ() {
		return g.Length()
	}
	switch g.typeID {
	case GeomTypeLineString, GeomTypeLinearRing:
		return lineLength3D(g.coords.coords)
	case GeomTypePolygon:
		total := 0.0
		for _, r := range g.rings {
			total += lineLength3D(r.coords.coords)
		}
		return total
	case GeomTypeMultiLineString, GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		total := 0.0
		for _, ch := range g.geoms {
			total += ch.Length3D()
		}
		return total
	default:
		return 0
	}
}

// Perimeter returns the perimeter for Polygon/MultiPolygon (0 for Point/LineString).
func (g *GEOSGeometry) Perimeter() float64 {
	if g == nil || g.Empty() {
		return 0
	}
	switch g.typeID {
	case GeomTypePolygon:
		return g.Length()
	case GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		total := 0.0
		for _, ch := range g.geoms {
			total += ch.Perimeter()
		}
		return total
	default:
		return 0
	}
}

func pointToSegDist(p, a, b pt2) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	len2 := dx*dx + dy*dy
	if len2 == 0 {
		return p.dist(a)
	}
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / len2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	proj := pt2{a.x + t*dx, a.y + t*dy}
	return p.dist(proj)
}

func segToSegDist(s1, s2 seg2) float64 {
	k, _, _ := segIntersect(s1.a, s1.b, s2.a, s2.b)
	if k != 0 {
		return 0
	}
	d1 := pointToSegDist(s1.a, s2.a, s2.b)
	d2 := pointToSegDist(s1.b, s2.a, s2.b)
	d3 := pointToSegDist(s2.a, s1.a, s1.b)
	d4 := pointToSegDist(s2.b, s1.a, s1.b)
	return math.Min(math.Min(d1, d2), math.Min(d3, d4))
}

// Distance returns the minimum 2D Euclidean distance between g and other.
func (g *GEOSGeometry) Distance(other *GEOSGeometry) float64 {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return 0
	}
	if g.Intersects(other) {
		return 0
	}
	ta := extractTopo(g)
	tb := extractTopo(other)

	minD := math.Inf(1)
	update := func(d float64) {
		if d < minD {
			minD = d
		}
	}

	aSegs := append(ta.lineSegs(), ta.polySegs()...)
	bSegs := append(tb.lineSegs(), tb.polySegs()...)

	// Point vs Point
	for _, pa := range ta.pts {
		for _, pb := range tb.pts {
			update(pa.dist(pb))
		}
		for _, sb := range bSegs {
			update(pointToSegDist(pa, sb.a, sb.b))
		}
	}
	for _, pb := range tb.pts {
		for _, sa := range aSegs {
			update(pointToSegDist(pb, sa.a, sa.b))
		}
	}
	for _, sa := range aSegs {
		for _, sb := range bSegs {
			update(segToSegDist(sa, sb))
		}
	}
	if math.IsInf(minD, 1) {
		return 0
	}
	return minD
}

// HausdorffDistance returns the discrete Hausdorff distance between vertices of g and other.
func (g *GEOSGeometry) HausdorffDistance(other *GEOSGeometry) float64 {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return 0
	}
	var ptsA, ptsB []pt2
	g.visitCoords(func(c Coord) { ptsA = append(ptsA, pt2{c.X, c.Y}) })
	other.visitCoords(func(c Coord) { ptsB = append(ptsB, pt2{c.X, c.Y}) })
	directed := func(u, v []pt2) float64 {
		best := 0.0
		for _, a := range u {
			nearest := math.Inf(1)
			for _, b := range v {
				if d := a.dist(b); d < nearest {
					nearest = d
				}
			}
			if nearest > best {
				best = nearest
			}
		}
		return best
	}
	return math.Max(directed(ptsA, ptsB), directed(ptsB, ptsA))
}

// --- Centroid, PointOnSurface, Envelope, ConvexHull, BoundingCircle ---

func ringCentroidAndArea(cs []Coord) (cx, cy, area float64) {
	if len(cs) < 3 {
		return 0, 0, 0
	}
	ox, oy := cs[0].X, cs[0].Y
	s := 0.0
	tx, ty := 0.0, 0.0
	for i := 0; i < len(cs)-1; i++ {
		x0, y0 := cs[i].X-ox, cs[i].Y-oy
		x1, y1 := cs[i+1].X-ox, cs[i+1].Y-oy
		cross := x0*y1 - x1*y0
		s += cross
		tx += (x0 + x1) * cross
		ty += (y0 + y1) * cross
	}
	area = 0.5 * s
	if math.Abs(area) < 1e-18 {
		return ox, oy, 0
	}
	return ox + tx/(6*area), oy + ty/(6*area), area
}

// Centroid returns the geometric centroid of g.
func (g *GEOSGeometry) Centroid() *GEOSGeometry {
	if g == nil || g.Empty() {
		return MustPoint()
	}
	ta := extractTopo(g)
	var out *GEOSGeometry
	if len(ta.polys) > 0 {
		totalArea := 0.0
		sx, sy := 0.0, 0.0
		for _, p := range ta.polys {
			if len(p.rings) == 0 {
				continue
			}
			cx0, cy0, a0 := ringCentroidAndArea(p.rings[0].coords.coords)
			a0 = math.Abs(a0)
			totalArea += a0
			sx += cx0 * a0
			sy += cy0 * a0
			for _, h := range p.rings[1:] {
				cxh, cyh, ah := ringCentroidAndArea(h.coords.coords)
				ah = math.Abs(ah)
				totalArea -= ah
				sx -= cxh * ah
				sy -= cyh * ah
			}
		}
		if math.Abs(totalArea) > 1e-18 {
			out = MustPoint(sx/totalArea, sy/totalArea)
		}
	} else if len(ta.lines) > 0 {
		totalLen := 0.0
		sx, sy := 0.0, 0.0
		for _, s := range ta.lineSegs() {
			l := s.a.dist(s.b)
			totalLen += l
			sx += (s.a.x + s.b.x) / 2 * l
			sy += (s.a.y + s.b.y) / 2 * l
		}
		if totalLen > 0 {
			out = MustPoint(sx/totalLen, sy/totalLen)
		}
	} else if len(ta.pts) > 0 {
		sx, sy := 0.0, 0.0
		for _, p := range ta.pts {
			sx += p.x
			sy += p.y
		}
		out = MustPoint(sx/float64(len(ta.pts)), sy/float64(len(ta.pts)))
	}
	if out == nil {
		ext := g.Extent()
		out = MustPoint((ext[0]+ext[2])/2, (ext[1]+ext[3])/2)
	}
	if g.hasSRID {
		out.SetSRID(g.srid)
	}
	return out
}

// PointOnSurface returns a point guaranteed to lie on the interior of g.
func (g *GEOSGeometry) PointOnSurface() *GEOSGeometry {
	if g == nil || g.Empty() {
		return MustPoint()
	}
	c := g.Centroid()
	if g.typeID == GeomTypePolygon && c != nil && !c.Empty() {
		cc := c.coords.coords[0]
		if pointInPolygon(pt2{cc.X, cc.Y}, g) > 0 {
			return c
		}
	}
	switch g.typeID {
	case GeomTypePoint:
		res := g.Clone()
		return res
	case GeomTypeLineString, GeomTypeLinearRing:
		cs := g.coords.coords
		mid := cs[len(cs)/2]
		out := MustPoint(mid.X, mid.Y)
		if g.hasSRID {
			out.SetSRID(g.srid)
		}
		return out
	case GeomTypePolygon:
		// Scanline across y-midpoint of bounding box
		ext := g.Extent()
		yMid := (ext[1] + ext[3]) / 2
		for _, yFrac := range []float64{0.5, 0.25, 0.75, 0.1, 0.9} {
			y := ext[1] + (ext[3]-ext[1])*yFrac
			var xs []float64
			for _, r := range g.rings {
				cs := r.coords.coords
				for i := 0; i < len(cs)-1; i++ {
					y1, y2 := cs[i].Y, cs[i+1].Y
					if (y1 <= y && y2 > y) || (y2 <= y && y1 > y) {
						x := cs[i].X + (y-y1)*(cs[i+1].X-cs[i].X)/(y2-y1)
						xs = append(xs, x)
					}
				}
			}
			sort.Float64s(xs)
			bestSpan := -1.0
			bestX := 0.0
			for i := 0; i+1 < len(xs); i += 2 {
				span := xs[i+1] - xs[i]
				if span > bestSpan {
					bestSpan = span
					bestX = (xs[i] + xs[i+1]) / 2
				}
			}
			if bestSpan > 0 {
				out := MustPoint(bestX, y)
				if g.hasSRID {
					out.SetSRID(g.srid)
				}
				return out
			}
		}
		_ = yMid
		v := g.rings[0].coords.coords[0]
		out := MustPoint(v.X, v.Y)
		if g.hasSRID {
			out.SetSRID(g.srid)
		}
		return out
	default:
		for _, ch := range g.geoms {
			if !ch.Empty() {
				return ch.PointOnSurface()
			}
		}
		return c
	}
}

// Envelope returns the axis-aligned bounding geometry of g.
func (g *GEOSGeometry) Envelope() *GEOSGeometry {
	if g == nil || g.Empty() {
		return MustPoint()
	}
	ext := g.Extent()
	var out *GEOSGeometry
	if ext[0] == ext[2] && ext[1] == ext[3] {
		out = MustPoint(ext[0], ext[1])
	} else if ext[0] == ext[2] || ext[1] == ext[3] {
		out, _ = NewLineString([]Coord{{X: ext[0], Y: ext[1]}, {X: ext[2], Y: ext[3]}})
	} else {
		out = PolygonFromBBox(ext[0], ext[1], ext[2], ext[3])
	}
	if g.hasSRID {
		out.SetSRID(g.srid)
	}
	return out
}

// ConvexHull computes the convex hull of g using Andrew's monotone chain algorithm.
func (g *GEOSGeometry) ConvexHull() *GEOSGeometry {
	if g == nil || g.Empty() {
		return MustPoint()
	}
	var pts []pt2
	g.visitCoords(func(c Coord) { pts = append(pts, pt2{c.X, c.Y}) })
	if len(pts) == 0 {
		return MustPoint()
	}
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].x != pts[j].x {
			return pts[i].x < pts[j].x
		}
		return pts[i].y < pts[j].y
	})
	// Deduplicate
	uniq := []pt2{pts[0]}
	for _, p := range pts[1:] {
		if !p.eq(uniq[len(uniq)-1]) {
			uniq = append(uniq, p)
		}
	}
	var out *GEOSGeometry
	if len(uniq) == 1 {
		out = MustPoint(uniq[0].x, uniq[0].y)
	} else if len(uniq) == 2 {
		out, _ = NewLineString([]Coord{{X: uniq[0].x, Y: uniq[0].y}, {X: uniq[1].x, Y: uniq[1].y}})
	} else {
		cross := func(o, a, b pt2) float64 {
			return (a.x-o.x)*(b.y-o.y) - (a.y-o.y)*(b.x-o.x)
		}
		var lower, upper []pt2
		for _, p := range uniq {
			for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
				lower = lower[:len(lower)-1]
			}
			lower = append(lower, p)
		}
		for i := len(uniq) - 1; i >= 0; i-- {
			p := uniq[i]
			for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
				upper = upper[:len(upper)-1]
			}
			upper = append(upper, p)
		}
		hull := append(lower[:len(lower)-1], upper[:len(upper)-1]...)
		if len(hull) < 3 {
			out, _ = NewLineString([]Coord{{X: uniq[0].x, Y: uniq[0].y}, {X: uniq[len(uniq)-1].x, Y: uniq[len(uniq)-1].y}})
		} else {
			cs := make([]Coord, len(hull)+1)
			for i, p := range hull {
				cs[i] = Coord{X: p.x, Y: p.y}
			}
			cs[len(hull)] = cs[0]
			lr, _ := NewLinearRing(cs)
			out, _ = NewPolygon(lr)
		}
	}
	if g.hasSRID {
		out.SetSRID(g.srid)
	}
	return out
}

// BoundingCircle returns the minimum bounding circle polygon (with optional quadsegs).
func (g *GEOSGeometry) BoundingCircle(quadsegs ...int) (*GEOSGeometry, pt2, float64) {
	if g == nil || g.Empty() {
		return MustPoint(), pt2{}, 0
	}
	qs := 48
	if len(quadsegs) > 0 && quadsegs[0] > 0 {
		qs = quadsegs[0]
	}
	var pts []pt2
	g.visitCoords(func(c Coord) { pts = append(pts, pt2{c.X, c.Y}) })
	center, radius := minEnclosingCircle(pts)
	if radius == 0 {
		p := MustPoint(center.x, center.y)
		if g.hasSRID {
			p.SetSRID(g.srid)
		}
		return p, center, 0
	}
	steps := qs * 4
	cs := make([]Coord, steps+1)
	for i := 0; i < steps; i++ {
		ang := 2 * math.Pi * float64(i) / float64(steps)
		cs[i] = Coord{X: center.x + radius*math.Cos(ang), Y: center.y + radius*math.Sin(ang)}
	}
	cs[steps] = cs[0]
	lr, _ := NewLinearRing(cs)
	poly, _ := NewPolygon(lr)
	if g.hasSRID {
		poly.SetSRID(g.srid)
	}
	return poly, center, radius
}

func minEnclosingCircle(pts []pt2) (pt2, float64) {
	if len(pts) == 0 {
		return pt2{}, 0
	}
	if len(pts) == 1 {
		return pts[0], 0
	}
	circleFrom2 := func(a, b pt2) (pt2, float64) {
		c := pt2{(a.x + b.x) / 2, (a.y + b.y) / 2}
		return c, c.dist(a)
	}
	circleFrom3 := func(a, b, c pt2) (pt2, float64) {
		d := 2 * (a.x*(b.y-c.y) + b.x*(c.y-a.y) + c.x*(a.y-b.y))
		if math.Abs(d) < 1e-15 {
			c1, r1 := circleFrom2(a, b)
			c2, r2 := circleFrom2(b, c)
			c3, r3 := circleFrom2(a, c)
			if r1 >= r2 && r1 >= r3 {
				return c1, r1
			}
			if r2 >= r3 {
				return c2, r2
			}
			return c3, r3
		}
		ux := ((a.x*a.x+a.y*a.y)*(b.y-c.y) + (b.x*b.x+b.y*b.y)*(c.y-a.y) + (c.x*c.x+c.y*c.y)*(a.y-b.y)) / d
		uy := ((a.x*a.x+a.y*a.y)*(c.x-b.x) + (b.x*b.x+b.y*b.y)*(a.x-c.x) + (c.x*c.x+c.y*c.y)*(b.x-a.x)) / d
		center := pt2{ux, uy}
		return center, center.dist(a)
	}
	c := pts[0]
	r := 0.0
	for i := 1; i < len(pts); i++ {
		if pts[i].dist(c) > r+1e-12 {
			c = pts[i]
			r = 0
			for j := 0; j < i; j++ {
				if pts[j].dist(c) > r+1e-12 {
					c, r = circleFrom2(pts[i], pts[j])
					for k := 0; k < j; k++ {
						if pts[k].dist(c) > r+1e-12 {
							c, r = circleFrom3(pts[i], pts[j], pts[k])
						}
					}
				}
			}
		}
	}
	return c, r
}

// --- Buffer & BufferWithStyle ---

// Buffer expands or contracts g by width using quadsegs (default 8).
func (g *GEOSGeometry) Buffer(width float64, quadsegs ...int) *GEOSGeometry {
	qs := 8
	if len(quadsegs) > 0 && quadsegs[0] > 0 {
		qs = quadsegs[0]
	}
	return g.BufferWithStyle(width, qs, BufferCapRound, BufferJoinRound, 5.0)
}

// BufferWithStyle computes a buffered Polygon/MultiPolygon with explicit cap/join style.
func (g *GEOSGeometry) BufferWithStyle(width float64, quadsegs, endCapStyle, joinStyle int, mitreLimit float64) *GEOSGeometry {
	if g == nil || g.Empty() {
		p, _ := NewPolygon()
		if g != nil && g.hasSRID {
			p.SetSRID(g.srid)
		}
		return p
	}
	if quadsegs <= 0 {
		quadsegs = 8
	}
	if width == 0 {
		return g.Clone()
	}

	var pieces []*GEOSGeometry
	ta := extractTopo(g)

	// Point buffers
	for _, pt := range ta.pts {
		if width > 0 {
			pieces = append(pieces, bufferPoint(pt, width, quadsegs, endCapStyle))
		}
	}
	// Line buffers
	for _, line := range ta.lines {
		if width > 0 {
			pieces = append(pieces, bufferLineString(line, width, quadsegs, endCapStyle, joinStyle, mitreLimit))
		}
	}
	// Polygon buffers
	for _, poly := range ta.polys {
		if width > 0 {
			extBuf := bufferClosedRing(poly.rings[0].coords.coords, width, quadsegs, joinStyle, mitreLimit)
			pieces = append(pieces, extBuf)
		} else {
			shrunk := bufferClosedRing(poly.rings[0].coords.coords, width, quadsegs, joinStyle, mitreLimit)
			if shrunk != nil && !shrunk.Empty() {
				pieces = append(pieces, shrunk)
			}
		}
	}

	if len(pieces) == 0 {
		p, _ := NewPolygon()
		if g.hasSRID {
			p.SetSRID(g.srid)
		}
		return p
	}
	res := pieces[0]
	for _, p := range pieces[1:] {
		res = res.Union(p)
	}
	if g.hasSRID {
		res.SetSRID(g.srid)
	}
	return res
}

func bufferPoint(p pt2, r float64, quadsegs, capStyle int) *GEOSGeometry {
	if capStyle == BufferCapSquare {
		return PolygonFromBBox(p.x-r, p.y-r, p.x+r, p.y+r)
	}
	steps := quadsegs * 4
	cs := make([]Coord, steps+1)
	for i := 0; i < steps; i++ {
		ang := -2 * math.Pi * float64(i) / float64(steps)
		cs[i] = Coord{X: p.x + r*math.Cos(ang), Y: p.y + r*math.Sin(ang)}
	}
	cs[steps] = cs[0]
	lr, _ := NewLinearRing(cs)
	poly, _ := NewPolygon(lr)
	return poly
}

func bufferSegment(a, b pt2, r float64, quadsegs, capStyle int) *GEOSGeometry {
	dx, dy := b.x-a.x, b.y-a.y
	l := math.Hypot(dx, dy)
	if l < 1e-12 {
		return bufferPoint(a, r, quadsegs, capStyle)
	}
	ux, uy := dx/l, dy/l
	nx, ny := -uy*r, ux*r
	var cs []Coord
	switch capStyle {
	case BufferCapFlat:
		cs = []Coord{
			{X: a.x + nx, Y: a.y + ny},
			{X: b.x + nx, Y: b.y + ny},
			{X: b.x - nx, Y: b.y - ny},
			{X: a.x - nx, Y: a.y - ny},
		}
	case BufferCapSquare:
		cs = []Coord{
			{X: a.x - ux*r + nx, Y: a.y - uy*r + ny},
			{X: b.x + ux*r + nx, Y: b.y + uy*r + ny},
			{X: b.x + ux*r - nx, Y: b.y + uy*r - ny},
			{X: a.x - ux*r - nx, Y: a.y - uy*r - ny},
		}
	default: // Round
		baseAng := math.Atan2(ny, nx)
		nSteps := quadsegs * 2
		// Semicircle at b
		for i := 0; i <= nSteps; i++ {
			ang := baseAng - math.Pi*float64(i)/float64(nSteps)
			cs = append(cs, Coord{X: b.x + r*math.Cos(ang), Y: b.y + r*math.Sin(ang)})
		}
		// Semicircle at a
		for i := 0; i <= nSteps; i++ {
			ang := baseAng - math.Pi - math.Pi*float64(i)/float64(nSteps)
			cs = append(cs, Coord{X: a.x + r*math.Cos(ang), Y: a.y + r*math.Sin(ang)})
		}
	}
	cs = append(cs, cs[0])
	lr, _ := NewLinearRing(cs)
	poly, _ := NewPolygon(lr)
	return poly
}

func bufferLineString(pts []pt2, r float64, quadsegs, capStyle, joinStyle int, _ float64) *GEOSGeometry {
	if len(pts) < 2 {
		if len(pts) == 1 {
			return bufferPoint(pts[0], r, quadsegs, capStyle)
		}
		p, _ := NewPolygon()
		return p
	}
	var res *GEOSGeometry
	for i := 0; i < len(pts)-1; i++ {
		segPoly := bufferSegment(pts[i], pts[i+1], r, quadsegs, capStyle)
		if res == nil {
			res = segPoly
		} else {
			res = res.Union(segPoly)
		}
		if i > 0 && joinStyle == BufferJoinRound {
			res = res.Union(bufferPoint(pts[i], r, quadsegs, BufferCapRound))
		}
	}
	return res
}

func bufferClosedRing(ring []Coord, width float64, quadsegs, joinStyle int, _ float64) *GEOSGeometry {
	if len(ring) < 4 {
		p, _ := NewPolygon()
		return p
	}
	// Ensure CCW orientation for outward normals
	pts := make([]pt2, len(ring)-1)
	for i := 0; i < len(ring)-1; i++ {
		pts[i] = pt2{ring[i].X, ring[i].Y}
	}
	if ringSignedArea(ring) < 0 {
		for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	if width < 0 {
		// Negative buffer (erosion): inset each edge and intersect half-planes for convex or offset ring
		inset := make([]Coord, 0, len(pts)+1)
		n := len(pts)
		for i := 0; i < n; i++ {
			prev := pts[(i-1+n)%n]
			cur := pts[i]
			next := pts[(i+1)%n]
			e1 := cur.sub(prev)
			e2 := next.sub(cur)
			l1, l2 := math.Hypot(e1.x, e1.y), math.Hypot(e2.x, e2.y)
			if l1 < 1e-12 || l2 < 1e-12 {
				continue
			}
			// Inward normals (left of CCW edges)
			n1 := pt2{-e1.y / l1, e1.x / l1}
			n2 := pt2{-e2.y / l2, e2.x / l2}
			d := -width
			p1 := pt2{prev.x + n1.x*d, prev.y + n1.y*d}
			p2 := pt2{cur.x + n1.x*d, cur.y + n1.y*d}
			q1 := pt2{cur.x + n2.x*d, cur.y + n2.y*d}
			q2 := pt2{next.x + n2.x*d, next.y + n2.y*d}
			ip, ok := lineLineIntersect(p1, p2, q1, q2)
			if ok {
				inset = append(inset, Coord{X: ip.x, Y: ip.y})
			}
		}
		if len(inset) < 3 {
			p, _ := NewPolygon()
			return p
		}
		inset = append(inset, inset[0])
		if ringSignedArea(inset) <= 0 {
			p, _ := NewPolygon()
			return p
		}
		lr, _ := NewLinearRing(inset)
		p, _ := NewPolygon(lr)
		return p
	}

	// Positive buffer: polygon + edge offset strips + corner arcs
	var outCoords []Coord
	n := len(pts)
	for i := 0; i < n; i++ {
		prev := pts[(i-1+n)%n]
		cur := pts[i]
		next := pts[(i+1)%n]
		e1 := cur.sub(prev)
		e2 := next.sub(cur)
		l1, l2 := math.Hypot(e1.x, e1.y), math.Hypot(e2.x, e2.y)
		if l1 < 1e-12 || l2 < 1e-12 {
			continue
		}
		// Outward normals (right of CCW edges)
		n1 := pt2{e1.y / l1, -e1.x / l1}
		n2 := pt2{e2.y / l2, -e2.x / l2}
		ang1 := math.Atan2(n1.y, n1.x)
		ang2 := math.Atan2(n2.y, n2.x)
		// Convex corner check
		if e1.cross(e2) > 0 && joinStyle == BufferJoinRound {
			diff := ang2 - ang1
			for diff < 0 {
				diff += 2 * math.Pi
			}
			steps := int(math.Max(1, math.Round(diff/(math.Pi/2)*float64(quadsegs))))
			for k := 0; k <= steps; k++ {
				a := ang1 + diff*float64(k)/float64(steps)
				outCoords = append(outCoords, Coord{X: cur.x + width*math.Cos(a), Y: cur.y + width*math.Sin(a)})
			}
		} else {
			p1 := pt2{prev.x + n1.x*width, prev.y + n1.y*width}
			p2 := pt2{cur.x + n1.x*width, cur.y + n1.y*width}
			q1 := pt2{cur.x + n2.x*width, cur.y + n2.y*width}
			q2 := pt2{next.x + n2.x*width, next.y + n2.y*width}
			if ip, ok := lineLineIntersect(p1, p2, q1, q2); ok {
				outCoords = append(outCoords, Coord{X: ip.x, Y: ip.y})
			} else {
				outCoords = append(outCoords, Coord{X: p2.x, Y: p2.y})
			}
		}
	}
	if len(outCoords) < 3 {
		p, _ := NewPolygon()
		return p
	}
	outCoords = append(outCoords, outCoords[0])
	lr, _ := NewLinearRing(outCoords)
	p, _ := NewPolygon(lr)
	return p
}

func lineLineIntersect(p1, p2, p3, p4 pt2) (pt2, bool) {
	denom := (p1.x-p2.x)*(p3.y-p4.y) - (p1.y-p2.y)*(p3.x-p4.x)
	if math.Abs(denom) < 1e-14 {
		return pt2{}, false
	}
	t := ((p1.x-p3.x)*(p3.y-p4.y) - (p1.y-p3.y)*(p3.x-p4.x)) / denom
	return pt2{p1.x + t*(p2.x-p1.x), p1.y + t*(p2.y-p1.y)}, true
}

// --- Boolean Set Operations (Union, Intersection, Difference, SymDifference, UnaryUnion) ---

// Face-overlay planar arrangement for exact 2D polygon boolean operations (Union, Intersection, Difference, SymDifference)
// plus segment/point boolean operations!

type planarEdge struct {
	a, b   pt2
	inA    bool
	inB    bool
}

func (g *GEOSGeometry) Union(other *GEOSGeometry) *GEOSGeometry {
	if g == nil || g.Empty() {
		if other == nil {
			return MustPoint()
		}
		return other.Clone()
	}
	if other == nil || other.Empty() {
		return g.Clone()
	}
	if !g.BBOverlaps(other) {
		isPolyA := g.typeID == GeomTypePolygon || g.typeID == GeomTypeMultiPolygon
		isPolyB := other.typeID == GeomTypePolygon || other.typeID == GeomTypeMultiPolygon
		if isPolyA && isPolyB {
			var polys []*GEOSGeometry
			if g.typeID == GeomTypePolygon {
				polys = append(polys, g.Clone())
			} else {
				for _, ch := range g.geoms {
					polys = append(polys, ch.Clone())
				}
			}
			if other.typeID == GeomTypePolygon {
				polys = append(polys, other.Clone())
			} else {
				for _, ch := range other.geoms {
					polys = append(polys, ch.Clone())
				}
			}
			mp, err := NewMultiPolygon(polys...)
			if err == nil {
				if g.hasSRID {
					mp.SetSRID(g.srid)
				}
				return mp
			}
		}
	}
	res := booleanOp(g, other, boolUnion)
	if g.hasSRID {
		res.SetSRID(g.srid)
	}
	return res
}

func (g *GEOSGeometry) Intersection(other *GEOSGeometry) *GEOSGeometry {
	if g == nil || other == nil || g.Empty() || other.Empty() || !g.BBOverlaps(other) {
		gc, _ := NewGeometryCollection()
		return gc
	}
	res := booleanOp(g, other, boolIntersection)
	if g.hasSRID {
		res.SetSRID(g.srid)
	}
	return res
}

func (g *GEOSGeometry) Difference(other *GEOSGeometry) *GEOSGeometry {
	if g == nil || g.Empty() {
		gc, _ := NewGeometryCollection()
		return gc
	}
	if other == nil || other.Empty() || !g.BBOverlaps(other) {
		return g.Clone()
	}
	res := booleanOp(g, other, boolDifference)
	if g.hasSRID {
		res.SetSRID(g.srid)
	}
	return res
}

func (g *GEOSGeometry) SymDifference(other *GEOSGeometry) *GEOSGeometry {
	if g == nil || g.Empty() {
		if other == nil {
			gc, _ := NewGeometryCollection()
			return gc
		}
		return other.Clone()
	}
	if other == nil || other.Empty() {
		return g.Clone()
	}
	res := booleanOp(g, other, boolSymDifference)
	if g.hasSRID {
		res.SetSRID(g.srid)
	}
	return res
}

// UnaryUnion unions all components of a collection/multipolygon.
func (g *GEOSGeometry) UnaryUnion() *GEOSGeometry {
	if g == nil || g.Empty() {
		gc, _ := NewGeometryCollection()
		return gc
	}
	if g.typeID < GeomTypeMultiPoint {
		return g.Clone()
	}
	if len(g.geoms) == 0 {
		gc, _ := NewGeometryCollection()
		return gc
	}
	res := g.geoms[0].Clone()
	for _, ch := range g.geoms[1:] {
		res = res.Union(ch)
	}
	if g.hasSRID {
		res.SetSRID(g.srid)
	}
	return res
}

type boolOpKind int

const (
	boolUnion boolOpKind = iota
	boolIntersection
	boolDifference
	boolSymDifference
)

func booleanOp(a, b *GEOSGeometry, op boolOpKind) *GEOSGeometry {
	ta := extractTopo(a)
	tb := extractTopo(b)

	// Collect 2D polygon result
	var polys []*GEOSGeometry
	if len(ta.polys) > 0 || len(tb.polys) > 0 {
		polys = polyBooleanOp(ta.polys, tb.polys, op)
	}

	// Collect 1D line result (edges of lines not absorbed by resulting polys)
	var linePieces []seg2
	aSegs := ta.lineSegs()
	bSegs := tb.lineSegs()
	aPolySegs := ta.polySegs()
	bPolySegs := tb.polySegs()
	allSegs := make([]seg2, 0, len(aSegs)+len(bSegs)+len(aPolySegs)+len(bPolySegs))
	allSegs = append(allSegs, aSegs...)
	allSegs = append(allSegs, bSegs...)
	allSegs = append(allSegs, aPolySegs...)
	allSegs = append(allSegs, bPolySegs...)

	keepSeg := func(inA, inB bool) bool {
		switch op {
		case boolUnion:
			return inA || inB
		case boolIntersection:
			return inA && inB
		case boolDifference:
			return inA && !inB
		case boolSymDifference:
			return inA != inB
		}
		return false
	}

	// Check line segments from A
	for _, s := range aSegs {
		for _, sub := range splitSegAgainst(s, allSegs) {
			mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
			inA := true
			inB := tb.classifyPoint(mid) >= 0
			if keepSeg(inA, inB) && !pointCoveredByPolys(mid, polys) {
				linePieces = append(linePieces, sub)
			}
		}
	}
	// Check line segments from B (when Union/SymDiff or Intersection)
	if op == boolUnion || op == boolSymDifference {
		for _, s := range bSegs {
			for _, sub := range splitSegAgainst(s, allSegs) {
				mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
				inA := ta.classifyPoint(mid) >= 0
				inB := true
				if keepSeg(inA, inB) && !pointCoveredByPolys(mid, polys) {
					linePieces = append(linePieces, sub)
				}
			}
		}
	}
	// Intersection of two polygons touching along a 1D edge (or polygon edge vs line)
	if op == boolIntersection {
		for _, s := range bSegs {
			for _, sub := range splitSegAgainst(s, allSegs) {
				mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
				if ta.classifyPoint(mid) >= 0 && !pointCoveredByPolys(mid, polys) {
					linePieces = append(linePieces, sub)
				}
			}
		}
		if len(polys) == 0 && len(linePieces) == 0 && len(ta.polys) > 0 && len(tb.polys) > 0 {
			for _, s := range aPolySegs {
				for _, sub := range splitSegAgainst(s, bPolySegs) {
					mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
					if tb.classifyPoint(mid) == 0 {
						linePieces = append(linePieces, sub)
					}
				}
			}
		}
	}

	mergedLines := mergeSegsToLines(linePieces)

	// Collect 0D points
	var pts []pt2
	addPtIfNew := func(p pt2) {
		for _, ex := range pts {
			if ex.eq(p) {
				return
			}
		}
		if pointCoveredByPolys(p, polys) || pointOnLines(p, mergedLines) {
			return
		}
		pts = append(pts, p)
	}
	for _, p := range ta.pts {
		if keepSeg(true, tb.classifyPoint(p) >= 0) {
			addPtIfNew(p)
		}
	}
	for _, p := range tb.pts {
		if keepSeg(ta.classifyPoint(p) >= 0, true) {
			addPtIfNew(p)
		}
	}
	// 0D intersections between line/poly boundaries when result is lower-dim
	if op == boolIntersection && len(polys) == 0 && len(mergedLines) == 0 {
		for _, sa := range append(aSegs, aPolySegs...) {
			for _, sb := range append(bSegs, bPolySegs...) {
				k, p1, _ := segIntersect(sa.a, sa.b, sb.a, sb.b)
				if k == 1 {
					addPtIfNew(p1)
				}
			}
		}
	}

	var results []*GEOSGeometry
	for _, p := range polys {
		results = append(results, p)
	}
	for _, l := range mergedLines {
		results = append(results, l)
	}
	for _, p := range pts {
		results = append(results, MustPoint(p.x, p.y))
	}
	if len(results) == 0 {
		gc, _ := NewGeometryCollection()
		return gc
	}
	if len(results) == 1 {
		return results[0]
	}
	allSame := true
	firstT := results[0].typeID
	for _, r := range results[1:] {
		if r.typeID != firstT {
			allSame = false
			break
		}
	}
	if allSame {
		switch firstT {
		case GeomTypePoint:
			mp, _ := NewMultiPoint(results...)
			return mp
		case GeomTypeLineString:
			mls, _ := NewMultiLineString(results...)
			return mls
		case GeomTypePolygon:
			mp, _ := NewMultiPolygon(results...)
			return mp
		}
	}
	gc, _ := NewGeometryCollection(results...)
	return gc
}

func pointCoveredByPolys(p pt2, polys []*GEOSGeometry) bool {
	for _, poly := range polys {
		if pointInPolygon(p, poly) >= 0 {
			return true
		}
	}
	return false
}

func pointOnLines(p pt2, lines []*GEOSGeometry) bool {
	for _, l := range lines {
		cs := l.coords.coords
		for i := 0; i < len(cs)-1; i++ {
			if pointOnSeg(p, pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}) {
				return true
			}
		}
	}
	return false
}

// polyBooleanOp computes exact 2D polygon boolean operations via planar arrangement splitting & ring walking.
func polyBooleanOp(polysA, polysB []*GEOSGeometry, op boolOpKind) []*GEOSGeometry {
	var segsA, segsB []seg2
	for _, p := range polysA {
		for _, r := range p.rings {
			cs := r.coords.coords
			for i := 0; i < len(cs)-1; i++ {
				a, b := pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}
				if !a.eq(b) {
					segsA = append(segsA, seg2{a, b})
				}
			}
		}
	}
	for _, p := range polysB {
		for _, r := range p.rings {
			cs := r.coords.coords
			for i := 0; i < len(cs)-1; i++ {
				a, b := pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}
				if !a.eq(b) {
					segsB = append(segsB, seg2{a, b})
				}
			}
		}
	}
	allSegs := append(append([]seg2(nil), segsA...), segsB...)

	inPolyList := func(p pt2, list []*GEOSGeometry) bool {
		for _, poly := range list {
			if pointInPolygon(p, poly) > 0 {
				return true
			}
		}
		return false
	}
	keepSide := func(inA, inB bool) bool {
		switch op {
		case boolUnion:
			return inA || inB
		case boolIntersection:
			return inA && inB
		case boolDifference:
			return inA && !inB
		case boolSymDifference:
			return inA != inB
		}
		return false
	}

	// Build oriented boundary edges (interior always on LEFT of edge a->b)
	type dirEdge struct {
		a, b pt2
		used bool
	}
	type edgeKey struct {
		ax, ay, bx, by int64
	}
	snapKey := func(p pt2) (int64, int64) {
		return int64(math.Round(p.x * 1e8)), int64(math.Round(p.y * 1e8))
	}
	seenEdge := map[edgeKey]bool{}
	var edges []dirEdge

	addBoundarySubSeg := func(sub seg2) {
		dx, dy := sub.b.x-sub.a.x, sub.b.y-sub.a.y
		l := math.Hypot(dx, dy)
		if l < 1e-10 {
			return
		}
		mx, my := (sub.a.x+sub.b.x)/2, (sub.a.y+sub.b.y)/2
		eps := math.Min(1e-5, l*0.02)
		nx, ny := -dy/l*eps, dx/l*eps
		leftPt := pt2{mx + nx, my + ny}
		rightPt := pt2{mx - nx, my - ny}

		leftKeep := keepSide(inPolyList(leftPt, polysA), inPolyList(leftPt, polysB))
		rightKeep := keepSide(inPolyList(rightPt, polysA), inPolyList(rightPt, polysB))
		if leftKeep == rightKeep {
			return // interior edge or completely outside edge
		}
		a, b := sub.a, sub.b
		if rightKeep {
			a, b = b, a // orient so interior is on LEFT
		}
		ax, ay := snapKey(a)
		bx, by := snapKey(b)
		if ax == bx && ay == by {
			return
		}
		k := edgeKey{ax, ay, bx, by}
		if seenEdge[k] {
			return
		}
		seenEdge[k] = true
		edges = append(edges, dirEdge{a: a, b: b})
	}

	for _, s := range allSegs {
		for _, sub := range splitSegAgainst(s, allSegs) {
			addBoundarySubSeg(sub)
		}
	}

	// Trace closed rings from directed edges
	type ptKey struct{ x, y int64 }
	outAdj := map[ptKey][]int{}
	for i, e := range edges {
		kx, ky := snapKey(e.a)
		outAdj[ptKey{kx, ky}] = append(outAdj[ptKey{kx, ky}], i)
	}

	var shells, holes [][]Coord
	for i := range edges {
		if edges[i].used {
			continue
		}
		var ring []Coord
		curIdx := i
		for steps := 0; steps <= len(edges)+1; steps++ {
			if edges[curIdx].used {
				break
			}
			edges[curIdx].used = true
			e := edges[curIdx]
			ring = append(ring, Coord{X: e.a.x, Y: e.a.y})
			endX, endY := snapKey(e.b)
			startX, startY := snapKey(edges[i].a)
			if endX == startX && endY == startY {
				ring = append(ring, Coord{X: e.b.x, Y: e.b.y})
				break
			}
			cands := outAdj[ptKey{endX, endY}]
			nextIdx := -1
			// Pick leftmost turn (smallest CW angle from incoming reverse direction)
			inAng := math.Atan2(e.a.y-e.b.y, e.a.x-e.b.x)
			bestDiff := math.Inf(1)
			for _, c := range cands {
				if edges[c].used {
					continue
				}
				outAng := math.Atan2(edges[c].b.y-edges[c].a.y, edges[c].b.x-edges[c].a.x)
				diff := inAng - outAng
				for diff <= 0 {
					diff += 2 * math.Pi
				}
				if diff < bestDiff {
					bestDiff = diff
					nextIdx = c
				}
			}
			if nextIdx < 0 {
				break
			}
			curIdx = nextIdx
		}
		if len(ring) >= 4 {
			first, last := pt2{ring[0].X, ring[0].Y}, pt2{ring[len(ring)-1].X, ring[len(ring)-1].Y}
			if first.eq(last) {
				ring[len(ring)-1] = ring[0]
				sa := ringSignedArea(ring)
				if sa > 1e-12 {
					shells = append(shells, ring)
				} else if sa < -1e-12 {
					holes = append(holes, ring)
				}
			}
		}
	}

	if len(shells) == 0 {
		return nil
	}
	// Assign holes to enclosing shells
	shellHoles := make([][][]Coord, len(shells))
	for _, h := range holes {
		hp := pt2{h[0].X, h[0].Y}
		bestShell := -1
		bestArea := math.Inf(1)
		for si, sh := range shells {
			if pointInRing(hp, sh) >= 0 {
				a := math.Abs(ringSignedArea(sh))
				if a < bestArea {
					bestArea = a
					bestShell = si
				}
			}
		}
		if bestShell >= 0 {
			shellHoles[bestShell] = append(shellHoles[bestShell], h)
		}
	}

	out := make([]*GEOSGeometry, 0, len(shells))
	for si, sh := range shells {
		rings := make([]*GEOSGeometry, 0, 1+len(shellHoles[si]))
		lr, _ := NewLinearRing(sh)
		rings = append(rings, lr)
		for _, h := range shellHoles[si] {
			hlr, _ := NewLinearRing(h)
			rings = append(rings, hlr)
		}
		p, _ := NewPolygon(rings...)
		out = append(out, p)
	}
	return out
}

func mergeSegsToLines(segs []seg2) []*GEOSGeometry {
	if len(segs) == 0 {
		return nil
	}
	// Deduplicate undirected segments
	type uKey struct{ ax, ay, bx, by int64 }
	snap := func(p pt2) (int64, int64) {
		return int64(math.Round(p.x * 1e8)), int64(math.Round(p.y * 1e8))
	}
	seen := map[uKey]bool{}
	var uniq []seg2
	for _, s := range segs {
		ax, ay := snap(s.a)
		bx, by := snap(s.b)
		if ax == bx && ay == by {
			continue
		}
		if ax > bx || (ax == bx && ay > by) {
			ax, ay, bx, by = bx, by, ax, ay
		}
		k := uKey{ax, ay, bx, by}
		if !seen[k] {
			seen[k] = true
			uniq = append(uniq, s)
		}
	}
	used := make([]bool, len(uniq))
	var out []*GEOSGeometry
	for i := range uniq {
		if used[i] {
			continue
		}
		used[i] = true
		chain := []Coord{{X: uniq[i].a.x, Y: uniq[i].a.y}, {X: uniq[i].b.x, Y: uniq[i].b.y}}
		// Extend forward & backward
		extended := true
		for extended {
			extended = false
			for j := range uniq {
				if used[j] {
					continue
				}
				head := pt2{chain[0].X, chain[0].Y}
				tail := pt2{chain[len(chain)-1].X, chain[len(chain)-1].Y}
				if uniq[j].a.eq(tail) {
					chain = append(chain, Coord{X: uniq[j].b.x, Y: uniq[j].b.y})
					used[j] = true
					extended = true
				} else if uniq[j].b.eq(tail) {
					chain = append(chain, Coord{X: uniq[j].a.x, Y: uniq[j].a.y})
					used[j] = true
					extended = true
				} else if uniq[j].b.eq(head) {
					chain = append([]Coord{{X: uniq[j].a.x, Y: uniq[j].a.y}}, chain...)
					used[j] = true
					extended = true
				} else if uniq[j].a.eq(head) {
					chain = append([]Coord{{X: uniq[j].b.x, Y: uniq[j].b.y}}, chain...)
					used[j] = true
					extended = true
				}
			}
		}
		if ls, err := NewLineString(chain); err == nil {
			out = append(out, ls)
		}
	}
	return out
}

// --- LineMerge & Linear Referencing ---

// Merged merges connected LineStrings in a LineString or MultiLineString.
func (g *GEOSGeometry) Merged() (*GEOSGeometry, error) {
	if g == nil {
		return nil, newGEOSException("nil geometry")
	}
	var segs []seg2
	switch g.typeID {
	case GeomTypeLineString:
		cs := deduplicateConsecutive(g.coords.coords)
		ls, err := NewLineString(cs)
		if err == nil && g.hasSRID {
			ls.SetSRID(g.srid)
		}
		return ls, err
	case GeomTypeMultiLineString:
		for _, ch := range g.geoms {
			cs := deduplicateConsecutive(ch.coords.coords)
			for i := 0; i < len(cs)-1; i++ {
				segs = append(segs, seg2{pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}})
			}
		}
		lines := mergeSegsToLines(segs)
		if len(lines) == 0 {
			return NewMultiLineString()
		}
		if len(lines) == 1 {
			if g.hasSRID {
				lines[0].SetSRID(g.srid)
			}
			return lines[0], nil
		}
		mls, err := NewMultiLineString(lines...)
		if err == nil && g.hasSRID {
			mls.SetSRID(g.srid)
		}
		return mls, err
	default:
		return g.Clone(), nil
	}
}

func deduplicateConsecutive(cs []Coord) []Coord {
	if len(cs) == 0 {
		return nil
	}
	out := []Coord{cs[0]}
	for _, c := range cs[1:] {
		last := out[len(out)-1]
		if c.X != last.X || c.Y != last.Y || (c.HasZ && c.Z != last.Z) {
			out = append(out, c)
		}
	}
	return out
}

// Project returns the distance along a LineString/MultiLineString to the closest point to p.
func (g *GEOSGeometry) Project(p *GEOSGeometry) (float64, error) {
	if g == nil || p == nil || p.typeID != GeomTypePoint || p.Empty() {
		return 0, newGEOSException("Project requires LineString/MultiLineString and non-empty Point")
	}
	target := pt2{p.coords.coords[0].X, p.coords.coords[0].Y}
	lines := g.extractLineCoordSeqs()
	if len(lines) == 0 {
		return 0, newGEOSException("Project requires LineString or MultiLineString")
	}
	bestDist := math.Inf(1)
	bestAlong := 0.0
	cum := 0.0
	for _, cs := range lines {
		for i := 0; i < len(cs)-1; i++ {
			a, b := pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}
			dx, dy := b.x-a.x, b.y-a.y
			segLen := math.Hypot(dx, dy)
			t := 0.0
			if segLen > 0 {
				t = ((target.x-a.x)*dx + (target.y-a.y)*dy) / (segLen * segLen)
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			proj := pt2{a.x + t*dx, a.y + t*dy}
			d := target.dist(proj)
			if d < bestDist {
				bestDist = d
				bestAlong = cum + t*segLen
			}
			cum += segLen
		}
	}
	return bestAlong, nil
}

// ProjectNormalized returns Project(p) / Length().
func (g *GEOSGeometry) ProjectNormalized(p *GEOSGeometry) (float64, error) {
	d, err := g.Project(p)
	if err != nil {
		return 0, err
	}
	l := g.Length()
	if l == 0 {
		return 0, nil
	}
	return d / l, nil
}

// Interpolate returns the Point at distance along a LineString/MultiLineString.
func (g *GEOSGeometry) Interpolate(distance float64) (*GEOSGeometry, error) {
	lines := g.extractLineCoordSeqs()
	if len(lines) == 0 {
		return nil, newGEOSException("Interpolate requires LineString or MultiLineString")
	}
	if distance <= 0 {
		c := lines[0][0]
		out := MustPoint(c.X, c.Y)
		if g.hasSRID {
			out.SetSRID(g.srid)
		}
		return out, nil
	}
	rem := distance
	var last Coord
	for _, cs := range lines {
		for i := 0; i < len(cs)-1; i++ {
			a, b := pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}
			segLen := a.dist(b)
			if rem <= segLen || segLen == 0 {
				t := 0.0
				if segLen > 0 {
					t = rem / segLen
				}
				out := MustPoint(a.x+t*(b.x-a.x), a.y+t*(b.y-a.y))
				if g.hasSRID {
					out.SetSRID(g.srid)
				}
				return out, nil
			}
			rem -= segLen
			last = cs[i+1]
		}
	}
	out := MustPoint(last.X, last.Y)
	if g.hasSRID {
		out.SetSRID(g.srid)
	}
	return out, nil
}

// InterpolateNormalized returns Interpolate(fraction * Length()).
func (g *GEOSGeometry) InterpolateNormalized(fraction float64) (*GEOSGeometry, error) {
	return g.Interpolate(fraction * g.Length())
}

func (g *GEOSGeometry) extractLineCoordSeqs() [][]Coord {
	if g == nil {
		return nil
	}
	switch g.typeID {
	case GeomTypeLineString, GeomTypeLinearRing:
		if g.coords.Len() > 0 {
			return [][]Coord{g.coords.coords}
		}
	case GeomTypeMultiLineString:
		out := make([][]Coord, 0, len(g.geoms))
		for _, ch := range g.geoms {
			if ch.coords.Len() > 0 {
				out = append(out, ch.coords.coords)
			}
		}
		return out
	}
	return nil
}

// --- Simplify, Normalize, MakeValid, ForcePolygonCW, Reverse, Scale, Translate, SnapToGrid ---

// Simplify simplifies g using Douglas-Peucker algorithm.
func (g *GEOSGeometry) Simplify(tolerance float64, preserveTopology ...bool) *GEOSGeometry {
	if g == nil || g.Empty() {
		return g.Clone()
	}
	_ = preserveTopology
	switch g.typeID {
	case GeomTypePoint:
		return g.Clone()
	case GeomTypeLineString, GeomTypeLinearRing:
		pts := dpSimplify(g.coords.coords, tolerance)
		if g.typeID == GeomTypeLinearRing {
			if len(pts) < 4 {
				return g.Clone()
			}
			lr, _ := NewLinearRing(pts)
			if g.hasSRID {
				lr.SetSRID(g.srid)
			}
			return lr
		}
		if len(pts) < 2 {
			pts = []Coord{g.coords.coords[0], g.coords.coords[len(g.coords.coords)-1]}
		}
		ls, _ := NewLineString(pts)
		if g.hasSRID {
			ls.SetSRID(g.srid)
		}
		return ls
	case GeomTypePolygon:
		rings := make([]*GEOSGeometry, len(g.rings))
		for i, r := range g.rings {
			rings[i] = r.Simplify(tolerance)
		}
		p, _ := NewPolygon(rings...)
		if g.hasSRID {
			p.SetSRID(g.srid)
		}
		return p
	default:
		children := make([]*GEOSGeometry, len(g.geoms))
		for i, ch := range g.geoms {
			children[i] = ch.Simplify(tolerance)
		}
		out := &GEOSGeometry{typeID: g.typeID, geoms: children, srid: g.srid, hasSRID: g.hasSRID}
		return out
	}
}

func dpSimplify(cs []Coord, tol float64) []Coord {
	if len(cs) <= 2 {
		return cs
	}
	a := pt2{cs[0].X, cs[0].Y}
	b := pt2{cs[len(cs)-1].X, cs[len(cs)-1].Y}
	maxD := -1.0
	idx := 0
	for i := 1; i < len(cs)-1; i++ {
		d := pointToSegDist(pt2{cs[i].X, cs[i].Y}, a, b)
		if d > maxD {
			maxD = d
			idx = i
		}
	}
	if maxD > tol {
		left := dpSimplify(cs[:idx+1], tol)
		right := dpSimplify(cs[idx:], tol)
		out := append([]Coord(nil), left[:len(left)-1]...)
		return append(out, right...)
	}
	return []Coord{cs[0], cs[len(cs)-1]}
}

// Normalize puts g in canonical GEOS normal form. If clone is true, returns a new normalized geometry;
// otherwise mutates g in place and returns nil (matching Django's normalize()).
func (g *GEOSGeometry) Normalize(clone bool) *GEOSGeometry {
	if g == nil {
		return nil
	}
	target := g
	if clone {
		target = g.Clone()
	}
	normalizeInPlace(target)
	if clone {
		return target
	}
	return nil
}

func normalizeInPlace(g *GEOSGeometry) {
	if g == nil || g.Empty() {
		return
	}
	switch g.typeID {
	case GeomTypeLineString:
		cs := g.coords.coords
		if len(cs) >= 2 {
			first, last := cs[0], cs[len(cs)-1]
			if last.X < first.X || (last.X == first.X && last.Y < first.Y) {
				reverseCoords(cs)
			}
		}
	case GeomTypeLinearRing:
		normalizeRingCoords(g.coords.coords, false)
	case GeomTypePolygon:
		for i, r := range g.rings {
			normalizeRingCoords(r.coords.coords, i > 0)
		}
		if len(g.rings) > 2 {
			holes := g.rings[1:]
			sort.Slice(holes, func(i, j int) bool {
				return compareCoords(holes[i].coords.coords, holes[j].coords.coords) < 0
			})
		}
	case GeomTypeMultiPoint, GeomTypeMultiLineString, GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		for _, ch := range g.geoms {
			normalizeInPlace(ch)
		}
		// GEOS sorts collection elements in descending order of canonical coordinates!
		sort.SliceStable(g.geoms, func(i, j int) bool {
			return compareGeomsDesc(g.geoms[i], g.geoms[j])
		})
	}
}

func normalizeRingCoords(cs []Coord, cw bool) {
	if len(cs) < 4 {
		return
	}
	// Strip closing point
	ring := cs[:len(cs)-1]
	// Orient: shell CW? Wait: GEOS normalizes exterior rings CW and holes CCW.
	sa := ringSignedArea(cs)
	if (!cw && sa > 0) || (cw && sa < 0) {
		reverseCoords(ring)
	}
	// Rotate so lexicographically smallest point is first
	minIdx := 0
	for i := 1; i < len(ring); i++ {
		if ring[i].X < ring[minIdx].X || (ring[i].X == ring[minIdx].X && ring[i].Y < ring[minIdx].Y) {
			minIdx = i
		}
	}
	rotated := append([]Coord(nil), ring[minIdx:]...)
	rotated = append(rotated, ring[:minIdx]...)
	rotated = append(rotated, rotated[0])
	copy(cs, rotated)
}

func reverseCoords(cs []Coord) {
	for i, j := 0, len(cs)-1; i < j; i, j = i+1, j-1 {
		cs[i], cs[j] = cs[j], cs[i]
	}
}

func compareCoords(a, b []Coord) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i].X != b[i].X {
			if a[i].X < b[i].X {
				return -1
			}
			return 1
		}
		if a[i].Y != b[i].Y {
			if a[i].Y < b[i].Y {
				return -1
			}
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

func compareGeomsDesc(a, b *GEOSGeometry) bool {
	if a.typeID != b.typeID {
		return a.typeID > b.typeID
	}
	var ca, cb []Coord
	a.visitCoords(func(c Coord) { ca = append(ca, c) })
	b.visitCoords(func(c Coord) { cb = append(cb, c) })
	return compareCoords(ca, cb) > 0
}

// MakeValid repairs an invalid geometry (such as self-intersecting bow-tie polygons).
func (g *GEOSGeometry) MakeValid() *GEOSGeometry {
	if g == nil || g.Empty() || g.Valid() {
		return g.Clone()
	}
	if g.typeID == GeomTypePolygon && len(g.rings) > 0 {
		// Split self-intersecting rings via planar arrangement with even-odd rule
		var segs []seg2
		for _, r := range g.rings {
			cs := r.coords.coords
			for i := 0; i < len(cs)-1; i++ {
				a, b := pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}
				if !a.eq(b) {
					segs = append(segs, seg2{a, b})
				}
			}
		}
		// Compute winding/even-odd parity for any point
		inEvenOdd := func(p pt2) bool {
			inside := false
			for _, s := range segs {
				if (s.a.y > p.y) != (s.b.y > p.y) {
					xInt := (s.b.x-s.a.x)*(p.y-s.a.y)/(s.b.y-s.a.y) + s.a.x
					if p.x < xInt {
						inside = !inside
					}
				}
			}
			return inside
		}
		// Trace boundary edges where left != right parity
		type dirEdge struct {
			a, b pt2
			used bool
		}
		var edges []dirEdge
		for _, s := range segs {
			for _, sub := range splitSegAgainst(s, segs) {
				dx, dy := sub.b.x-sub.a.x, sub.b.y-sub.a.y
				l := math.Hypot(dx, dy)
				if l < 1e-10 {
					continue
				}
				mx, my := (sub.a.x+sub.b.x)/2, (sub.a.y+sub.b.y)/2
				eps := math.Min(1e-5, l*0.02)
				nx, ny := -dy/l*eps, dx/l*eps
				lk := inEvenOdd(pt2{mx + nx, my + ny})
				rk := inEvenOdd(pt2{mx - nx, my - ny})
				if lk == rk {
					continue
				}
				if rk {
					edges = append(edges, dirEdge{a: sub.b, b: sub.a})
				} else {
					edges = append(edges, dirEdge{a: sub.a, b: sub.b})
				}
			}
		}
		type ptKey struct{ x, y int64 }
		snapKey := func(p pt2) ptKey {
			return ptKey{int64(math.Round(p.x * 1e8)), int64(math.Round(p.y * 1e8))}
		}
		adj := map[ptKey][]int{}
		for i, e := range edges {
			k := snapKey(e.a)
			adj[k] = append(adj[k], i)
		}
		var polys []*GEOSGeometry
		for i := range edges {
			if edges[i].used {
				continue
			}
			var ring []Coord
			cur := i
			for steps := 0; steps <= len(edges)+1; steps++ {
				if edges[cur].used {
					break
				}
				edges[cur].used = true
				e := edges[cur]
				ring = append(ring, Coord{X: e.a.x, Y: e.a.y})
				if snapKey(e.b) == snapKey(edges[i].a) {
					ring = append(ring, Coord{X: e.b.x, Y: e.b.y})
					break
				}
				next := -1
				bestAng := math.Inf(1)
				inAng := math.Atan2(e.a.y-e.b.y, e.a.x-e.b.x)
				for _, c := range adj[snapKey(e.b)] {
					if !edges[c].used {
						outAng := math.Atan2(edges[c].b.y-edges[c].a.y, edges[c].b.x-edges[c].a.x)
						diff := outAng - inAng
						for diff <= 0 {
							diff += 2 * math.Pi
						}
						if diff < bestAng {
							bestAng = diff
							next = c
						}
					}
				}
				if next < 0 {
					break
				}
				cur = next
			}
			if len(ring) >= 4 {
				ring[len(ring)-1] = ring[0]
				// Decompose any pinched / figure-8 cycles into simple closed rings
				work := ring
				for len(work) >= 4 {
					seen := map[ptKey]int{}
					splitI, splitJ := -1, -1
					for idx := 0; idx < len(work)-1; idx++ {
						k := snapKey(pt2{work[idx].X, work[idx].Y})
						if prev, ok := seen[k]; ok {
							splitI, splitJ = prev, idx
							break
						}
						seen[k] = idx
					}
					if splitI >= 0 {
						sub := make([]Coord, 0, splitJ-splitI+1)
						sub = append(sub, work[splitI:splitJ]...)
						sub = append(sub, work[splitI])
						if len(sub) >= 4 && math.Abs(ringSignedArea(sub)) > 1e-12 {
							lr, _ := NewLinearRing(sub)
							p, _ := NewPolygon(lr)
							polys = append(polys, p)
						}
						rem := make([]Coord, 0, len(work)-(splitJ-splitI))
						rem = append(rem, work[:splitI+1]...)
						rem = append(rem, work[splitJ+1:]...)
						work = rem
						continue
					}
					if len(work) >= 4 && math.Abs(ringSignedArea(work)) > 1e-12 {
						lr, _ := NewLinearRing(work)
						p, _ := NewPolygon(lr)
						polys = append(polys, p)
					}
					break
				}
			}
		}
		if len(polys) == 1 {
			if g.hasSRID {
				polys[0].SetSRID(g.srid)
			}
			return polys[0]
		}
		if len(polys) > 1 {
			mp, _ := NewMultiPolygon(polys...)
			if g.hasSRID {
				mp.SetSRID(g.srid)
			}
			return mp
		}
	}
	return g.Clone()
}

// ForcePolygonCW orients exterior polygon rings clockwise and interior rings counter-clockwise.
func (g *GEOSGeometry) ForcePolygonCW() *GEOSGeometry {
	out := g.Clone()
	forceCWInPlace(out)
	return out
}

func forceCWInPlace(g *GEOSGeometry) {
	if g == nil {
		return
	}
	switch g.typeID {
	case GeomTypePolygon:
		for i, r := range g.rings {
			sa := ringSignedArea(r.coords.coords)
			if (i == 0 && sa > 0) || (i > 0 && sa < 0) {
				reverseCoords(r.coords.coords)
			}
		}
	case GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		for _, ch := range g.geoms {
			forceCWInPlace(ch)
		}
	}
}

// Reverse reverses coordinate order. If clone is true, returns a reversed clone; otherwise mutates in place.
func (g *GEOSGeometry) Reverse(clone bool) (*GEOSGeometry, error) {
	if g == nil {
		return nil, newGEOSException("nil geometry")
	}
	if g.typeID == GeomTypePoint {
		if clone {
			return g.Clone(), nil
		}
		return g, nil
	}
	target := g
	if clone {
		target = g.Clone()
	}
	reverseGeomInPlace(target)
	return target, nil
}

func reverseGeomInPlace(g *GEOSGeometry) {
	if g == nil {
		return
	}
	switch g.typeID {
	case GeomTypeLineString, GeomTypeLinearRing:
		reverseCoords(g.coords.coords)
	case GeomTypePolygon:
		for _, r := range g.rings {
			reverseCoords(r.coords.coords)
		}
	default:
		for _, ch := range g.geoms {
			reverseGeomInPlace(ch)
		}
	}
}

// Scale scales coordinates by (xfact, yfact, zfact) around origin (default (0,0,0) or centroid).
func (g *GEOSGeometry) Scale(xfact, yfact, zfact float64, origin ...Coord) *GEOSGeometry {
	out := g.Clone()
	var ox, oy, oz float64
	if len(origin) > 0 {
		ox, oy, oz = origin[0].X, origin[0].Y, origin[0].Z
	}
	_ = out.transformCoords(func(c Coord) (Coord, error) {
		return Coord{
			X:    ox + (c.X-ox)*xfact,
			Y:    oy + (c.Y-oy)*yfact,
			Z:    oz + (c.Z-oz)*zfact,
			HasZ: c.HasZ,
		}, nil
	})
	return out
}

// Translate shifts coordinates by (x, y, z).
func (g *GEOSGeometry) Translate(x, y, z float64) *GEOSGeometry {
	out := g.Clone()
	_ = out.transformCoords(func(c Coord) (Coord, error) {
		return Coord{
			X:    c.X + x,
			Y:    c.Y + y,
			Z:    c.Z + z,
			HasZ: c.HasZ,
		}, nil
	})
	return out
}

// SnapToGrid snaps all coordinates to a grid of size (sx, sy).
func (g *GEOSGeometry) SnapToGrid(sx, sy float64) *GEOSGeometry {
	out := g.Clone()
	_ = out.transformCoords(func(c Coord) (Coord, error) {
		nx, ny := c.X, c.Y
		if sx > 0 {
			nx = math.Round(c.X/sx) * sx
		}
		if sy > 0 {
			ny = math.Round(c.Y/sy) * sy
		}
		return Coord{X: nx, Y: ny, Z: c.Z, HasZ: c.HasZ}, nil
	})
	return out
}

// MemSize returns an approximate memory size in bytes (matching PostGIS ST_MemSize).
func (g *GEOSGeometry) MemSize() int {
	if g == nil {
		return 0
	}
	return int(unsafe.Sizeof(*g)) + g.NumCoords()*int(unsafe.Sizeof(Coord{})) + len(g.WKB())
}
