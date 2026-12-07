package gis

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
)

const geomEps = 1e-11

type pt2 struct {
	x, y float64
}

type seg2 struct {
	a, b pt2
}

func (p pt2) sub(q pt2) pt2    { return pt2{p.x - q.x, p.y - q.y} }
func (p pt2) add(q pt2) pt2    { return pt2{p.x + q.x, p.y + q.y} }
func (p pt2) dot(q pt2) float64 { return p.x*q.x + p.y*q.y }
func (p pt2) cross(q pt2) float64 { return p.x*q.y - p.y*q.x }
func (p pt2) dist2(q pt2) float64 {
	dx, dy := p.x-q.x, p.y-q.y
	return dx*dx + dy*dy
}
func (p pt2) dist(q pt2) float64 { return math.Hypot(p.x-q.x, p.y-q.y) }
func (p pt2) eq(q pt2) bool {
	return math.Abs(p.x-q.x) <= geomEps && math.Abs(p.y-q.y) <= geomEps
}

func orient2D(a, b, c pt2) int {
	v := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	scale := math.Abs(b.x-a.x)*math.Abs(c.y-a.y) + math.Abs(b.y-a.y)*math.Abs(c.x-a.x)
	tol := geomEps * math.Max(1.0, scale)
	if v > tol {
		return 1
	}
	if v < -tol {
		return -1
	}
	return 0
}

func pointOnSeg(p, a, b pt2) bool {
	if orient2D(a, b, p) != 0 {
		return false
	}
	return p.x >= math.Min(a.x, b.x)-geomEps && p.x <= math.Max(a.x, b.x)+geomEps &&
		p.y >= math.Min(a.y, b.y)-geomEps && p.y <= math.Max(a.y, b.y)+geomEps
}

// segIntersectKind describes how two closed segments ab and cd intersect:
// 0: disjoint
// 1: point intersection (at pt)
// 2: collinear overlapping segment (o1..o2)
func segIntersect(a, b, c, d pt2) (kind int, p1, p2 pt2) {
	if math.Max(a.x, b.x) < math.Min(c.x, d.x)-geomEps ||
		math.Max(c.x, d.x) < math.Min(a.x, b.x)-geomEps ||
		math.Max(a.y, b.y) < math.Min(c.y, d.y)-geomEps ||
		math.Max(c.y, d.y) < math.Min(a.y, b.y)-geomEps {
		return 0, pt2{}, pt2{}
	}
	o1 := orient2D(a, b, c)
	o2 := orient2D(a, b, d)
	o3 := orient2D(c, d, a)
	o4 := orient2D(c, d, b)

	if o1 != o2 && o3 != o4 {
		// Proper or T intersection at unique point
		denom := (a.x-b.x)*(c.y-d.y) - (a.y-b.y)*(c.x-d.x)
		if math.Abs(denom) > 1e-15 {
			t := ((a.x-c.x)*(c.y-d.y) - (a.y-c.y)*(c.x-d.x)) / denom
			ix := a.x + t*(b.x-a.x)
			iy := a.y + t*(b.y-a.y)
			return 1, pt2{ix, iy}, pt2{}
		}
	}

	if o1 == 0 && o2 == 0 && o3 == 0 && o4 == 0 {
		// Collinear: project onto dominant axis
		useX := math.Abs(b.x-a.x) >= math.Abs(b.y-a.y)
		proj := func(p pt2) float64 {
			if useX {
				return p.x
			}
			return p.y
		}
		a0, b0 := a, b
		if proj(a0) > proj(b0) {
			a0, b0 = b0, a0
		}
		c0, d0 := c, d
		if proj(c0) > proj(d0) {
			c0, d0 = d0, c0
		}
		lo := a0
		if proj(c0) > proj(a0) {
			lo = c0
		}
		hi := b0
		if proj(d0) < proj(b0) {
			hi = d0
		}
		diff := proj(hi) - proj(lo)
		if diff < -geomEps {
			return 0, pt2{}, pt2{}
		}
		if diff <= geomEps {
			return 1, lo, pt2{}
		}
		return 2, lo, hi
	}

	// Single endpoint touch
	if o1 == 0 && pointOnSeg(c, a, b) {
		return 1, c, pt2{}
	}
	if o2 == 0 && pointOnSeg(d, a, b) {
		return 1, d, pt2{}
	}
	if o3 == 0 && pointOnSeg(a, c, d) {
		return 1, a, pt2{}
	}
	if o4 == 0 && pointOnSeg(b, c, d) {
		return 1, b, pt2{}
	}
	return 0, pt2{}, pt2{}
}

// pointInRing classifies p relative to a closed ring:
// -1: exterior, 0: on boundary, 1: strict interior
func pointInRing(p pt2, ring []Coord) int {
	if len(ring) < 3 {
		return -1
	}
	inside := false
	n := len(ring)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a := pt2{ring[i].X, ring[i].Y}
		b := pt2{ring[j].X, ring[j].Y}
		if a.eq(b) {
			continue
		}
		if pointOnSeg(p, a, b) {
			return 0
		}
		if (a.y > p.y) != (b.y > p.y) {
			xInt := (b.x-a.x)*(p.y-a.y)/(b.y-a.y) + a.x
			if p.x < xInt {
				inside = !inside
			}
		}
	}
	if inside {
		return 1
	}
	return -1
}

