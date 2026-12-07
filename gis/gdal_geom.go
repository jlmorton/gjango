package gis

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// OGRGeomType represents an OGR WKB geometry type code and name.
type OGRGeomType struct {
	Num  int
	Name string
}

const WKB25Bit = -2147483648 // int32(0x80000000)

var ogrTypeNames = map[int]string{
	0:                  "Unknown",
	1:                  "Point",
	2:                  "LineString",
	3:                  "Polygon",
	4:                  "MultiPoint",
	5:                  "MultiLineString",
	6:                  "MultiPolygon",
	7:                  "GeometryCollection",
	8:                  "CircularString",
	9:                  "CompoundCurve",
	10:                 "CurvePolygon",
	11:                 "MultiCurve",
	12:                 "MultiSurface",
	100:                "None",
	101:                "LinearRing",
	WKB25Bit + 1:       "Point25D",
	WKB25Bit + 2:       "LineString25D",
	WKB25Bit + 3:       "Polygon25D",
	WKB25Bit + 4:       "MultiPoint25D",
	WKB25Bit + 5:       "MultiLineString25D",
	WKB25Bit + 6:       "MultiPolygon25D",
	WKB25Bit + 7:       "GeometryCollection25D",
	1008:               "CircularStringZ",
	1009:               "CompoundCurveZ",
	1010:               "CurvePolygonZ",
	1011:               "MultiCurveZ",
	1012:               "MultiSurfaceZ",
	2001:               "PointM",
	2002:               "LineStringM",
	2003:               "PolygonM",
	2004:               "MultiPointM",
	2005:               "MultiLineStringM",
	2006:               "MultiPolygonM",
	2007:               "GeometryCollectionM",
	2008:               "CircularStringM",
	2009:               "CompoundCurveM",
	2010:               "CurvePolygonM",
	2011:               "MultiCurveM",
	2012:               "MultiSurfaceM",
	3001:               "PointZM",
	3002:               "LineStringZM",
	3003:               "PolygonZM",
	3004:               "MultiPointZM",
	3005:               "MultiLineStringZM",
	3006:               "MultiPolygonZM",
	3007:               "GeometryCollectionZM",
	3008:               "CircularStringZM",
	3009:               "CompoundCurveZM",
	3010:               "CurvePolygonZM",
	3011:               "MultiCurveZM",
	3012:               "MultiSurfaceZM",
}

// NewOGRGeomType constructs an OGRGeomType from an int code or string name.
func NewOGRGeomType(input any) (OGRGeomType, error) {
	switch v := input.(type) {
	case int:
		if v >= 1001 && v <= 1007 {
			v = WKB25Bit + (v - 1000)
		}
		if name, ok := ogrTypeNames[v]; ok {
			return OGRGeomType{Num: v, Name: name}, nil
		}
		return OGRGeomType{}, newGDALException(fmt.Sprintf("Invalid OGR geometry type: %d", v))
	case string:
		norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), " ", ""))
		if norm == "geometry" {
			return OGRGeomType{Num: 0, Name: "Unknown"}, nil
		}
		for code, name := range ogrTypeNames {
			if strings.ToLower(name) == norm {
				return OGRGeomType{Num: code, Name: name}, nil
			}
		}
		// Check Z aliases like "PointZ" -> Point25D
		if strings.HasSuffix(norm, "z") && !strings.HasSuffix(norm, "25d") {
			base := strings.TrimSuffix(norm, "z")
			for code, name := range ogrTypeNames {
				if code >= 1 && code <= 7 && strings.ToLower(name) == base {
					c25 := WKB25Bit + code
					return OGRGeomType{Num: c25, Name: ogrTypeNames[c25]}, nil
				}
			}
		}
		return OGRGeomType{}, newGDALException(fmt.Sprintf("Invalid OGR geometry type: %q", v))
	case OGRGeomType:
		return v, nil
	default:
		return OGRGeomType{}, newGDALException(fmt.Sprintf("Invalid OGR geometry type input %T", input))
	}
}

func (t OGRGeomType) String() string { return t.Name }
func (t OGRGeomType) Repr() string   { return fmt.Sprintf("<OGRGeomType: %s>", t.Name) }

// Django returns the corresponding GeoDjango field class name (or "" for None).
func (t OGRGeomType) Django() string {
	base := t.Num
	if base < 0 {
		base = base - WKB25Bit
	} else if base >= 1000 {
		base = base % 1000
	}
	switch base {
	case 0:
		return "GeometryField"
	case 1:
		return "PointField"
	case 2, 101:
		return "LineStringField"
	case 3:
		return "PolygonField"
	case 4:
		return "MultiPointField"
	case 5:
		return "MultiLineStringField"
	case 6:
		return "MultiPolygonField"
	case 7:
		return "GeometryCollectionField"
	case 100:
		return ""
	default:
		return "GeometryField"
	}
}

// Envelope represents a 2D bounding box (min_x, min_y, max_x, max_y).
type Envelope struct {
	MinX, MinY, MaxX, MaxY float64
}

