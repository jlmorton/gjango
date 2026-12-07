package gis

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// GeomTypeID matches GEOS geometry type IDs.
type GeomTypeID int

const (
	GeomTypePoint              GeomTypeID = 0
	GeomTypeLineString         GeomTypeID = 1
	GeomTypeLinearRing         GeomTypeID = 2
	GeomTypePolygon            GeomTypeID = 3
	GeomTypeMultiPoint         GeomTypeID = 4
	GeomTypeMultiLineString    GeomTypeID = 5
	GeomTypeMultiPolygon       GeomTypeID = 6
	GeomTypeGeometryCollection GeomTypeID = 7
)

func (t GeomTypeID) String() string {
	switch t {
	case GeomTypePoint:
		return "Point"
	case GeomTypeLineString:
		return "LineString"
	case GeomTypeLinearRing:
		return "LinearRing"
	case GeomTypePolygon:
		return "Polygon"
	case GeomTypeMultiPoint:
		return "MultiPoint"
	case GeomTypeMultiLineString:
		return "MultiLineString"
	case GeomTypeMultiPolygon:
		return "MultiPolygon"
	case GeomTypeGeometryCollection:
		return "GeometryCollection"
	default:
		return "Unknown"
	}
}

// MaxGeomCollections is Django's default GeometryCollection nesting/breadth guard.
var MaxGeomCollections = 198

// GEOSOption configures GEOSGeometry construction.
type GEOSOption func(*geosBuildCfg)

type geosBuildCfg struct {
	srid               int
	hasSRID            bool
	maxGeomCollections int
	hasMaxGC           bool
}

// WithGEOSSRID sets the SRID on a GEOSGeometry.
func WithGEOSSRID(srid int) GEOSOption {
	return func(c *geosBuildCfg) {
		c.srid = srid
		c.hasSRID = true
	}
}

// WithMaxGeomCollections overrides MaxGeomCollections (pass < 0 to disable limit).
func WithMaxGeomCollections(limit int) GEOSOption {
	return func(c *geosBuildCfg) {
		c.maxGeomCollections = limit
		c.hasMaxGC = true
	}
}

// GEOSGeometry represents a pure-Go GEOS geometry value, supporting all 8 OGC/GEOS types,
// 2D/3D coordinates, SRID tracking, topological predicates, constructive operations,
// and WKT/EWKT/WKB/EWKB/Hex/GeoJSON/KML/GML serialization.
type GEOSGeometry struct {
	typeID  GeomTypeID
	coords  *CoordSeq       // used by Point, LineString, LinearRing
	rings   []*GEOSGeometry // used by Polygon (rings[0] = exterior, rings[1:] = holes)
	geoms   []*GEOSGeometry // used by MultiPoint, MultiLineString, MultiPolygon, GeometryCollection
	srid    int
	hasSRID bool
}

// NewGEOSGeometry parses WKT, EWKT, WKB, HEXEWKB, GeoJSON, or clones an existing geometry.
func NewGEOSGeometry(input any, opts ...GEOSOption) (*GEOSGeometry, error) {
	cfg := geosBuildCfg{maxGeomCollections: MaxGeomCollections, hasMaxGC: true}
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	maxGC := cfg.maxGeomCollections
	if !cfg.hasMaxGC {
		maxGC = MaxGeomCollections
	}
	var g *GEOSGeometry
	var err error
	switch v := input.(type) {
	case *GEOSGeometry:
		if v == nil {
			return nil, fmt.Errorf("TypeError: cannot create GEOSGeometry from nil")
		}
		g = v.Clone()
	case *OGRGeometry:
		if v == nil {
			return nil, fmt.Errorf("TypeError: cannot create GEOSGeometry from nil OGRGeometry")
		}
		g = v.GEOS()
	case []byte:
		g, err = parseGEOSBytes(v, maxGC)
	case string:
		g, err = parseGEOSString(v, maxGC)
	default:
		return nil, fmt.Errorf("TypeError: improper geometry input type %T", input)
	}
	if err != nil {
		return nil, err
	}
	if cfg.hasSRID {
		g.SetSRID(cfg.srid)
	}
	return g, nil
}

// FromStr parses WKT, EWKT, HEXEWKB, or GeoJSON into a GEOSGeometry.
func FromStr(s string, opts ...GEOSOption) (*GEOSGeometry, error) {
	return NewGEOSGeometry(s, opts...)
}

func parseGEOSBytes(data []byte, maxGC int) (*GEOSGeometry, error) {
	if len(data) == 0 {
		return nil, newGEOSException("Invalid WKB input.")
	}
	// Check if ASCII hex string or WKT
	if isLikelyASCIIHex(data) {
		return parseHexEWKB(string(data), maxGC)
	}
	if data[0] == 0 || data[0] == 1 {
		return parseWKB(data, maxGC)
	}
	// Check if it's WKT/EWKT/JSON text
	trim := strings.TrimSpace(string(data))
	if trim != "" && (trim[0] == '{' || strings.HasPrefix(strings.ToUpper(trim), "SRID=") || isWKTPrefix(trim)) {
		return parseGEOSString(string(data), maxGC)
	}
	return nil, newGEOSException("Invalid WKB input.")
}