// pointInPolygon classifies p relative to a Polygon:
// -1: exterior, 0: on boundary, 1: strict interior
func pointInPolygon(p pt2, poly *GEOSGeometry) int {
	if poly == nil || poly.Empty() || len(poly.rings) == 0 {
		return -1
	}
	ext := pointInRing(p, poly.rings[0].coords.coords)
	if ext <= 0 {
		return ext
	}
	for _, hole := range poly.rings[1:] {
		h := pointInRing(p, hole.coords.coords)
		if h == 0 {
			return 0
		}
		if h == 1 {
			return -1
		}
	}
	return 1
}

// --- Validity, Simple, Closed, Ring ---

// Closed reports whether a LineString or LinearRing is closed (or true for empty).
func (g *GEOSGeometry) Closed() bool {
	if g == nil {
		return false
	}
	if g.typeID == GeomTypeLinearRing {
		return true
	}
	if g.typeID == GeomTypeLineString {
		if g.coords == nil || g.coords.Len() < 2 {
			return false
		}
		c0 := g.coords.coords[0]
		cN := g.coords.coords[g.coords.Len()-1]
		return c0.X == cN.X && c0.Y == cN.Y
	}
	if g.typeID == GeomTypeMultiLineString {
		for _, ch := range g.geoms {
			if !ch.Closed() {
				return false
			}
		}
		return len(g.geoms) > 0
	}
	return false
}

// Ring reports whether a LineString is a closed simple ring.
func (g *GEOSGeometry) Ring() bool {
	if g == nil {
		return false
	}
	if g.typeID == GeomTypeLinearRing {
		return !g.Empty()
	}
	if g.typeID == GeomTypeLineString {
		return g.Closed() && g.coords.Len() >= 4 && g.Simple()
	}
	return false
}

// Simple reports whether g has no anomalous self-intersections.
func (g *GEOSGeometry) Simple() bool {
	if g == nil || g.Empty() {
		return true
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypePolygon, GeomTypeMultiPolygon:
		return g.Valid()
	case GeomTypeMultiPoint:
		pts := g.geoms
		for i := 0; i < len(pts); i++ {
			if pts[i].Empty() {
				continue
			}
			pi := pt2{pts[i].coords.coords[0].X, pts[i].coords.coords[0].Y}
			for j := i + 1; j < len(pts); j++ {
				if pts[j].Empty() {
					continue
				}
				pj := pt2{pts[j].coords.coords[0].X, pts[j].coords.coords[0].Y}
				if pi.eq(pj) {
					return false
				}
			}
		}
		return true
	case GeomTypeLineString, GeomTypeLinearRing:
		return lineSelfIntersectionCount(g.coords.coords, g.Closed()) == 0
	case GeomTypeMultiLineString:
		return g.Valid()
	default:
		return true
	}
}

func lineSelfIntersectionCount(cs []Coord, closed bool) int {
	n := len(cs)
	if n < 2 {
		return 0
	}
	count := 0
	nSeg := n - 1
	for i := 0; i < nSeg; i++ {
		a := pt2{cs[i].X, cs[i].Y}
		b := pt2{cs[i+1].X, cs[i+1].Y}
		for j := i + 1; j < nSeg; j++ {
			c := pt2{cs[j].X, cs[j].Y}
			d := pt2{cs[j+1].X, cs[j+1].Y}
			kind, _, _ := segIntersect(a, b, c, d)
			if kind == 0 {
				continue
			}
			// Adjacent segments naturally touch at shared vertex
			if j == i+1 && kind == 1 {
				continue
			}
			// First and last segments of a closed ring naturally touch at start/end vertex
			if closed && i == 0 && j == nSeg-1 && kind == 1 {
				continue
			}
			count++
		}
	}
	return count
}

func ringSelfIntersects(cs []Coord) (bool, pt2) {
	n := len(cs)
	if n < 4 {
		return false, pt2{}
	}
	nSeg := n - 1
	for i := 0; i < nSeg; i++ {
		a := pt2{cs[i].X, cs[i].Y}
		b := pt2{cs[i+1].X, cs[i+1].Y}
		for j := i + 1; j < nSeg; j++ {
			c := pt2{cs[j].X, cs[j].Y}
			d := pt2{cs[j+1].X, cs[j+1].Y}
			kind, p1, _ := segIntersect(a, b, c, d)
			if kind == 0 {
				continue
			}
			if j == i+1 && kind == 1 {
				continue
			}
			if i == 0 && j == nSeg-1 && kind == 1 {
				continue
			}
			return true, p1
		}
	}
	return false, pt2{}
}

// Valid reports whether g is OGC-valid.
func (g *GEOSGeometry) Valid() bool {
	return g.ValidReason() == "Valid Geometry"
}