// NewEnvelope constructs an Envelope from 4 numbers (or [4]float64 / []float64).
func NewEnvelope(args ...any) (*Envelope, error) {
	var vals [4]float64
	if len(args) == 1 {
		switch a := args[0].(type) {
		case [4]float64:
			vals = a
		case []float64:
			if len(a) != 4 {
				return nil, newGDALException("Envelope requires 4 values")
			}
			copy(vals[:], a)
		case *Envelope:
			if a == nil {
				return nil, newGDALException("nil Envelope")
			}
			return &Envelope{a.MinX, a.MinY, a.MaxX, a.MaxY}, nil
		case []any:
			if len(a) != 4 {
				return nil, newGDALException("Envelope requires 4 values")
			}
			for i, item := range a {
				f, err := parseEnvelopeNum(item)
				if err != nil {
					return nil, err
				}
				vals[i] = f
			}
		case string:
			return nil, fmt.Errorf("TypeError: invalid Envelope argument %T", args[0])
		default:
			return nil, newGDALException(fmt.Sprintf("invalid Envelope argument %T", args[0]))
		}
	} else if len(args) == 4 {
		for i, item := range args {
			f, err := parseEnvelopeNum(item)
			if err != nil {
				return nil, err
			}
			vals[i] = f
		}
	} else {
		return nil, newGDALException("Envelope requires 1 tuple or 4 numbers")
	}

	if vals[0] > vals[2] || vals[1] > vals[3] {
		return nil, newGDALException("Invalid Envelope bounds: min > max")
	}
	return &Envelope{MinX: vals[0], MinY: vals[1], MaxX: vals[2], MaxY: vals[3]}, nil
}

func parseEnvelopeNum(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case string:
		f, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return 0, fmt.Errorf("ValueError: invalid number %q", x)
		}
		return f, nil
	default:
		return 0, fmt.Errorf("TypeError: expected number, got %T", v)
	}
}

func (e *Envelope) Tuple() [4]float64 {
	if e == nil {
		return [4]float64{}
	}
	return [4]float64{e.MinX, e.MinY, e.MaxX, e.MaxY}
}

func (e *Envelope) LL() [2]float64 { return [2]float64{e.MinX, e.MinY} }
func (e *Envelope) UR() [2]float64 { return [2]float64{e.MaxX, e.MaxY} }

func (e *Envelope) String() string {
	return fmt.Sprintf("(%s, %s, %s, %s)", formatKMLNum(e.MinX), formatKMLNum(e.MinY), formatKMLNum(e.MaxX), formatKMLNum(e.MaxY))
}

func (e *Envelope) WKT() string {
	return fmt.Sprintf("POLYGON((%s %s,%s %s,%s %s,%s %s,%s %s))",
		formatKMLNum(e.MinX), formatKMLNum(e.MinY),
		formatKMLNum(e.MinX), formatKMLNum(e.MaxY),
		formatKMLNum(e.MaxX), formatKMLNum(e.MaxY),
		formatKMLNum(e.MaxX), formatKMLNum(e.MinY),
		formatKMLNum(e.MinX), formatKMLNum(e.MinY),
	)
}

func (e *Envelope) Equal(other any) bool {
	if e == nil {
		return other == nil
	}
	switch o := other.(type) {
	case *Envelope:
		return o != nil && e.Tuple() == o.Tuple()
	case [4]float64:
		return e.Tuple() == o
	}
	return false
}

func (e *Envelope) ExpandToInclude(args ...any) error {
	if len(args) == 1 {
		switch v := args[0].(type) {
		case *Envelope:
			return e.ExpandToInclude(v.MinX, v.MinY, v.MaxX, v.MaxY)
		case [2]float64:
			return e.ExpandToInclude(v[0], v[1])
		case [4]float64:
			return e.ExpandToInclude(v[0], v[1], v[2], v[3])
		case *GEOSGeometry:
			if v != nil && !v.Empty() {
				ext := v.Extent()
				return e.ExpandToInclude(ext[0], ext[1], ext[2], ext[3])
			}
		case *OGRGeometry:
			if v != nil && !v.Empty() {
				ext := v.Extent()
				return e.ExpandToInclude(ext[0], ext[1], ext[2], ext[3])
			}
		default:
			// Struct with X, Y (Point-like)
			if p, ok := args[0].(interface{ XY() (float64, float64) }); ok {
				x, y := p.XY()
				return e.ExpandToInclude(x, y)
			}
		}
	}
	if len(args) == 2 {
		x, err1 := parseEnvelopeNum(args[0])
		y, err2 := parseEnvelopeNum(args[1])
		if err1 != nil || err2 != nil {
			return newGDALException("invalid coordinates for ExpandToInclude")
		}
		if x < e.MinX {
			e.MinX = x
		}
		if x > e.MaxX {
			e.MaxX = x
		}
		if y < e.MinY {
			e.MinY = y
		}
		if y > e.MaxY {
			e.MaxY = y
		}
		return nil
	}
	if len(args) == 4 {
		x1, err1 := parseEnvelopeNum(args[0])
		y1, err2 := parseEnvelopeNum(args[1])
		x2, err3 := parseEnvelopeNum(args[2])
		y2, err4 := parseEnvelopeNum(args[3])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return newGDALException("invalid extent for ExpandToInclude")
		}
		if x1 < e.MinX {
			e.MinX = x1
		}
		if y1 < e.MinY {
			e.MinY = y1
		}
		if x2 > e.MaxX {
			e.MaxX = x2
		}
		if y2 > e.MaxY {
			e.MaxY = y2
		}
		return nil
	}
	return newGDALException("invalid arguments to ExpandToInclude")
}

// --- OGRGeometry ---

// OGRGeometry mirrors django.contrib.gis.gdal.OGRGeometry, supporting 2D/Z/M/ZM,
// curved geometry types (CircularString, CompoundCurve, CurvePolygon, MultiCurve, MultiSurface),
// SpatialReference/CoordTransform, WKT/EWKT/WKB/Hex/GML/GeoJSON, and GEOS interoperability.
type OGRGeometry struct {
	geom      *GEOSGeometry
	srs       *SpatialReference
	curveType string // "", "CircularString", "CompoundCurve", "CurvePolygon", "MultiCurve", "MultiSurface"
	curveKids []*OGRGeometry
	is3D      bool
	isMeas    bool
	rawWKT    string
}