func parseGEOSString(s string, maxGC int) (*GEOSGeometry, error) {
	trim := strings.TrimSpace(s)
	if trim == "" {
		return nil, fmt.Errorf("ValueError: String input unrecognized as WKT EWKT, and HEXEWKB.")
	}
	if trim[0] == '{' {
		return parseGeoJSON(trim, maxGC)
	}
	if isLikelyASCIIHex([]byte(trim)) && len(trim) >= 10 {
		return parseHexEWKB(trim, maxGC)
	}
	if strings.HasPrefix(strings.ToUpper(trim), "SRID=") {
		return FromEWKT(trim, maxGC)
	}
	if isWKTPrefix(trim) {
		return parseWKT(trim, maxGC)
	}
	// If it looks like hex characters only (even if invalid length/byte order), try hex parse to give Invalid WKB input
	if isHexCharsOnly(trim) && len(trim) >= 2 {
		if _, err := hex.DecodeString(trim); err == nil {
			return parseHexEWKB(trim, maxGC)
		}
		return nil, newGEOSException("Invalid WKB input.")
	}
	return nil, fmt.Errorf("ValueError: String input unrecognized as WKT EWKT, and HEXEWKB.")
}

func isHexCharsOnly(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isLikelyASCIIHex(b []byte) bool {
	if len(b) < 2 || len(b)%2 != 0 {
		return false
	}
	for _, c := range b {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return (b[0] == '0' && (b[1] == '0' || b[1] == '1'))
}

func isWKTPrefix(s string) bool {
	u := strings.ToUpper(s)
	for _, p := range []string{"POINT", "LINESTRING", "LINEARRING", "POLYGON", "MULTIPOINT", "MULTILINESTRING", "MULTIPOLYGON", "GEOMETRYCOLLECTION"} {
		if strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}

// NewPoint creates a Point geometry (empty if no coords, 2D if 2 floats, 3D if 3 floats).
func NewPoint(coords ...float64) (*GEOSGeometry, error) {
	switch len(coords) {
	case 0:
		return &GEOSGeometry{typeID: GeomTypePoint, coords: NewCoordSeq(nil, false)}, nil
	case 2:
		return &GEOSGeometry{typeID: GeomTypePoint, coords: NewCoordSeq([]Coord{{X: coords[0], Y: coords[1]}}, false)}, nil
	case 3:
		return &GEOSGeometry{typeID: GeomTypePoint, coords: NewCoordSeq([]Coord{{X: coords[0], Y: coords[1], Z: coords[2], HasZ: true}}, true)}, nil
	default:
		return nil, fmt.Errorf("TypeError: Point requires 0, 2, or 3 coordinates, got %d", len(coords))
	}
}

// MustPoint creates a Point geometry, panicking on invalid arg count.
func MustPoint(coords ...float64) *GEOSGeometry {
	p, err := NewPoint(coords...)
	if err != nil {
		panic(err)
	}
	return p
}

// NewPointWithSRID creates a Point geometry with an explicit SRID.
func NewPointWithSRID(x, y float64, srid int) *GEOSGeometry {
	p := MustPoint(x, y)
	p.SetSRID(srid)
	return p
}

// NewPoint3DWithSRID creates a 3D Point geometry with an explicit SRID.
func NewPoint3DWithSRID(x, y, z float64, srid int) *GEOSGeometry {
	p := MustPoint(x, y, z)
	p.SetSRID(srid)
	return p
}

// NewLineString creates a LineString from coords (or empty if len(coords) == 0).
func NewLineString(coords []Coord, opts ...GEOSOption) (*GEOSGeometry, error) {
	if len(coords) == 1 {
		return nil, fmt.Errorf("ValueError: LineString requires at least 2 points (got 1)")
	}
	hasZ := false
	for _, c := range coords {
		if c.HasZ {
			hasZ = true
			break
		}
	}
	g := &GEOSGeometry{
		typeID: GeomTypeLineString,
		coords: NewCoordSeq(coords, hasZ),
	}
	applyGEOSOpts(g, opts)
	return g, nil
}

// NewLinearRing creates a LinearRing from coords (auto-closing if needed when len >= 3).
func NewLinearRing(coords []Coord, opts ...GEOSOption) (*GEOSGeometry, error) {
	if len(coords) == 0 {
		g := &GEOSGeometry{typeID: GeomTypeLinearRing, coords: NewCoordSeq(nil, false)}
		applyGEOSOpts(g, opts)
		return g, nil
	}
	if len(coords) < 3 {
		return nil, fmt.Errorf("ValueError: LinearRing requires at least 3 points")
	}
	hasZ := false
	for _, c := range coords {
		if c.HasZ {
			hasZ = true
			break
		}
	}
	ringCoords := make([]Coord, len(coords))
	copy(ringCoords, coords)
	first := ringCoords[0]
	last := ringCoords[len(ringCoords)-1]
	if first.X != last.X || first.Y != last.Y || (hasZ && first.Z != last.Z) {
		ringCoords = append(ringCoords, first)
	}
	if len(ringCoords) < 4 {
		return nil, fmt.Errorf("ValueError: LinearRing requires at least 4 coordinates when closed")
	}
	g := &GEOSGeometry{
		typeID: GeomTypeLinearRing,
		coords: NewCoordSeq(ringCoords, hasZ),
	}
	applyGEOSOpts(g, opts)
	return g, nil
}

// NewPolygon creates a Polygon from exterior and optional interior rings.
func NewPolygon(rings ...*GEOSGeometry) (*GEOSGeometry, error) {
	if len(rings) == 0 {
		emptyRing := &GEOSGeometry{typeID: GeomTypeLinearRing, coords: NewCoordSeq(nil, false)}
		return &GEOSGeometry{typeID: GeomTypePolygon, rings: []*GEOSGeometry{emptyRing}}, nil
	}
	cloned := make([]*GEOSGeometry, len(rings))
	for i, r := range rings {
		if r == nil {
			return nil, fmt.Errorf("TypeError: polygon ring cannot be nil")
		}
		if r.typeID == GeomTypeLineString {
			lr, err := NewLinearRing(r.coords.Coords())
			if err != nil {
				return nil, err
			}
			r = lr
		} else if r.typeID != GeomTypeLinearRing {
			return nil, fmt.Errorf("TypeError: polygon rings must be LinearRing, got %s", r.GeomType())
		}
		cloned[i] = r.Clone()
	}
	return &GEOSGeometry{typeID: GeomTypePolygon, rings: cloned}, nil
}

// PolygonFromBBox creates a Polygon representing the bounding box [xmin, ymin, xmax, ymax].
func PolygonFromBBox(xmin, ymin, xmax, ymax float64) *GEOSGeometry {
	lr, _ := NewLinearRing([]Coord{
		{X: xmin, Y: ymin},
		{X: xmin, Y: ymax},
		{X: xmax, Y: ymax},
		{X: xmax, Y: ymin},
		{X: xmin, Y: ymin},
	})
	p, _ := NewPolygon(lr)
	return p
}

// NewMultiPoint creates a MultiPoint from points.
func NewMultiPoint(points ...*GEOSGeometry) (*GEOSGeometry, error) {
	return newCollection(GeomTypeMultiPoint, GeomTypePoint, points...)
}

// NewMultiLineString creates a MultiLineString from line strings.
func NewMultiLineString(lines ...*GEOSGeometry) (*GEOSGeometry, error) {
	return newCollection(GeomTypeMultiLineString, GeomTypeLineString, lines...)
}

// NewMultiPolygon creates a MultiPolygon from polygons.
func NewMultiPolygon(polys ...*GEOSGeometry) (*GEOSGeometry, error) {
	return newCollection(GeomTypeMultiPolygon, GeomTypePolygon, polys...)
}

// NewGeometryCollection creates a GeometryCollection from geometries.
func NewGeometryCollection(geoms ...*GEOSGeometry) (*GEOSGeometry, error) {
	children := make([]*GEOSGeometry, len(geoms))
	for i, g := range geoms {
		if g == nil {
			return nil, fmt.Errorf("TypeError: geometry collection item cannot be nil")
		}
		children[i] = g.Clone()
	}
	return &GEOSGeometry{typeID: GeomTypeGeometryCollection, geoms: children}, nil
}

func newCollection(collType, elemType GeomTypeID, items ...*GEOSGeometry) (*GEOSGeometry, error) {
	children := make([]*GEOSGeometry, len(items))
	for i, g := range items {
		if g == nil || g.typeID != elemType {
			return nil, fmt.Errorf("TypeError: %s requires %s elements", collType, elemType)
		}
		children[i] = g.Clone()
	}
	return &GEOSGeometry{typeID: collType, geoms: children}, nil
}

func applyGEOSOpts(g *GEOSGeometry, opts []GEOSOption) {
	var cfg geosBuildCfg
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	if cfg.hasSRID {
		g.SetSRID(cfg.srid)
	}
}

// --- Accessors & Properties ---

func (g *GEOSGeometry) GeomTypeID() GeomTypeID { return g.typeID }
func (g *GEOSGeometry) GeomType() string       { return g.typeID.String() }

func (g *GEOSGeometry) SRID() int {
	if g == nil || !g.hasSRID {
		return 0
	}
	return g.srid
}

func (g *GEOSGeometry) HasSRID() bool {
	return g != nil && g.hasSRID
}

func (g *GEOSGeometry) SetSRID(srid int) {
	if g == nil {
		return
	}
	g.srid = srid
	g.hasSRID = true
	for _, r := range g.rings {
		r.SetSRID(srid)
	}
	for _, ch := range g.geoms {
		ch.SetSRID(srid)
	}
}

func (g *GEOSGeometry) ClearSRID() {
	if g == nil {
		return
	}
	g.srid = 0
	g.hasSRID = false
	for _, r := range g.rings {
		r.ClearSRID()
	}
	for _, ch := range g.geoms {
		ch.ClearSRID()
	}
}

func (g *GEOSGeometry) HasZ() bool {
	if g == nil {
		return false
	}
	if g.coords != nil {
		return g.coords.HasZ()
	}
	for _, r := range g.rings {
		if r.HasZ() {
			return true
		}
	}
	for _, ch := range g.geoms {
		if ch.HasZ() {
			return true
		}
	}
	return false
}

func (g *GEOSGeometry) HasM() bool {
	if g == nil {
		return false
	}
	if g.coords != nil {
		return g.coords.HasM()
	}
	for _, r := range g.rings {
		if r.HasM() {
			return true
		}
	}
	for _, ch := range g.geoms {
		if ch.HasM() {
			return true
		}
	}
	return false
}

func (g *GEOSGeometry) CoordDim() int {
	if g.HasZ() {
		return 3
	}
	return 2
}

// Dims returns the topological dimension (-1 for empty collection, 0 for point, 1 for line, 2 for polygon).
func (g *GEOSGeometry) Dims() int {
	if g == nil {
		return -1
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeMultiPoint:
		if g.typeID == GeomTypeMultiPoint && len(g.geoms) == 0 {
			return 0
		}
		return 0
	case GeomTypeLineString, GeomTypeLinearRing, GeomTypeMultiLineString:
		return 1
	case GeomTypePolygon, GeomTypeMultiPolygon:
		return 2
	case GeomTypeGeometryCollection:
		maxD := -1
		for _, ch := range g.geoms {
			if d := ch.Dims(); d > maxD {
				maxD = d
			}
		}
		return maxD
	}
	return -1
}

// Empty reports whether the geometry has no coordinates/elements.
func (g *GEOSGeometry) Empty() bool {
	if g == nil {
		return true
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeLineString, GeomTypeLinearRing:
		return g.coords == nil || g.coords.Len() == 0
	case GeomTypePolygon:
		if len(g.rings) == 0 {
			return true
		}
		return g.rings[0].Empty()
	default:
		if len(g.geoms) == 0 {
			return true
		}
		for _, ch := range g.geoms {
			if !ch.Empty() {
				return false
			}
		}
		return true
	}
}

// NumGeom returns the number of sub-geometries (matching Django's num_geom).
func (g *GEOSGeometry) NumGeom() int {
	if g == nil {
		return 0
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeLineString, GeomTypeLinearRing, GeomTypePolygon:
		return 1
	default:
		return len(g.geoms)
	}
}

// NumGeometries is an alias for NumGeom.
func (g *GEOSGeometry) NumGeometries() int { return g.NumGeom() }

// Len returns Python's len(geom) (0 for empty Point/LineString/Collection; 1+holes for Polygon).
func (g *GEOSGeometry) Len() int {
	if g == nil {
		return 0
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeLineString, GeomTypeLinearRing:
		return g.coords.Len()
	case GeomTypePolygon:
		return len(g.rings)
	default:
		return len(g.geoms)
	}
}

// NumCoords returns the total number of vertices in g.
func (g *GEOSGeometry) NumCoords() int {
	if g == nil {
		return 0
	}
	switch g.typeID {
	case GeomTypePoint, GeomTypeLineString, GeomTypeLinearRing:
		return g.coords.Len()
	case GeomTypePolygon:
		n := 0
		for _, r := range g.rings {
			n += r.NumCoords()
		}
		return n
	default:
		n := 0
		for _, ch := range g.geoms {
			n += ch.NumCoords()
		}
		return n
	}
}

// NumPoints is an alias for NumCoords.
func (g *GEOSGeometry) NumPoints() int { return g.NumCoords() }

// NumInteriorRings returns the number of interior rings in a Polygon.
func (g *GEOSGeometry) NumInteriorRings() int {
	if g == nil || g.typeID != GeomTypePolygon || len(g.rings) <= 1 {
		return 0
	}
	return len(g.rings) - 1
}

// CoordSeq returns the CoordSeq for Point/LineString/LinearRing (or Shell for Polygon).
func (g *GEOSGeometry) CoordSeq() *CoordSeq {
	if g == nil {
		return nil
	}
	if g.typeID == GeomTypePolygon && len(g.rings) > 0 {
		return g.rings[0].coords
	}
	return g.coords
}

// X, Y, Z accessors for Point (or slice of X/Y/Z for LineString/LinearRing).
func (g *GEOSGeometry) X() (float64, error) {
	if g == nil || g.typeID != GeomTypePoint {
		return 0, newGEOSException("X() is only valid on Point")
	}
	return g.coords.GetX(0)
}

func (g *GEOSGeometry) Y() (float64, error) {
	if g == nil || g.typeID != GeomTypePoint {
		return 0, newGEOSException("Y() is only valid on Point")
	}
	return g.coords.GetY(0)
}

func (g *GEOSGeometry) Z() (float64, error) {
	if g == nil || g.typeID != GeomTypePoint {
		return 0, newGEOSException("Z() is only valid on Point")
	}
	if !g.HasZ() {
		return 0, newGEOSException("Point has no Z coordinate")
	}
	return g.coords.GetZ(0)
}

func (g *GEOSGeometry) SetX(x float64) error {
	if g == nil || g.typeID != GeomTypePoint {
		return newGEOSException("SetX() is only valid on Point")
	}
	return g.coords.SetX(0, x)
}

func (g *GEOSGeometry) SetY(y float64) error {
	if g == nil || g.typeID != GeomTypePoint {
		return newGEOSException("SetY() is only valid on Point")
	}
	return g.coords.SetY(0, y)
}

func (g *GEOSGeometry) SetZ(z float64) error {
	if g == nil || g.typeID != GeomTypePoint {
		return newGEOSException("SetZ() is only valid on Point")
	}
	if !g.HasZ() {
		return newGEOSException("Cannot set Z value on 2D Point")
	}
	return g.coords.SetZ(0, z)
}

// XS, YS, ZS return coordinate component slices for LineString/LinearRing.
func (g *GEOSGeometry) XS() []float64 {
	if g == nil || g.coords == nil {
		return nil
	}
	out := make([]float64, g.coords.Len())
	for i, c := range g.coords.coords {
		out[i] = c.X
	}
	return out
}

func (g *GEOSGeometry) YS() []float64 {
	if g == nil || g.coords == nil {
		return nil
	}
	out := make([]float64, g.coords.Len())
	for i, c := range g.coords.coords {
		out[i] = c.Y
	}
	return out
}

func (g *GEOSGeometry) ZS() []float64 {
	if g == nil || g.coords == nil || !g.HasZ() {
		return nil
	}
	out := make([]float64, g.coords.Len())
	for i, c := range g.coords.coords {
		out[i] = c.Z
	}
	return out
}

// SetPointCoords sets the tuple of a Point (enforcing dimension match).
func (g *GEOSGeometry) SetPointCoords(vals ...float64) error {
	if g == nil || g.typeID != GeomTypePoint {
		return newGEOSException("SetPointCoords is only valid on Point")
	}
	return g.coords.Set(0, vals...)
}

// CoordsTuple returns nested coordinate slices matching Django's .coords / .tuple.
func (g *GEOSGeometry) CoordsTuple() any {
	if g == nil {
		return nil
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			return []float64{}
		}
		return g.coords.coords[0].Tuple()
	case GeomTypeLineString, GeomTypeLinearRing:
		return g.coords.Tuple()
	case GeomTypePolygon:
		out := make([][][]float64, len(g.rings))
		for i, r := range g.rings {
			out[i] = r.coords.Tuple()
		}
		return out
	default:
		out := make([]any, len(g.geoms))
		for i, ch := range g.geoms {
			out[i] = ch.CoordsTuple()
		}
		return out
	}
}

// Shell returns the exterior ring of a Polygon.
func (g *GEOSGeometry) Shell() *GEOSGeometry {
	if g == nil || g.typeID != GeomTypePolygon || len(g.rings) == 0 {
		return nil
	}
	return g.rings[0]
}

// Holes returns the interior rings of a Polygon.
func (g *GEOSGeometry) Holes() []*GEOSGeometry {
	if g == nil || g.typeID != GeomTypePolygon || len(g.rings) <= 1 {
		return nil
	}
	return g.rings[1:]
}

// Geoms returns child geometries for Multi* and GeometryCollection.
func (g *GEOSGeometry) Geoms() []*GEOSGeometry {
	if g == nil {
		return nil
	}
	return g.geoms
}

// GetItem indexes into Point (float), LineString/LinearRing (Coord tuple), Polygon (LinearRing), or Collection (GEOSGeometry).
func (g *GEOSGeometry) GetItem(i int) (any, error) {
	if g == nil {
		return nil, newGEOSIndexError("nil geometry")
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			return nil, newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		t := g.coords.coords[0].Tuple()
		idx := i
		if idx < 0 {
			idx += len(t)
		}
		if idx < 0 || idx >= len(t) {
			return nil, newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		return t[idx], nil
	case GeomTypeLineString, GeomTypeLinearRing:
		c, err := g.coords.Get(i)
		if err != nil {
			return nil, err
		}
		return c.Tuple(), nil
	case GeomTypePolygon:
		n := len(g.rings)
		idx := i
		if idx < 0 {
			idx += n
		}
		if idx < 0 || idx >= n {
			return nil, newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		return g.rings[idx], nil
	default:
		n := len(g.geoms)
		idx := i
		if idx < 0 {
			idx += n
		}
		if idx < 0 || idx >= n {
			return nil, newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		return g.geoms[idx], nil
	}
}

// SetItem updates an element at index i.
func (g *GEOSGeometry) SetItem(i int, val any) error {
	if g == nil {
		return newGEOSIndexError("nil geometry")
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			return newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		f, ok := toFloat64(val)
		if !ok {
			return fmt.Errorf("TypeError: expected float for Point coordinate")
		}
		n := 2
		if g.HasZ() {
			n = 3
		}
		idx := i
		if idx < 0 {
			idx += n
		}
		if idx < 0 || idx >= n {
			return newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		switch idx {
		case 0:
			g.coords.coords[0].X = f
		case 1:
			g.coords.coords[0].Y = f
		case 2:
			g.coords.coords[0].Z = f
		}
		return nil
	case GeomTypeLineString, GeomTypeLinearRing:
		coords, err := toFloatSlice(val)
		if err != nil {
			return err
		}
		return g.coords.Set(i, coords...)
	case GeomTypePolygon:
		r, ok := val.(*GEOSGeometry)
		if !ok || r == nil || r.typeID != GeomTypeLinearRing {
			return fmt.Errorf("TypeError: Polygon item must be LinearRing")
		}
		n := len(g.rings)
		idx := i
		if idx < 0 {
			idx += n
		}
		if idx < 0 || idx >= n {
			return newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		cp := r.Clone()
		if g.hasSRID {
			cp.SetSRID(g.srid)
		}
		g.rings[idx] = cp
		return nil
	default:
		ch, ok := val.(*GEOSGeometry)
		if !ok || ch == nil {
			return fmt.Errorf("TypeError: collection item must be GEOSGeometry")
		}
		n := len(g.geoms)
		idx := i
		if idx < 0 {
			idx += n
		}
		if idx < 0 || idx >= n {
			return newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		cp := ch.Clone()
		if g.hasSRID {
			cp.SetSRID(g.srid)
		}
		g.geoms[idx] = cp
		return nil
	}
}

// SetLineCoords replaces all coordinates in a LineString/LinearRing (slice assignment ls[:] = ...).
func (g *GEOSGeometry) SetLineCoords(coords []Coord) error {
	if g == nil || (g.typeID != GeomTypeLineString && g.typeID != GeomTypeLinearRing) {
		return newGEOSException("SetLineCoords only valid on LineString/LinearRing")
	}
	if len(coords) == 0 {
		g.coords = NewCoordSeq(nil, false)
		return nil
	}
	if g.typeID == GeomTypeLineString {
		nl, err := NewLineString(coords)
		if err != nil {
			return err
		}
		g.coords = nl.coords
		return nil
	}
	nlr, err := NewLinearRing(coords)
	if err != nil {
		return err
	}
	g.coords = nlr.coords
	return nil
}

// SetPolygonRings replaces all rings in a Polygon (pol[:] = ...).
func (g *GEOSGeometry) SetPolygonRings(rings []*GEOSGeometry) error {
	if g == nil || g.typeID != GeomTypePolygon {
		return newGEOSException("SetPolygonRings only valid on Polygon")
	}
	np, err := NewPolygon(rings...)
	if err != nil {
		return err
	}
	if g.hasSRID {
		np.SetSRID(g.srid)
	}
	g.rings = np.rings
	return nil
}

// SetCollectionGeoms replaces all child geometries in a Multi*/GeometryCollection (gc[:] = ...).
func (g *GEOSGeometry) SetCollectionGeoms(geoms []*GEOSGeometry) error {
	if g == nil || g.typeID < GeomTypeMultiPoint {
		return newGEOSException("SetCollectionGeoms only valid on collections")
	}
	cloned := make([]*GEOSGeometry, len(geoms))
	for i, ch := range geoms {
		if ch == nil {
			return fmt.Errorf("TypeError: nil geometry in collection")
		}
		cp := ch.Clone()
		if g.hasSRID {
			cp.SetSRID(g.srid)
		}
		cloned[i] = cp
	}
	g.geoms = cloned
	return nil
}

// Clone returns a deep copy of g.
func (g *GEOSGeometry) Clone() *GEOSGeometry {
	if g == nil {
		return nil
	}
	cp := &GEOSGeometry{
		typeID:  g.typeID,
		srid:    g.srid,
		hasSRID: g.hasSRID,
	}
	if g.coords != nil {
		cp.coords = g.coords.Clone()
	}
	if g.rings != nil {
		cp.rings = make([]*GEOSGeometry, len(g.rings))
		for i, r := range g.rings {
			cp.rings[i] = r.Clone()
		}
	}
	if g.geoms != nil {
		cp.geoms = make([]*GEOSGeometry, len(g.geoms))
		for i, ch := range g.geoms {
			cp.geoms[i] = ch.Clone()
		}
	}
	return cp
}

// Extent returns (xmin, ymin, xmax, ymax) of g.
func (g *GEOSGeometry) Extent() [4]float64 {
	if g == nil || g.Empty() {
		return [4]float64{0, 0, 0, 0}
	}
	xmin, ymin := math.Inf(1), math.Inf(1)
	xmax, ymax := math.Inf(-1), math.Inf(-1)
	g.visitCoords(func(c Coord) {
		if c.X < xmin {
			xmin = c.X
		}
		if c.Y < ymin {
			ymin = c.Y
		}
		if c.X > xmax {
			xmax = c.X
		}
		if c.Y > ymax {
			ymax = c.Y
		}
	})
	return [4]float64{xmin, ymin, xmax, ymax}
}

// Extent3D returns (xmin, ymin, zmin, xmax, ymax, zmax) of g.
func (g *GEOSGeometry) Extent3D() [6]float64 {
	if g == nil || g.Empty() {
		return [6]float64{0, 0, 0, 0, 0, 0}
	}
	xmin, ymin, zmin := math.Inf(1), math.Inf(1), math.Inf(1)
	xmax, ymax, zmax := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	hasZ := g.HasZ()
	g.visitCoords(func(c Coord) {
		if c.X < xmin {
			xmin = c.X
		}
		if c.Y < ymin {
			ymin = c.Y
		}
		if c.X > xmax {
			xmax = c.X
		}
		if c.Y > ymax {
			ymax = c.Y
		}
		z := 0.0
		if hasZ && c.HasZ {
			z = c.Z
		}
		if z < zmin {
			zmin = z
		}
		if z > zmax {
			zmax = z
		}
	})
	return [6]float64{xmin, ymin, zmin, xmax, ymax, zmax}
}

func (g *GEOSGeometry) visitCoords(fn func(Coord)) {
	if g == nil {
		return
	}
	if g.coords != nil {
		for _, c := range g.coords.coords {
			fn(c)
		}
	}
	for _, r := range g.rings {
		r.visitCoords(fn)
	}
	for _, ch := range g.geoms {
		ch.visitCoords(fn)
	}
}

func (g *GEOSGeometry) transformCoords(fn func(Coord) (Coord, error)) error {
	if g == nil {
		return nil
	}
	if g.coords != nil {
		for i, c := range g.coords.coords {
			nc, err := fn(c)
			if err != nil {
				return err
			}
			nc.HasZ = c.HasZ
			g.coords.coords[i] = nc
		}
	}
	for _, r := range g.rings {
		if err := r.transformCoords(fn); err != nil {
			return err
		}
	}
	for _, ch := range g.geoms {
		if err := ch.transformCoords(fn); err != nil {
			return err
		}
	}
	return nil
}

// Transform transforms g to targetSRS (int SRID, string, *SpatialReference, or *CoordTransform).
// If clone is true, returns a transformed clone without modifying g.
func (g *GEOSGeometry) Transform(target any, clone bool) (*GEOSGeometry, error) {
	if g == nil {
		return nil, newGEOSException("cannot transform nil geometry")
	}
	if !g.hasSRID || g.srid <= 0 {
		return nil, newGEOSException("Calling transform() with no SRID set is not supported")
	}
	var ct *CoordTransform
	var targetSRID int
	var hasTargetSRID bool

	switch t := target.(type) {
	case *CoordTransform:
		if t == nil {
			return nil, newGEOSException("nil CoordTransform")
		}
		ct = t
		if id, ok := t.Target.SRID(); ok {
			targetSRID = id
			hasTargetSRID = true
		}
	case *SpatialReference:
		if t == nil {
			return nil, newGEOSException("nil SpatialReference")
		}
		src, err := NewSpatialReference(g.srid)
		if err != nil {
			return nil, err
		}
		ct, err = NewCoordTransform(src, t)
		if err != nil {
			return nil, err
		}
		if id, ok := t.SRID(); ok {
			targetSRID = id
			hasTargetSRID = true
		}
	case int:
		if t == g.srid {
			if clone {
				return g.Clone(), nil
			}
			return g, nil
		}
		src, err := NewSpatialReference(g.srid)
		if err != nil {
			return nil, err
		}
		dst, err := NewSpatialReference(t)
		if err != nil {
			return nil, err
		}
		ct, err = NewCoordTransform(src, dst)
		if err != nil {
			return nil, err
		}
		targetSRID = t
		hasTargetSRID = true
	case string:
		src, err := NewSpatialReference(g.srid)
		if err != nil {
			return nil, err
		}
		dst, err := NewSpatialReference(t)
		if err != nil {
			return nil, err
		}
		ct, err = NewCoordTransform(src, dst)
		if err != nil {
			return nil, err
		}
		if id, ok := dst.SRID(); ok {
			targetSRID = id
			hasTargetSRID = true
		}
	default:
		return nil, newGEOSException(fmt.Sprintf("unsupported transform target %T", target))
	}

	out := g
	if clone {
		out = g.Clone()
	}
	if !out.Empty() {
		err := out.transformCoords(func(c Coord) (Coord, error) {
			nx, ny, nz, err := ct.TransformPoint(c.X, c.Y, c.Z)
			if err != nil {
				return Coord{}, err
			}
			return Coord{X: nx, Y: ny, Z: nz, HasZ: c.HasZ}, nil
		})
		if err != nil {
			return nil, err
		}
	}
	if hasTargetSRID {
		out.SetSRID(targetSRID)
	}
	return out, nil
}

// OGR returns an OGRGeometry copy of g.
func (g *GEOSGeometry) OGR() *OGRGeometry {
	if g == nil {
		return nil
	}
	var srs *SpatialReference
	if g.hasSRID && g.srid > 0 {
		srs, _ = NewSpatialReference(g.srid)
	}
	return &OGRGeometry{
		geom: g.Clone(),
		srs:  srs,
	}
}

// SRS returns the SpatialReference for g's SRID, or nil if unset.
func (g *GEOSGeometry) SRS() *SpatialReference {
	if g == nil || !g.hasSRID || g.srid <= 0 {
		return nil
	}
	srs, err := NewSpatialReference(g.srid)
	if err != nil {
		return nil
	}
	return srs
}

// Deconstruct returns ("django.contrib.gis.geos...", args, kwargs) matching Django's deconstruct().
func (g *GEOSGeometry) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{}
	if g.hasSRID {
		kwargs["srid"] = g.srid
	}
	switch g.typeID {
	case GeomTypePoint:
		var args []any
		if !g.Empty() {
			c := g.coords.coords[0]
			args = append(args, c.X, c.Y)
			if c.HasZ {
				args = append(args, c.Z)
			}
		}
		return "django.contrib.gis.geos.point.Point", args, kwargs
	case GeomTypeLineString:
		return "django.contrib.gis.geos.linestring.LineString", []any{g.coords.Tuple()}, kwargs
	case GeomTypeLinearRing:
		return "django.contrib.gis.geos.linestring.LinearRing", []any{g.coords.Tuple()}, kwargs
	case GeomTypePolygon:
		args := make([]any, len(g.rings))
		for i, r := range g.rings {
			args[i] = r.coords.Tuple()
		}
		return "django.contrib.gis.geos.polygon.Polygon", args, kwargs
	case GeomTypeMultiPoint:
		args := make([]any, len(g.geoms))
		for i, c := range g.geoms {
			args[i] = c
		}
		return "django.contrib.gis.geos.collections.MultiPoint", args, kwargs
	case GeomTypeMultiLineString:
		args := make([]any, len(g.geoms))
		for i, c := range g.geoms {
			args[i] = c
		}
		return "django.contrib.gis.geos.collections.MultiLineString", args, kwargs
	case GeomTypeMultiPolygon:
		args := make([]any, len(g.geoms))
		for i, c := range g.geoms {
			args[i] = c
		}
		return "django.contrib.gis.geos.collections.MultiPolygon", args, kwargs
	default:
		args := make([]any, len(g.geoms))
		for i, c := range g.geoms {
			args[i] = c
		}
		return "django.contrib.gis.geos.collections.GeometryCollection", args, kwargs
	}
}

// String implements fmt.Stringer returning EWKT.
func (g *GEOSGeometry) String() string {
	return g.EWKT()
}

// MarshalJSON implements json.Marshaler returning GeoJSON.
func (g *GEOSGeometry) MarshalJSON() ([]byte, error) {
	return json.Marshal(json.RawMessage(g.GeoJSON()))
}

// IsCounterClockwise reports whether a LinearRing's coordinates are counter-clockwise.
func (g *GEOSGeometry) IsCounterClockwise() (bool, error) {
	if g == nil || g.typeID != GeomTypeLinearRing {
		return false, newGEOSException("is_counterclockwise is only valid on LinearRing")
	}
	return g.coords.IsCounterClockwise()
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	}
	return 0, false
}

func toFloatSlice(v any) ([]float64, error) {
	switch x := v.(type) {
	case []float64:
		return x, nil
	case [2]float64:
		return []float64{x[0], x[1]}, nil
	case [3]float64:
		return []float64{x[0], x[1], x[2]}, nil
	case *GEOSGeometry:
		if x != nil && x.typeID == GeomTypePoint && !x.Empty() {
			return x.coords.coords[0].Tuple(), nil
		}
	case Coord:
		return x.Tuple(), nil
	}
	return nil, fmt.Errorf("TypeError: expected coordinate tuple")
}