// ValidReason returns "Valid Geometry" or a GEOS-compatible reason string.
func (g *GEOSGeometry) ValidReason() string {
	if g == nil || g.Empty() {
		return "Valid Geometry"
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeMultiPoint:
		return "Valid Geometry"
	case GeomTypeLineString:
		cs := g.coords.coords
		if len(cs) < 2 {
			return "Too few points in geometry component"
		}
		distinct := 1
		first := pt2{cs[0].X, cs[0].Y}
		for i := 1; i < len(cs); i++ {
			if !first.eq(pt2{cs[i].X, cs[i].Y}) {
				distinct++
			}
		}
		if distinct < 2 {
			return fmt.Sprintf("Too few points in geometry component[%g %g]", cs[0].X, cs[0].Y)
		}
		return "Valid Geometry"
	case GeomTypeLinearRing:
		cs := g.coords.coords
		if len(cs) < 4 {
			return "Too few points in geometry component"
		}
		if hit, pt := ringSelfIntersects(cs); hit {
			return fmt.Sprintf("Self-intersection[%g %g]", pt.x, pt.y)
		}
		return "Valid Geometry"
	case GeomTypePolygon:
		if len(g.rings) == 0 {
			return "Valid Geometry"
		}
		for _, r := range g.rings {
			if reason := r.ValidReason(); reason != "Valid Geometry" {
				return reason
			}
		}
		// Check holes inside shell and holes disjoint from each other's interior
		shell := g.rings[0]
		for i, h := range g.rings[1:] {
			// Check a vertex of hole inside shell
			if len(h.coords.coords) > 0 {
				hp := pt2{h.coords.coords[0].X, h.coords.coords[0].Y}
				if pointInRing(hp, shell.coords.coords) < 0 {
					return fmt.Sprintf("Hole lies outside shell[%g %g]", hp.x, hp.y)
				}
			}
			for j := i + 1; j < len(g.rings[1:]); j++ {
				h2 := g.rings[1+j]
				if ringsOverlapInterior(h.coords.coords, h2.coords.coords) {
					return "Nested shells"
				}
			}
		}
		return "Valid Geometry"
	case GeomTypeMultiLineString:
		for _, ch := range g.geoms {
			if reason := ch.ValidReason(); reason != "Valid Geometry" {
				return reason
			}
		}
		return "Valid Geometry"
	case GeomTypeMultiPolygon:
		for _, ch := range g.geoms {
			if reason := ch.ValidReason(); reason != "Valid Geometry" {
				return reason
			}
		}
		for i := 0; i < len(g.geoms); i++ {
			for j := i + 1; j < len(g.geoms); j++ {
				if polygonsShareInterior(g.geoms[i], g.geoms[j]) {
					return "Self-intersection"
				}
			}
		}
		return "Valid Geometry"
	case GeomTypeGeometryCollection:
		for _, ch := range g.geoms {
			if reason := ch.ValidReason(); reason != "Valid Geometry" {
				return reason
			}
		}
		return "Valid Geometry"
	}
	return "Valid Geometry"
}

func ringsOverlapInterior(r1, r2 []Coord) bool {
	if len(r1) < 3 || len(r2) < 3 {
		return false
	}
	for _, c := range r1 {
		if pointInRing(pt2{c.X, c.Y}, r2) > 0 {
			return true
		}
	}
	for _, c := range r2 {
		if pointInRing(pt2{c.X, c.Y}, r1) > 0 {
			return true
		}
	}
	return false
}

func polygonsShareInterior(p1, p2 *GEOSGeometry) bool {
	if p1.Empty() || p2.Empty() {
		return false
	}
	e1, e2 := p1.Extent(), p2.Extent()
	if e1[2] < e2[0]-geomEps || e2[2] < e1[0]-geomEps || e1[3] < e2[1]-geomEps || e2[3] < e1[1]-geomEps {
		return false
	}
	m := computeDE9IM(p1, p2)
	return m[0] == '2'
}

// --- DE-9IM Topological Relate & Predicates ---

// de9im represents the 3x3 matrix [II, IB, IE, BI, BB, BE, EI, EB, EE]
// encoded with characters 'F', '0', '1', '2'.
func maxDimChar(a, b byte) byte {
	rank := func(c byte) int {
		switch c {
		case '0':
			return 1
		case '1':
			return 2
		case '2':
			return 3
		default:
			return 0
		}
	}
	if rank(a) >= rank(b) {
		return a
	}
	return b
}

// Relate returns the 9-character DE-9IM matrix string for g relative to other.
func (g *GEOSGeometry) Relate(other *GEOSGeometry) string {
	m := computeDE9IM(g, other)
	return string(m[:])
}