// NewOGRGeometry parses WKT, EWKT, WKB, HEXEWKB, GeoJSON, or GML into an OGRGeometry.
func NewOGRGeometry(input any, srsInput ...any) (*OGRGeometry, error) {
	var srs *SpatialReference
	if len(srsInput) > 0 && srsInput[0] != nil {
		var err error
		srs, err = NewSpatialReference(srsInput[0])
		if err != nil {
			return nil, err
		}
	}
	var out *OGRGeometry
	var err error
	switch v := input.(type) {
	case *OGRGeometry:
		if v == nil {
			return nil, newGDALException("nil OGRGeometry")
		}
		out = v.Clone()
	case *GEOSGeometry:
		if v == nil {
			return nil, newGDALException("nil GEOSGeometry")
		}
		out = v.OGR()
	case []byte:
		if isLikelyASCIIHex(v) {
			out, err = ogrFromHex(string(v))
		} else if len(v) > 0 && (v[0] == 0 || v[0] == 1) {
			out, err = ogrFromWKB(v)
		} else {
			out, err = ogrFromString(string(v))
		}
	case string:
		out, err = ogrFromString(v)
	default:
		return nil, newGDALException(fmt.Sprintf("unsupported OGRGeometry input type %T", input))
	}
	if err != nil {
		return nil, err
	}
	if srs != nil {
		out.SetSRS(srs)
	}
	return out, nil
}

// OGRFromJSON parses a GeoJSON string into OGRGeometry with strict CRS validation.
func OGRFromJSON(jsonStr string) (*OGRGeometry, error) {
	var raw any
	dec := json.NewDecoder(strings.NewReader(jsonStr))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return nil, newGDALException("invalid GeoJSON: " + err.Error())
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("ValueError: GeoJSON geometry must be an object.")
	}
	if crsVal, hasCRS := m["crs"]; hasCRS && crsVal != nil {
		crsMap, ok := crsVal.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("ValueError: malformed CRS object in GeoJSON")
		}
		// Check for null byte in any string inside crs
		if hasNullChar(crsMap) {
			return nil, fmt.Errorf("ValueError: NUL character in GeoJSON CRS")
		}
	}
	if err := validateNoExternalCRS(jsonStr); err != nil {
		return nil, err
	}
	g, err := geoJSONMapToGEOS(m, MaxGeomCollections, 0)
	if err != nil {
		return nil, err
	}
	return g.OGR(), nil
}

func hasNullChar(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.ContainsRune(x, '\x00')
	case map[string]any:
		for k, val := range x {
			if strings.ContainsRune(k, '\x00') || hasNullChar(val) {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if hasNullChar(item) {
				return true
			}
		}
	}
	return false
}

// OGRFromGML parses GML XML into OGRGeometry.
func OGRFromGML(gmlStr string) (*OGRGeometry, error) {
	g, err := FromGML(gmlStr)
	if err != nil {
		return nil, err
	}
	return g.OGR(), nil
}

func ogrFromString(s string) (*OGRGeometry, error) {
	trim := strings.TrimSpace(s)
	if trim == "" {
		return nil, newGDALException("empty OGRGeometry input")
	}
	if trim[0] == '<' {
		return OGRFromGML(trim)
	}
	if trim[0] == '{' || trim[0] == '[' || trim == "null" || trim == "false" || trim == "true" {
		return OGRFromJSON(trim)
	}
	if isLikelyASCIIHex([]byte(trim)) && len(trim) >= 10 {
		return ogrFromHex(trim)
	}
	if strings.HasPrefix(strings.ToUpper(trim), "SRID=") {
		semi := strings.IndexByte(trim, ';')
		if semi < 0 {
			return nil, newGDALException("invalid EWKT")
		}
		sridStr := strings.TrimSpace(trim[5:semi])
		srid, err := strconv.Atoi(sridStr)
		if err != nil {
			return nil, newGDALException("invalid EWKT SRID")
		}
		og, err := ogrFromWKT(strings.TrimSpace(trim[semi+1:]))
		if err != nil {
			return nil, err
		}
		srs, err := NewSpatialReference(srid)
		if err == nil {
			og.SetSRS(srs)
		} else if og.geom != nil {
			og.geom.SetSRID(srid)
		}
		return og, nil
	}
	return ogrFromWKT(trim)
}

func ogrFromHex(h string) (*OGRGeometry, error) {
	b, err := hex.DecodeString(strings.TrimSpace(h))
	if err != nil {
		return nil, newGDALException("invalid hex WKB")
	}
	return ogrFromWKB(b)
}

func ogrFromWKB(b []byte) (*OGRGeometry, error) {
	g, err := parseWKB(b, MaxGeomCollections)
	if err != nil {
		return nil, err
	}
	og := g.OGR()
	og.is3D = g.HasZ()
	og.isMeas = g.HasM()
	return og, nil
}

func ogrFromWKT(wkt string) (*OGRGeometry, error) {
	upper := strings.ToUpper(strings.TrimSpace(wkt))
	// Reject unsupported OGC types (PolyhedralSurface, TIN, Triangle)
	firstWord := strings.Fields(strings.SplitN(upper, "(", 2)[0])
	if len(firstWord) > 0 {
		switch firstWord[0] {
		case "POLYHEDRALSURFACE", "TIN", "TRIANGLE":
			typeName := rawCurveTypeName(strings.TrimSpace(strings.SplitN(wkt, "(", 2)[0]))
			return nil, fmt.Errorf("TypeError: Unsupported geometry type: %s", typeName)
		case "CIRCULARSTRING", "COMPOUNDCURVE", "CURVEPOLYGON", "MULTICURVE", "MULTISURFACE":
			return parseCurvedWKT(wkt)
		}
	}
	g, err := parseWKT(wkt, MaxGeomCollections)
	if err != nil {
		return nil, err
	}
	return &OGRGeometry{
		geom:   g,
		is3D:   g.HasZ(),
		isMeas: g.HasM(),
	}, nil
}

func rawCurveTypeName(header string) string {
	parts := strings.Fields(header)
	var clean []string
	for _, p := range parts {
		if strings.EqualFold(p, "EMPTY") {
			continue
		}
		clean = append(clean, p)
	}
	s := strings.Join(clean, "")
	// Normalize case for error message: PolyhedralSurfaceZ, TIN, TriangleZM
	u := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(u, "POLYHEDRALSURFACE"):
		return "PolyhedralSurface" + strings.TrimPrefix(u, "POLYHEDRALSURFACE")
	case strings.HasPrefix(u, "TIN"):
		return "TIN" + strings.TrimPrefix(u, "TIN")
	case strings.HasPrefix(u, "TRIANGLE"):
		return "Triangle" + strings.TrimPrefix(u, "TRIANGLE")
	}
	return s
}

func parseCurvedWKT(wkt string) (*OGRGeometry, error) {
	trim := strings.TrimSpace(wkt)
	upper := strings.ToUpper(trim)
	var cType string
	switch {
	case strings.HasPrefix(upper, "CIRCULARSTRING"):
		cType = "CircularString"
	case strings.HasPrefix(upper, "COMPOUNDCURVE"):
		cType = "CompoundCurve"
	case strings.HasPrefix(upper, "CURVEPOLYGON"):
		cType = "CurvePolygon"
	case strings.HasPrefix(upper, "MULTICURVE"):
		cType = "MultiCurve"
	case strings.HasPrefix(upper, "MULTISURFACE"):
		cType = "MultiSurface"
	}
	rest := strings.TrimSpace(trim[len(cType):])
	hasZ, hasM := false, false
	upperRest := strings.ToUpper(rest)
	switch {
	case strings.HasPrefix(upperRest, "ZM"):
		hasZ, hasM = true, true
		rest = strings.TrimSpace(rest[2:])
	case strings.HasPrefix(upperRest, "Z"):
		hasZ = true
		rest = strings.TrimSpace(rest[1:])
	case strings.HasPrefix(upperRest, "M"):
		hasM = true
		rest = strings.TrimSpace(rest[1:])
	}
	og := &OGRGeometry{
		curveType: cType,
		is3D:      hasZ,
		isMeas:    hasM,
		rawWKT:    trim,
	}
	if strings.EqualFold(strings.TrimSpace(rest), "EMPTY") {
		if cType == "CircularString" {
			cs := NewCoordSeq(nil, hasZ)
			cs.hasM = hasM
			og.geom = &GEOSGeometry{typeID: GeomTypeLineString, coords: cs}
		} else {
			og.geom = &GEOSGeometry{typeID: GeomTypeGeometryCollection}
		}
		return og, nil
	}
	if cType == "CircularString" && strings.HasPrefix(rest, "(") {
		p := &wktParser{s: rest}
		cs, err := p.readCoordList(hasZ, hasM)
		if err == nil {
			seq := NewCoordSeq(cs, hasZ)
			seq.hasM = hasM
			og.geom = &GEOSGeometry{typeID: GeomTypeLineString, coords: seq}
		}
	} else if cType == "CurvePolygon" && strings.HasPrefix(rest, "(") {
		inner := strings.TrimSpace(rest[1 : len(rest)-1])
		if strings.HasPrefix(strings.ToUpper(inner), "CIRCULARSTRING") {
			// Split top-level comma between rings
			parts := splitTopLevelCSV(inner)
			if len(parts) > 0 {
				sh, err := parseCurvedWKT(parts[0])
				if err == nil {
					og.curveKids = append(og.curveKids, sh)
				}
			}
		}
	}
	return og, nil
}

func splitTopLevelCSV(s string) []string {
	depth := 0
	start := 0
	var out []string
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		out = append(out, tail)
	}
	return out
}

// --- OGRGeometry Methods & Properties ---

func (g *OGRGeometry) Clone() *OGRGeometry {
	if g == nil {
		return nil
	}
	cp := &OGRGeometry{
		geom:      g.geom.Clone(),
		srs:       g.srs.Clone(),
		curveType: g.curveType,
		is3D:      g.is3D,
		isMeas:    g.isMeas,
		rawWKT:    g.rawWKT,
	}
	for _, k := range g.curveKids {
		cp.curveKids = append(cp.curveKids, k.Clone())
	}
	return cp
}

func (g *OGRGeometry) HasCurve() bool {
	return g != nil && g.curveType != ""
}

func (g *OGRGeometry) GeomType() OGRGeomType {
	if g == nil {
		return OGRGeomType{Num: 100, Name: "None"}
	}
	var base int
	if g.curveType != "" {
		switch g.curveType {
		case "CircularString":
			base = 8
		case "CompoundCurve":
			base = 9
		case "CurvePolygon":
			base = 10
		case "MultiCurve":
			base = 11
		case "MultiSurface":
			base = 12
		}
	} else if g.geom != nil {
		switch g.geom.typeID {
		case GeomTypePoint:
			base = 1
		case GeomTypeLineString:
			base = 2
		case GeomTypeLinearRing:
			base = 2 // OGR WKT LINEARRING reports geom_type.num == 2 in OGRGeometry tests!
		case GeomTypePolygon:
			base = 3
		case GeomTypeMultiPoint:
			base = 4
		case GeomTypeMultiLineString:
			base = 5
		case GeomTypeMultiPolygon:
			base = 6
		case GeomTypeGeometryCollection:
			base = 7
		}
	}
	var code int
	switch {
	case g.is3D && g.isMeas:
		code = 3000 + base
	case g.isMeas:
		code = 2000 + base
	case g.is3D:
		if base >= 1 && base <= 7 {
			code = WKB25Bit + base
		} else {
			code = 1000 + base
		}
	default:
		code = base
	}
	gt, _ := NewOGRGeomType(code)
	return gt
}