// RelatePattern reports whether g's DE-9IM matrix against other matches pattern (using '*', 'T', 'F', '0', '1', '2').
func (g *GEOSGeometry) RelatePattern(other *GEOSGeometry, pattern string) bool {
	if len(pattern) != 9 {
		return false
	}
	m := computeDE9IM(g, other)
	for i := 0; i < 9; i++ {
		p := pattern[i]
		if p >= 'a' && p <= 'z' {
			p -= 32
		}
		v := m[i]
		switch p {
		case '*':
			continue
		case 'T':
			if v == 'F' {
				return false
			}
		case 'F':
			if v != 'F' {
				return false
			}
		case '0', '1', '2':
			if v != p {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (g *GEOSGeometry) Disjoint(other *GEOSGeometry) bool {
	return g.RelatePattern(other, "FF*FF****")
}

func (g *GEOSGeometry) Intersects(other *GEOSGeometry) bool {
	return !g.Disjoint(other)
}

func (g *GEOSGeometry) Touches(other *GEOSGeometry) bool {
	return g.RelatePattern(other, "FT*******") ||
		g.RelatePattern(other, "F**T*****") ||
		g.RelatePattern(other, "F***T****")
}

func (g *GEOSGeometry) Crosses(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	da, db := g.Dims(), other.Dims()
	if da < 0 || db < 0 {
		return false
	}
	if da < db {
		return g.RelatePattern(other, "T*T******")
	}
	if da > db {
		return g.RelatePattern(other, "T*****T**")
	}
	// Equal dimensions: only valid for 1D vs 1D
	if da == 1 && db == 1 {
		return g.RelatePattern(other, "0********")
	}
	return false
}

func (g *GEOSGeometry) Within(other *GEOSGeometry) bool {
	return g.RelatePattern(other, "T*F**F***")
}

func (g *GEOSGeometry) Contains(other *GEOSGeometry) bool {
	return g.RelatePattern(other, "T*****FF*")
}

func (g *GEOSGeometry) ContainsProperly(other *GEOSGeometry) bool {
	return g.RelatePattern(other, "T**FF*FF*")
}

func (g *GEOSGeometry) Covers(other *GEOSGeometry) bool {
	return g.RelatePattern(other, "T*****FF*") ||
		g.RelatePattern(other, "*T****FF*") ||
		g.RelatePattern(other, "***T**FF*") ||
		g.RelatePattern(other, "****T*FF*")
}

func (g *GEOSGeometry) CoveredBy(other *GEOSGeometry) bool {
	return other.Covers(g)
}

func (g *GEOSGeometry) Overlaps(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	da, db := g.Dims(), other.Dims()
	if da != db || da < 0 {
		return false
	}
	if da == 1 {
		return g.RelatePattern(other, "1*T***T**")
	}
	return g.RelatePattern(other, "T*T***T**")
}

func (g *GEOSGeometry) Equals(other *GEOSGeometry) bool {
	if g == nil || other == nil {
		return g == nil && other == nil
	}
	if g.Empty() && other.Empty() {
		return true
	}
	return g.RelatePattern(other, "T*F**FFF*")
}

// Equal checks topological equality AND SRID equality (matching Django GEOSGeometry.__eq__).
func (g *GEOSGeometry) Equal(other *GEOSGeometry) bool {
	if g == nil || other == nil {
		return g == nil && other == nil
	}
	if g.SRID() != other.SRID() {
		return false
	}
	return g.Equals(other)
}

// EqualAny compares against *GEOSGeometry or WKT/EWKT string (matching Django test_eq / test_eq_with_srid).
func (g *GEOSGeometry) EqualAny(other any) bool {
	switch o := other.(type) {
	case *GEOSGeometry:
		return g.Equal(o)
	case string:
		og, err := FromStr(o)
		if err != nil {
			return false
		}
		return g.Equal(og)
	default:
		return false
	}
}

// Hash computes a hash matching Django's GEOSGeometry.__hash__ (srid + type + wkt).
func (g *GEOSGeometry) Hash() uint64 {
	if g == nil {
		return 0
	}
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%d:%s", g.SRID(), g.WKT())
	return h.Sum64()
}

// EqualsExact checks structural coordinate equality within tolerance.
func (g *GEOSGeometry) EqualsExact(other *GEOSGeometry, tolerance float64) bool {
	if g == nil || other == nil {
		return g == nil && other == nil
	}
	if g.typeID != other.typeID {
		return false
	}
	if g.Empty() && other.Empty() {
		return true
	}
	if g.Empty() != other.Empty() {
		return false
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeLineString, GeomTypeLinearRing:
		if g.coords.Len() != other.coords.Len() {
			return false
		}
		for i := 0; i < g.coords.Len(); i++ {
			c1, c2 := g.coords.coords[i], other.coords.coords[i]
			if math.Abs(c1.X-c2.X) > tolerance || math.Abs(c1.Y-c2.Y) > tolerance {
				return false
			}
			if g.HasZ() && other.HasZ() && math.Abs(c1.Z-c2.Z) > tolerance {
				return false
			}
		}
		return true
	case GeomTypePolygon:
		if len(g.rings) != len(other.rings) {
			return false
		}
		for i := range g.rings {
			if !g.rings[i].EqualsExact(other.rings[i], tolerance) {
				return false
			}
		}
		return true
	default:
		if len(g.geoms) != len(other.geoms) {
			return false
		}
		for i := range g.geoms {
			if !g.geoms[i].EqualsExact(other.geoms[i], tolerance) {
				return false
			}
		}
		return true
	}
}

// EqualsIdentical checks exact structure, types, dimensions (Z/M), and coordinates (with NaN == NaN).
func (g *GEOSGeometry) EqualsIdentical(other *GEOSGeometry) bool {
	if g == nil || other == nil {
		return g == nil && other == nil
	}
	if g.typeID != other.typeID || g.HasZ() != other.HasZ() || g.HasM() != other.HasM() {
		return false
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeLineString, GeomTypeLinearRing:
		if g.coords.Len() != other.coords.Len() {
			return false
		}
		for i := 0; i < g.coords.Len(); i++ {
			if !g.coords.coords[i].EqualIdentical(other.coords.coords[i]) {
				return false
			}
		}
		return true
	case GeomTypePolygon:
		if len(g.rings) != len(other.rings) {
			return false
		}
		for i := range g.rings {
			if !g.rings[i].EqualsIdentical(other.rings[i]) {
				return false
			}
		}
		return true
	default:
		if len(g.geoms) != len(other.geoms) {
			return false
		}
		for i := range g.geoms {
			if !g.geoms[i].EqualsIdentical(other.geoms[i]) {
				return false
			}
		}
		return true
	}
}

// --- Bounding-box Predicates ---

func (g *GEOSGeometry) BBOverlaps(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	a, b := g.Extent(), other.Extent()
	return a[0] <= b[2] && a[2] >= b[0] && a[1] <= b[3] && a[3] >= b[1]
}

func (g *GEOSGeometry) BBContains(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	a, b := g.Extent(), other.Extent()
	return a[0] <= b[0] && a[1] <= b[1] && a[2] >= b[2] && a[3] >= b[3]
}

func (g *GEOSGeometry) Contained(other *GEOSGeometry) bool {
	return other.BBContains(g)
}

func (g *GEOSGeometry) Left(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[2] < other.Extent()[0]
}

func (g *GEOSGeometry) Right(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[0] > other.Extent()[2]
}

func (g *GEOSGeometry) OverlapsLeft(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[2] <= other.Extent()[2]
}

func (g *GEOSGeometry) OverlapsRight(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[0] >= other.Extent()[0]
}

func (g *GEOSGeometry) OverlapsBelow(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[3] <= other.Extent()[3]
}

func (g *GEOSGeometry) OverlapsAbove(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[1] >= other.Extent()[1]
}

func (g *GEOSGeometry) StrictlyBelow(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[3] < other.Extent()[1]
}

func (g *GEOSGeometry) StrictlyAbove(other *GEOSGeometry) bool {
	if g == nil || other == nil || g.Empty() || other.Empty() {
		return false
	}
	return g.Extent()[1] > other.Extent()[3]
}

// --- DE-9IM Topological Engine ---

type topoElements struct {
	pts   []pt2
	lines [][]pt2
	polys []*GEOSGeometry
}

func extractTopo(g *GEOSGeometry) topoElements {
	var out topoElements
	if g == nil || g.Empty() {
		return out
	}
	var walk func(x *GEOSGeometry)
	walk = func(x *GEOSGeometry) {
		if x == nil || x.Empty() {
			return
		}
		switch x.typeID {
		case GeomTypePoint:
			out.pts = append(out.pts, pt2{x.coords.coords[0].X, x.coords.coords[0].Y})
		case GeomTypeLineString, GeomTypeLinearRing:
			pts := make([]pt2, x.coords.Len())
			for i, c := range x.coords.coords {
				pts[i] = pt2{c.X, c.Y}
			}
			out.lines = append(out.lines, pts)
		case GeomTypePolygon:
			out.polys = append(out.polys, x)
		default:
			for _, ch := range x.geoms {
				walk(ch)
			}
		}
	}
	walk(g)
	return out
}

// lineBoundaryPoints applies the Mod-2 rule across all line components.
func (t topoElements) lineBoundary() []pt2 {
	type key struct{ x, y int64 }
	counts := map[key]int{}
	vals := map[key]pt2{}
	toKey := func(p pt2) key {
		return key{int64(math.Round(p.x * 1e9)), int64(math.Round(p.y * 1e9))}
	}
	for _, l := range t.lines {
		if len(l) < 2 {
			continue
		}
		if l[0].eq(l[len(l)-1]) {
			continue // closed ring has empty boundary
		}
		for _, ep := range []pt2{l[0], l[len(l)-1]} {
			k := toKey(ep)
			counts[k]++
			vals[k] = ep
		}
	}
	var out []pt2
	for k, c := range counts {
		if c%2 == 1 {
			out = append(out, vals[k])
		}
	}
	return out
}

func (t topoElements) lineSegs() []seg2 {
	var segs []seg2
	for _, l := range t.lines {
		for i := 0; i < len(l)-1; i++ {
			if !l[i].eq(l[i+1]) {
				segs = append(segs, seg2{l[i], l[i+1]})
			}
		}
	}
	return segs
}

func (t topoElements) polySegs() []seg2 {
	var segs []seg2
	for _, p := range t.polys {
		for _, r := range p.rings {
			cs := r.coords.coords
			for i := 0; i < len(cs)-1; i++ {
				a, b := pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}
				if !a.eq(b) {
					segs = append(segs, seg2{a, b})
				}
			}
		}
	}
	return segs
}

// classifyPoint classifies p relative to t: -1 exterior, 0 boundary, 1 interior.
func (t topoElements) classifyPoint(p pt2) int {
	// Check polygons first (2D dominates)
	onPolyBnd := false
	for _, poly := range t.polys {
		c := pointInPolygon(p, poly)
		if c == 1 {
			return 1
		}
		if c == 0 {
			onPolyBnd = true
		}
	}
	if onPolyBnd {
		return 0
	}
	// Check lines: Mod-2 boundary vs interior
	bpts := t.lineBoundary()
	for _, bp := range bpts {
		if bp.eq(p) {
			return 0
		}
	}
	for _, s := range t.lineSegs() {
		if pointOnSeg(p, s.a, s.b) {
			return 1
		}
	}
	// Check isolated points
	for _, pt := range t.pts {
		if pt.eq(p) {
			return 1
		}
	}
	return -1
}

// splitSegAgainst splits s at all intersection points with otherSegs and returns sorted sub-segments.
func splitSegAgainst(s seg2, otherSegs []seg2) []seg2 {
	useX := math.Abs(s.b.x-s.a.x) >= math.Abs(s.b.y-s.a.y)
	param := func(p pt2) float64 {
		if useX {
			if s.b.x == s.a.x {
				return 0
			}
			return (p.x - s.a.x) / (s.b.x - s.a.x)
		}
		if s.b.y == s.a.y {
			return 0
		}
		return (p.y - s.a.y) / (s.b.y - s.a.y)
	}
	ts := []float64{0.0, 1.0}
	for _, o := range otherSegs {
		kind, p1, p2 := segIntersect(s.a, s.b, o.a, o.b)
		if kind == 1 {
			t := param(p1)
			if t > geomEps && t < 1-geomEps {
				ts = append(ts, t)
			}
		} else if kind == 2 {
			for _, pt := range []pt2{p1, p2} {
				t := param(pt)
				if t > geomEps && t < 1-geomEps {
					ts = append(ts, t)
				}
			}
		}
	}
	sort.Float64s(ts)
	// Deduplicate
	uniq := []float64{ts[0]}
	for _, t := range ts[1:] {
		if t-uniq[len(uniq)-1] > 1e-10 {
			uniq = append(uniq, t)
		}
	}
	out := make([]seg2, 0, len(uniq)-1)
	for i := 0; i < len(uniq)-1; i++ {
		t0, t1 := uniq[i], uniq[i+1]
		p0 := pt2{s.a.x + t0*(s.b.x-s.a.x), s.a.y + t0*(s.b.y-s.a.y)}
		p1 := pt2{s.a.x + t1*(s.b.x-s.a.x), s.a.y + t1*(s.b.y-s.a.y)}
		if !p0.eq(p1) {
			out = append(out, seg2{p0, p1})
		}
	}
	return out
}

func computeDE9IM(a, b *GEOSGeometry) [9]byte {
	// Matrix indices:
	// 0:II 1:IB 2:IE
	// 3:BI 4:BB 5:BE
	// 6:EI 7:EB 8:EE
	m := [9]byte{'F', 'F', 'F', 'F', 'F', 'F', 'F', 'F', '2'}
	set := func(row, col int, dim byte) {
		idx := row*3 + col
		m[idx] = maxDimChar(m[idx], dim)
	}

	ta := extractTopo(a)
	tb := extractTopo(b)

	// 1. Points of A vs B
	for _, p := range ta.pts {
		c := tb.classifyPoint(p)
		switch c {
		case 1:
			set(0, 0, '0')
		case 0:
			set(0, 1, '0')
		default:
			set(0, 2, '0')
		}
	}
	// Points of B vs A
	for _, p := range tb.pts {
		c := ta.classifyPoint(p)
		switch c {
		case 1:
			set(0, 0, '0')
		case 0:
			set(1, 0, '0')
		default:
			set(2, 0, '0')
		}
	}

	// 2. Line boundaries
	aBndPts := ta.lineBoundary()
	bBndPts := tb.lineBoundary()
	for _, p := range aBndPts {
		switch tb.classifyPoint(p) {
		case 1:
			set(1, 0, '0')
		case 0:
			set(1, 1, '0')
		default:
			set(1, 2, '0')
		}
	}
	for _, p := range bBndPts {
		switch ta.classifyPoint(p) {
		case 1:
			set(0, 1, '0')
		case 0:
			set(1, 1, '0')
		default:
			set(2, 1, '0')
		}
	}

	// 3. Line segments of A vs B (and vice versa)
	aLineSegs := ta.lineSegs()
	bLineSegs := tb.lineSegs()
	aPolySegs := ta.polySegs()
	bPolySegs := tb.polySegs()
	allBSegs := append(append([]seg2(nil), bLineSegs...), bPolySegs...)
	allASegs := append(append([]seg2(nil), aLineSegs...), aPolySegs...)

	for _, s := range aLineSegs {
		for _, sub := range splitSegAgainst(s, allBSegs) {
			mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
			switch tb.classifyPoint(mid) {
			case 1:
				set(0, 0, '1')
			case 0:
				set(0, 1, '1')
			default:
				set(0, 2, '1')
			}
			// Endpoints might intersect B's interior/boundary at 0-dim points
			for _, ep := range []pt2{sub.a, sub.b} {
				// Only if ep is interior to A (not in aBndPts)
				isABnd := false
				for _, bp := range aBndPts {
					if bp.eq(ep) {
						isABnd = true
						break
					}
				}
				if !isABnd {
					switch tb.classifyPoint(ep) {
					case 1:
						set(0, 0, '0')
					case 0:
						set(0, 1, '0')
					}
				}
			}
		}
	}
	for _, s := range bLineSegs {
		for _, sub := range splitSegAgainst(s, allASegs) {
			mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
			switch ta.classifyPoint(mid) {
			case 1:
				set(0, 0, '1')
			case 0:
				set(1, 0, '1')
			default:
				set(2, 0, '1')
			}
			for _, ep := range []pt2{sub.a, sub.b} {
				isBBnd := false
				for _, bp := range bBndPts {
					if bp.eq(ep) {
						isBBnd = true
						break
					}
				}
				if !isBBnd {
					switch ta.classifyPoint(ep) {
					case 1:
						set(0, 0, '0')
					case 0:
						set(1, 0, '0')
					}
				}
			}
		}
	}

	// 4. Polygon boundaries (1D rings) of A vs B and B vs A
	for _, s := range aPolySegs {
		for _, sub := range splitSegAgainst(s, allBSegs) {
			mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
			switch tb.classifyPoint(mid) {
			case 1:
				set(1, 0, '1')
			case 0:
				set(1, 1, '1')
			default:
				set(1, 2, '1')
			}
			for _, ep := range []pt2{sub.a, sub.b} {
				switch tb.classifyPoint(ep) {
				case 1:
					set(1, 0, '0')
				case 0:
					set(1, 1, '0')
				}
			}
		}
	}
	for _, s := range bPolySegs {
		for _, sub := range splitSegAgainst(s, allASegs) {
			mid := pt2{(sub.a.x + sub.b.x) / 2, (sub.a.y + sub.b.y) / 2}
			switch ta.classifyPoint(mid) {
			case 1:
				set(0, 1, '1')
			case 0:
				set(1, 1, '1')
			default:
				set(2, 1, '1')
			}
			for _, ep := range []pt2{sub.a, sub.b} {
				switch ta.classifyPoint(ep) {
				case 1:
					set(0, 1, '0')
				case 0:
					set(1, 1, '0')
				}
			}
		}
	}

	// 5. Polygon interiors (2D) vs Polygon interiors / exteriors
	if len(ta.polys) > 0 || len(tb.polys) > 0 {
		// Check polygon A interiors against B
		for _, pa := range ta.polys {
			samplePts := polyInteriorSamples(pa, tb.polys)
			for _, p := range samplePts {
				if pointInPolygon(p, pa) == 1 {
					c := tb.classifyPoint(p)
					if c == 1 && len(tb.polys) > 0 {
						// Verify p is actually inside a poly of tb
						inBPoly := false
						for _, pb := range tb.polys {
							if pointInPolygon(p, pb) == 1 {
								inBPoly = true
								break
							}
						}
						if inBPoly {
							set(0, 0, '2')
						} else {
							set(0, 2, '2')
						}
					} else {
						set(0, 2, '2')
					}
				}
			}
			// If A has a polygon and B has NO polygons (only points/lines), A's 2D interior overlaps B's exterior
			if len(tb.polys) == 0 {
				set(0, 2, '2')
			}
		}
		for _, pb := range tb.polys {
			samplePts := polyInteriorSamples(pb, ta.polys)
			for _, p := range samplePts {
				if pointInPolygon(p, pb) == 1 {
					inAPoly := false
					for _, pa := range ta.polys {
						if pointInPolygon(p, pa) == 1 {
							inAPoly = true
							break
						}
					}
					if inAPoly {
						set(0, 0, '2')
					} else {
						set(2, 0, '2')
					}
				}
			}
			if len(ta.polys) == 0 {
				set(2, 0, '2')
			}
		}
	}

	return m
}

// polyInteriorSamples generates candidate interior points for poly (handling intersections/splits with otherPolys).
func polyInteriorSamples(poly *GEOSGeometry, otherPolys []*GEOSGeometry) []pt2 {
	var samples []pt2
	// 1. Sample point strictly inside poly via its own PointOnSurface/Centroid + edge midpoints offset inward
	if pos := poly.PointOnSurface(); pos != nil && !pos.Empty() {
		samples = append(samples, pt2{pos.coords.coords[0].X, pos.coords.coords[0].Y})
	}
	// 2. For every edge of poly and every edge of otherPolys, sample tiny normal offsets on both sides
	var segs []seg2
	for _, r := range poly.rings {
		cs := r.coords.coords
		for i := 0; i < len(cs)-1; i++ {
			segs = append(segs, seg2{pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}})
		}
	}
	var otherSegs []seg2
	for _, op := range otherPolys {
		for _, r := range op.rings {
			cs := r.coords.coords
			for i := 0; i < len(cs)-1; i++ {
				otherSegs = append(otherSegs, seg2{pt2{cs[i].X, cs[i].Y}, pt2{cs[i+1].X, cs[i+1].Y}})
			}
		}
	}
	allSegs := append(append([]seg2(nil), segs...), otherSegs...)
	addOffsets := func(s seg2) {
		dx, dy := s.b.x-s.a.x, s.b.y-s.a.y
		l := math.Hypot(dx, dy)
		if l < 1e-12 {
			return
		}
		mx, my := (s.a.x+s.b.x)/2, (s.a.y+s.b.y)/2
		eps := math.Min(1e-5, l*0.05)
		nx, ny := -dy/l*eps, dx/l*eps
		samples = append(samples, pt2{mx + nx, my + ny}, pt2{mx - nx, my - ny})
	}
	for _, s := range segs {
		for _, sub := range splitSegAgainst(s, otherSegs) {
			addOffsets(sub)
		}
	}
	for _, s := range otherSegs {
		for _, sub := range splitSegAgainst(s, segs) {
			addOffsets(sub)
		}
	}
	// Also sample centroids of triangles or bbox grid if small
	ext := poly.Extent()
	w, h := ext[2]-ext[0], ext[3]-ext[1]
	if w > 0 && h > 0 {
		for gx := 1; gx <= 4; gx++ {
			for gy := 1; gy <= 4; gy++ {
				samples = append(samples, pt2{ext[0] + w*float64(gx)/5.0, ext[1] + h*float64(gy)/5.0})
			}
		}
	}
	_ = allSegs
	return samples
}

// --- PreparedGeometry ---

// PreparedGeometry caches bounding box and pre-indexed geometry for repeated predicate tests.
type PreparedGeometry struct {
	geom *GEOSGeometry
	ext  [4]float64
}

// Prepared returns a PreparedGeometry backed by an independent clone of g.
func (g *GEOSGeometry) Prepared() *PreparedGeometry {
	if g == nil {
		return nil
	}
	cl := g.Clone()
	return &PreparedGeometry{geom: cl, ext: cl.Extent()}
}

func (p *PreparedGeometry) Contains(other *GEOSGeometry) bool {
	if p == nil || other == nil || p.geom.Empty() || other.Empty() {
		return false
	}
	oe := other.Extent()
	if oe[0] < p.ext[0]-geomEps || oe[2] > p.ext[2]+geomEps || oe[1] < p.ext[1]-geomEps || oe[3] > p.ext[3]+geomEps {
		return false
	}
	return p.geom.Contains(other)
}

func (p *PreparedGeometry) ContainsProperly(other *GEOSGeometry) bool {
	if p == nil || other == nil || p.geom.Empty() || other.Empty() {
		return false
	}
	return p.geom.ContainsProperly(other)
}

func (p *PreparedGeometry) CoveredBy(other *GEOSGeometry) bool { return p.geom.CoveredBy(other) }
func (p *PreparedGeometry) Covers(other *GEOSGeometry) bool    { return p.geom.Covers(other) }
func (p *PreparedGeometry) Crosses(other *GEOSGeometry) bool   { return p.geom.Crosses(other) }
func (p *PreparedGeometry) Disjoint(other *GEOSGeometry) bool {
	if p == nil || other == nil || p.geom.Empty() || other.Empty() {
		return true
	}
	if !p.geom.BBOverlaps(other) {
		return true
	}
	return p.geom.Disjoint(other)
}
func (p *PreparedGeometry) Intersects(other *GEOSGeometry) bool { return !p.Disjoint(other) }
func (p *PreparedGeometry) Overlaps(other *GEOSGeometry) bool   { return p.geom.Overlaps(other) }
func (p *PreparedGeometry) Touches(other *GEOSGeometry) bool    { return p.geom.Touches(other) }
func (p *PreparedGeometry) Within(other *GEOSGeometry) bool     { return p.geom.Within(other) }

// MatchesStringPattern provides case-insensitive DE-9IM pattern check helper.
func MatchesStringPattern(matrix, pattern string) bool {
	if len(matrix) != 9 || len(pattern) != 9 {
		return false
	}
	pattern = strings.ToUpper(pattern)
	for i := 0; i < 9; i++ {
		switch pattern[i] {
		case '*':
		case 'T':
			if matrix[i] == 'F' {
				return false
			}
		case 'F':
			if matrix[i] != 'F' {
				return false
			}
		default:
			if matrix[i] != pattern[i] {
				return false
			}
		}
	}
	return true
}