func (g *OGRGeometry) GeomName() string {
	if g == nil {
		return "NONE"
	}
	if g.curveType != "" {
		return strings.ToUpper(g.curveType)
	}
	if g.geom == nil {
		return "NONE"
	}
	return strings.ToUpper(g.geom.GeomType())
}

func (g *OGRGeometry) Is3D() bool       { return g != nil && g.is3D }
func (g *OGRGeometry) IsMeasured() bool { return g != nil && g.isMeas }

func (g *OGRGeometry) CoordDim() int {
	d := 2
	if g.is3D {
		d++
	}
	if g.isMeas {
		d++
	}
	return d
}

func (g *OGRGeometry) Set3D(val bool) {
	if g == nil {
		return
	}
	g.is3D = val
	if g.geom != nil {
		setZRecursive(g.geom, val)
	}
}

func setZRecursive(g *GEOSGeometry, val bool) {
	if g == nil {
		return
	}
	if g.coords != nil {
		g.coords.hasZ = val
		for i := range g.coords.coords {
			g.coords.coords[i].HasZ = val
			if !val {
				g.coords.coords[i].Z = 0
			}
		}
	}
	for _, r := range g.rings {
		setZRecursive(r, val)
	}
	for _, ch := range g.geoms {
		setZRecursive(ch, val)
	}
}

func (g *OGRGeometry) SetMeasured(val bool) {
	if g == nil {
		return
	}
	g.isMeas = val
	if g.geom != nil {
		setMRecursive(g.geom, val)
	}
}

func setMRecursive(g *GEOSGeometry, val bool) {
	if g == nil {
		return
	}
	if g.coords != nil {
		g.coords.hasM = val
		for i := range g.coords.coords {
			g.coords.coords[i].HasM = val
			if !val {
				g.coords.coords[i].M = 0
			}
		}
	}
	for _, r := range g.rings {
		setMRecursive(r, val)
	}
	for _, ch := range g.geoms {
		setMRecursive(ch, val)
	}
}

func (g *OGRGeometry) SRS() *SpatialReference {
	if g == nil {
		return nil
	}
	return g.srs
}

func (g *OGRGeometry) SetSRS(srs *SpatialReference) {
	if g == nil {
		return
	}
	g.srs = srs
	if g.geom != nil {
		if srs == nil {
			g.geom.ClearSRID()
		} else if id, ok := srs.SRID(); ok {
			g.geom.SetSRID(id)
		}
	}
}

func (g *OGRGeometry) SRID() (int, bool) {
	if g == nil {
		return 0, false
	}
	if g.srs != nil {
		return g.srs.SRID()
	}
	if g.geom != nil && g.geom.HasSRID() {
		return g.geom.SRID(), true
	}
	return 0, false
}

func (g *OGRGeometry) SetSRID(srid int) error {
	srs, err := NewSpatialReference(srid)
	if err != nil {
		if g.geom != nil {
			g.geom.SetSRID(srid)
		}
		return err
	}
	g.SetSRS(srs)
	return nil
}

func (g *OGRGeometry) Empty() bool {
	if g == nil || g.geom == nil {
		return true
	}
	return g.geom.Empty()
}

func (g *OGRGeometry) Shell() *OGRGeometry {
	if g == nil {
		return nil
	}
	if g.curveType == "CurvePolygon" && len(g.curveKids) > 0 {
		return g.curveKids[0]
	}
	if g.geom != nil && g.geom.typeID == GeomTypePolygon && len(g.geom.rings) > 0 {
		return g.geom.rings[0].OGR()
	}
	return nil
}

// GEOS converts OGRGeometry to GEOSGeometry (dropping M, rejecting curved geometries).
func (g *OGRGeometry) GEOS() *GEOSGeometry {
	geosG, _ := g.ToGEOS()
	return geosG
}

// ToGEOS converts OGRGeometry to GEOSGeometry, returning an error for curved geometries.
func (g *OGRGeometry) ToGEOS() (*GEOSGeometry, error) {
	if g == nil {
		return nil, newGEOSException("nil OGRGeometry")
	}
	if g.curveType != "" {
		return nil, newGEOSException(fmt.Sprintf("GEOS does not support %s.", g.curveType))
	}
	cp := g.geom.Clone()
	setMRecursive(cp, false)
	if id, ok := g.SRID(); ok {
		cp.SetSRID(id)
	}
	return cp, nil
}

// WKT formats OGRGeometry in GDAL/OGR WKT style (compact commas, Z/M/ZM tags).
func (g *OGRGeometry) WKT() string {
	if g == nil {
		return ""
	}
	if g.curveType != "" && g.rawWKT != "" {
		return g.rawWKT
	}
	if g.geom == nil {
		return ""
	}
	return formatOGRWKT(g.geom, g.is3D, g.isMeas)
}

func formatOGRNum(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func formatOGRCoord(c Coord, hasZ, hasM bool) string {
	s := formatOGRNum(c.X) + " " + formatOGRNum(c.Y)
	if hasZ {
		s += " " + formatOGRNum(c.Z)
	}
	if hasM {
		s += " " + formatOGRNum(c.M)
	}
	return s
}

func formatOGRCoordList(cs *CoordSeq, hasZ, hasM bool) string {
	parts := make([]string, cs.Len())
	for i, c := range cs.coords {
		parts[i] = formatOGRCoord(c, hasZ, hasM)
	}
	return strings.Join(parts, ",")
}

func formatOGRWKT(g *GEOSGeometry, hasZ, hasM bool) string {
	dimSuffix := ""
	if !hasZ && hasM {
		dimSuffix = " M"
	} else if hasZ && hasM {
		dimSuffix = " ZM"
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			return "POINT" + dimSuffix + " EMPTY"
		}
		return "POINT" + dimSuffix + " (" + formatOGRCoord(g.coords.coords[0], hasZ, hasM) + ")"
	case GeomTypeLineString:
		if g.Empty() {
			return "LINESTRING" + dimSuffix + " EMPTY"
		}
		return "LINESTRING" + dimSuffix + " (" + formatOGRCoordList(g.coords, hasZ, hasM) + ")"
	case GeomTypeLinearRing:
		if g.Empty() {
			return "LINEARRING" + dimSuffix + " EMPTY"
		}
		return "LINEARRING" + dimSuffix + " (" + formatOGRCoordList(g.coords, hasZ, hasM) + ")"
	case GeomTypePolygon:
		if g.Empty() {
			return "POLYGON" + dimSuffix + " EMPTY"
		}
		rings := make([]string, len(g.rings))
		for i, r := range g.rings {
			rings[i] = "(" + formatOGRCoordList(r.coords, hasZ, hasM) + ")"
		}
		return "POLYGON" + dimSuffix + " (" + strings.Join(rings, ",") + ")"
	case GeomTypeMultiPoint:
		if len(g.geoms) == 0 {
			return "MULTIPOINT" + dimSuffix + " EMPTY"
		}
		pts := make([]string, len(g.geoms))
		for i, p := range g.geoms {
			pts[i] = formatOGRCoord(p.coords.coords[0], hasZ, hasM)
		}
		return "MULTIPOINT" + dimSuffix + " (" + strings.Join(pts, ",") + ")"
	case GeomTypeMultiLineString:
		if len(g.geoms) == 0 {
			return "MULTILINESTRING" + dimSuffix + " EMPTY"
		}
		lines := make([]string, len(g.geoms))
		for i, l := range g.geoms {
			lines[i] = "(" + formatOGRCoordList(l.coords, hasZ, hasM) + ")"
		}
		return "MULTILINESTRING" + dimSuffix + " (" + strings.Join(lines, ",") + ")"
	case GeomTypeMultiPolygon:
		if len(g.geoms) == 0 {
			return "MULTIPOLYGON" + dimSuffix + " EMPTY"
		}
		polys := make([]string, len(g.geoms))
		for i, p := range g.geoms {
			rings := make([]string, len(p.rings))
			for j, r := range p.rings {
				rings[j] = "(" + formatOGRCoordList(r.coords, hasZ, hasM) + ")"
			}
			polys[i] = "(" + strings.Join(rings, ",") + ")"
		}
		return "MULTIPOLYGON" + dimSuffix + " (" + strings.Join(polys, ",") + ")"
	case GeomTypeGeometryCollection:
		if len(g.geoms) == 0 {
			return "GEOMETRYCOLLECTION" + dimSuffix + " EMPTY"
		}
		chs := make([]string, len(g.geoms))
		for i, c := range g.geoms {
			chs[i] = formatOGRWKT(c, hasZ, hasM)
		}
		return "GEOMETRYCOLLECTION" + dimSuffix + " (" + strings.Join(chs, ",") + ")"
	}
	return ""
}

func (g *OGRGeometry) EWKT() string {
	wkt := g.WKT()
	if id, ok := g.SRID(); ok && id != 0 {
		return fmt.Sprintf("SRID=%d;%s", id, wkt)
	}
	return wkt
}

// WKB encodes OGRGeometry in ISO WKB (supporting 2D, Z=0x80000000, M=2000+, ZM=3000+).
func (g *OGRGeometry) WKB() []byte {
	if g == nil || g.geom == nil {
		return nil
	}
	if !g.isMeas {
		w := NewWKBWriter()
		if g.is3D {
			w.OutDim = 3
		} else {
			w.OutDim = 2
		}
		return w.Write(g.geom)
	}
	// Write ISO WKB for M / ZM
	var buf bytes.Buffer
	writeISOWKB(&buf, g.geom, g.is3D, g.isMeas)
	return buf.Bytes()
}

func writeISOWKB(buf *bytes.Buffer, g *GEOSGeometry, hasZ, hasM bool) {
	buf.WriteByte(1) // LittleEndian
	var base uint32
	switch g.typeID {
	case GeomTypePoint:
		base = 1
	case GeomTypeLineString, GeomTypeLinearRing:
		base = 2
	case GeomTypePolygon:
		base = 3
	case GeomTypeMultiPoint:
		base = 4
	case GeomTypeMultiLineString:
		base = 5
	case GeomTypeMultiPolygon:
		base = 6
	case GeomTypeGeometryCollection:
		base = 7
	}
	if hasZ && hasM {
		base += 3000
	} else if hasM {
		base += 2000
	} else if hasZ {
		base |= 0x80000000
	}
	_ = binary.Write(buf, binary.LittleEndian, base)
	writeC := func(c Coord) {
		_ = binary.Write(buf, binary.LittleEndian, c.X)
		_ = binary.Write(buf, binary.LittleEndian, c.Y)
		if hasZ {
			_ = binary.Write(buf, binary.LittleEndian, c.Z)
		}
		if hasM {
			_ = binary.Write(buf, binary.LittleEndian, c.M)
		}
	}
	switch g.typeID {
	case GeomTypePoint:
		writeC(g.coords.coords[0])
	case GeomTypeLineString, GeomTypeLinearRing:
		_ = binary.Write(buf, binary.LittleEndian, uint32(g.coords.Len()))
		for _, c := range g.coords.coords {
			writeC(c)
		}
	case GeomTypePolygon:
		_ = binary.Write(buf, binary.LittleEndian, uint32(len(g.rings)))
		for _, r := range g.rings {
			_ = binary.Write(buf, binary.LittleEndian, uint32(r.coords.Len()))
			for _, c := range r.coords.coords {
				writeC(c)
			}
		}
	default:
		_ = binary.Write(buf, binary.LittleEndian, uint32(len(g.geoms)))
		for _, ch := range g.geoms {
			writeISOWKB(buf, ch, hasZ, hasM)
		}
	}
}

func (g *OGRGeometry) Hex() []byte {
	return []byte(strings.ToUpper(hex.EncodeToString(g.WKB())))
}

func (g *OGRGeometry) GML() string {
	if g == nil || g.geom == nil {
		return ""
	}
	return g.geom.GML(2)
}

func (g *OGRGeometry) KML() string {
	if g == nil || g.geom == nil {
		return ""
	}
	return g.geom.KML()
}

func (g *OGRGeometry) JSON() string {
	if g == nil || g.geom == nil {
		return "null"
	}
	return g.geom.GeoJSON()
}

func (g *OGRGeometry) GeoJSON() string { return g.JSON() }

func (g *OGRGeometry) Extent() [4]float64 {
	if g == nil || g.geom == nil {
		return [4]float64{0, 0, 0, 0}
	}
	return g.geom.Extent()
}

func (g *OGRGeometry) Envelope() *Envelope {
	ext := g.Extent()
	e, _ := NewEnvelope(ext)
	return e
}

func (g *OGRGeometry) Centroid() *OGRGeometry {
	if g == nil || g.geom == nil {
		return MustPoint().OGR()
	}
	c := g.geom.Centroid()
	setZRecursive(c, false)
	out := c.OGR()
	if g.srs != nil {
		out.SetSRS(g.srs.Clone())
	}
	return out
}

func (g *OGRGeometry) Area() float64 {
	if g == nil || g.geom == nil {
		return 0
	}
	return g.geom.Area()
}

func (g *OGRGeometry) Transform(target any, clone bool) (*OGRGeometry, error) {
	if g == nil {
		return nil, newGDALException("nil OGRGeometry")
	}
	if g.srs == nil {
		return nil, newGDALException("Calling transform() with no SRS set")
	}
	var ct *CoordTransform
	var dstSRS *SpatialReference
	switch t := target.(type) {
	case *CoordTransform:
		ct = t
		dstSRS = t.Target
	case *SpatialReference:
		var err error
		ct, err = NewCoordTransform(g.srs, t)
		if err != nil {
			return nil, err
		}
		dstSRS = t
	case int:
		var err error
		dstSRS, err = NewSpatialReference(t)
		if err != nil {
			return nil, err
		}
		ct, err = NewCoordTransform(g.srs, dstSRS)
		if err != nil {
			return nil, err
		}
	case string:
		var err error
		dstSRS, err = NewSpatialReference(t)
		if err != nil {
			return nil, err
		}
		ct, err = NewCoordTransform(g.srs, dstSRS)
		if err != nil {
			return nil, err
		}
	default:
		return nil, newGDALException(fmt.Sprintf("unsupported transform target %T", target))
	}
	out := g
	if clone {
		out = g.Clone()
	}
	if out.geom != nil && !out.geom.Empty() {
		err := out.geom.transformCoords(func(c Coord) (Coord, error) {
			nx, ny, nz, err := ct.TransformPoint(c.X, c.Y, c.Z)
			if err != nil {
				return Coord{}, err
			}
			return Coord{X: nx, Y: ny, Z: nz, M: c.M, HasZ: c.HasZ, HasM: c.HasM}, nil
		})
		if err != nil {
			return nil, err
		}
	}
	out.SetSRS(dstSRS.Clone())
	return out, nil
}

// GetLinearGeometry converts CircularString / CurvePolygon to linear approximation.
func (g *OGRGeometry) GetLinearGeometry() *OGRGeometry {
	if g == nil || !g.HasCurve() {
		return g.Clone()
	}
	if g.curveType == "CircularString" && g.geom != nil && g.geom.coords.Len() >= 3 {
		cs := g.geom.coords.coords
		var pts []Coord
		for i := 0; i+2 < len(cs); i += 2 {
			arc := interpolateCircularArc(cs[i], cs[i+1], cs[i+2], 48)
			if i > 0 && len(arc) > 0 {
				arc = arc[1:]
			}
			pts = append(pts, arc...)
		}
		ls, _ := NewLineString(pts)
		return ls.OGR()
	}
	if g.curveType == "CurvePolygon" && len(g.curveKids) > 0 {
		var rings []*GEOSGeometry
		for _, kid := range g.curveKids {
			lin := kid.GetLinearGeometry()
			if lin != nil && lin.geom != nil && lin.geom.coords != nil {
				lr, err := NewLinearRing(lin.geom.coords.Coords())
				if err == nil {
					rings = append(rings, lr)
				}
			}
		}
		if len(rings) > 0 {
			poly, err := NewPolygon(rings...)
			if err == nil {
				out := poly.OGR()
				out.SetSRS(g.srs)
				return out
			}
		}
	}
	return g.Clone()
}

func interpolateCircularArc(p1, p2, p3 Coord, steps int) []Coord {
	d := 2 * (p1.X*(p2.Y-p3.Y) + p2.X*(p3.Y-p1.Y) + p3.X*(p1.Y-p2.Y))
	if math.Abs(d) < 1e-12 {
		return []Coord{p1, p2, p3}
	}
	ux := ((p1.X*p1.X+p1.Y*p1.Y)*(p2.Y-p3.Y) + (p2.X*p2.X+p2.Y*p2.Y)*(p3.Y-p1.Y) + (p3.X*p3.X+p3.Y*p3.Y)*(p1.Y-p2.Y)) / d
	uy := ((p1.X*p1.X+p1.Y*p1.Y)*(p3.X-p2.X) + (p2.X*p2.X+p2.Y*p2.Y)*(p1.X-p3.X) + (p3.X*p3.X+p3.Y*p3.Y)*(p2.X-p1.X)) / d
	r := math.Hypot(p1.X-ux, p1.Y-uy)
	a1 := math.Atan2(p1.Y-uy, p1.X-ux)
	a2 := math.Atan2(p2.Y-uy, p2.X-ux)
	a3 := math.Atan2(p3.Y-uy, p3.X-ux)
	// Determine sweep direction via a2
	ccw := (a2-a1 > 0 && a2-a1 < math.Pi) || (a2-a1 < -math.Pi)
	sweep := a3 - a1
	if ccw {
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
	} else {
		for sweep >= 0 {
			sweep -= 2 * math.Pi
		}
	}
	out := make([]Coord, steps+1)
	for i := 0; i <= steps; i++ {
		ang := a1 + sweep*float64(i)/float64(steps)
		out[i] = Coord{X: ux + r*math.Cos(ang), Y: uy + r*math.Sin(ang)}
	}
	return out
}

// GetCurveGeometry fits circular arcs to a dense LineString if possible.
func (g *OGRGeometry) GetCurveGeometry() *OGRGeometry {
	if g == nil || g.geom == nil || g.geom.typeID != GeomTypeLineString || g.geom.coords.Len() < 5 {
		return g.Clone()
	}
	cs := g.geom.coords.coords
	p1, p2, p3 := cs[0], cs[len(cs)/2], cs[len(cs)-1]
	d := 2 * (p1.X*(p2.Y-p3.Y) + p2.X*(p3.Y-p1.Y) + p3.X*(p1.Y-p2.Y))
	if math.Abs(d) < 1e-12 {
		return g.Clone()
	}
	ux := ((p1.X*p1.X+p1.Y*p1.Y)*(p2.Y-p3.Y) + (p2.X*p2.X+p2.Y*p2.Y)*(p3.Y-p1.Y) + (p3.X*p3.X+p3.Y*p3.Y)*(p1.Y-p2.Y)) / d
	uy := ((p1.X*p1.X+p1.Y*p1.Y)*(p3.X-p2.X) + (p2.X*p2.X+p2.Y*p2.Y)*(p1.X-p3.X) + (p3.X*p3.X+p3.Y*p3.Y)*(p2.X-p1.X)) / d
	r := math.Hypot(p1.X-ux, p1.Y-uy)
	for _, c := range cs {
		if math.Abs(math.Hypot(c.X-ux, c.Y-uy)-r) > 1e-4 {
			return g.Clone()
		}
	}
	wkt := fmt.Sprintf("CIRCULARSTRING (%s,%s,%s)",
		formatOGRCoord(p1, false, false),
		formatOGRCoord(p2, false, false),
		formatOGRCoord(p3, false, false),
	)
	out, _ := parseCurvedWKT(wkt)
	return out
}

// Predicates & binary ops delegating to GEOSGeometry.
func (g *OGRGeometry) Equal(o *OGRGeometry) bool {
	if g == nil || o == nil {
		return g == nil && o == nil
	}
	return g.geom.Equal(o.geom)
}
func (g *OGRGeometry) Equals(o *OGRGeometry) bool     { return g.geom.Equals(o.geom) }
func (g *OGRGeometry) Contains(o *OGRGeometry) bool   { return g.geom.Contains(o.geom) }
func (g *OGRGeometry) Crosses(o *OGRGeometry) bool    { return g.geom.Crosses(o.geom) }
func (g *OGRGeometry) Disjoint(o *OGRGeometry) bool   { return g.geom.Disjoint(o.geom) }
func (g *OGRGeometry) Intersects(o *OGRGeometry) bool { return g.geom.Intersects(o.geom) }
func (g *OGRGeometry) Overlaps(o *OGRGeometry) bool   { return g.geom.Overlaps(o.geom) }
func (g *OGRGeometry) Touches(o *OGRGeometry) bool    { return g.geom.Touches(o.geom) }
func (g *OGRGeometry) Within(o *OGRGeometry) bool     { return g.geom.Within(o.geom) }

func (g *OGRGeometry) Union(o *OGRGeometry) *OGRGeometry         { return g.geom.Union(o.geom).OGR() }
func (g *OGRGeometry) Intersection(o *OGRGeometry) *OGRGeometry  { return g.geom.Intersection(o.geom).OGR() }
func (g *OGRGeometry) Difference(o *OGRGeometry) *OGRGeometry    { return g.geom.Difference(o.geom).OGR() }
func (g *OGRGeometry) SymDifference(o *OGRGeometry) *OGRGeometry { return g.geom.SymDifference(o.geom).OGR() }
