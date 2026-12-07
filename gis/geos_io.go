package gis

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// --- WKTReader / WKTWriter ---

// WKTReader parses WKT strings into GEOSGeometry.
type WKTReader struct {
	MaxGeomCollections int
}

// NewWKTReader constructs a WKTReader with default collection limit.
func NewWKTReader() *WKTReader {
	return &WKTReader{MaxGeomCollections: MaxGeomCollections}
}

// Read parses WKT string/bytes into a GEOSGeometry.
func (r *WKTReader) Read(input any) (*GEOSGeometry, error) {
	var s string
	switch v := input.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return nil, fmt.Errorf("TypeError: WKTReader.read() expects string or bytes, got %T", input)
	}
	limit := MaxGeomCollections
	if r != nil && r.MaxGeomCollections > 0 {
		limit = r.MaxGeomCollections
	}
	return parseWKT(s, limit)
}

// WKTWriter serializes GEOSGeometry to WKT.
type WKTWriter struct {
	OutDim       int
	Trim         bool
	Precision    int
	HasPrecision bool
}

// NewWKTWriter constructs a WKTWriter matching GEOS defaults (trim=false, full precision).
func NewWKTWriter() *WKTWriter {
	return &WKTWriter{}
}

// Write serializes g as WKT bytes.
func (w *WKTWriter) Write(g *GEOSGeometry) []byte {
	if g == nil {
		return nil
	}
	return []byte(w.writeGeom(g))
}

func (w *WKTWriter) formatNum(v float64) string {
	if w.HasPrecision {
		if w.Trim {
			s := strconv.FormatFloat(v, 'f', w.Precision, 64)
			if strings.Contains(s, ".") {
				s = strings.TrimRight(s, "0")
				s = strings.TrimRight(s, ".")
			}
			if s == "-0" {
				s = "0"
			}
			return s
		}
		return strconv.FormatFloat(v, 'f', w.Precision, 64)
	}
	if w.Trim {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return fmt.Sprintf("%.16f", v)
}

func (w *WKTWriter) formatCoord(c Coord, hasZ bool) string {
	if hasZ {
		return w.formatNum(c.X) + " " + w.formatNum(c.Y) + " " + w.formatNum(c.Z)
	}
	return w.formatNum(c.X) + " " + w.formatNum(c.Y)
}

func (w *WKTWriter) writeGeom(g *GEOSGeometry) string {
	hasZ := g.HasZ()
	if w.OutDim == 2 {
		hasZ = false
	} else if w.OutDim == 3 {
		hasZ = true
	}
	zPrefix := ""
	if hasZ {
		zPrefix = " Z"
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			return "POINT" + zPrefix + " EMPTY"
		}
		return "POINT" + zPrefix + " (" + w.formatCoord(g.coords.coords[0], hasZ) + ")"
	case GeomTypeLineString:
		if g.Empty() {
			return "LINESTRING" + zPrefix + " EMPTY"
		}
		return "LINESTRING" + zPrefix + " (" + w.formatCoordList(g.coords, hasZ) + ")"
	case GeomTypeLinearRing:
		if g.Empty() {
			return "LINEARRING" + zPrefix + " EMPTY"
		}
		return "LINEARRING" + zPrefix + " (" + w.formatCoordList(g.coords, hasZ) + ")"
	case GeomTypePolygon:
		if g.Empty() {
			return "POLYGON" + zPrefix + " EMPTY"
		}
		parts := make([]string, len(g.rings))
		for i, r := range g.rings {
			parts[i] = "(" + w.formatCoordList(r.coords, hasZ) + ")"
		}
		return "POLYGON" + zPrefix + " (" + strings.Join(parts, ", ") + ")"
	case GeomTypeMultiPoint:
		if len(g.geoms) == 0 {
			return "MULTIPOINT" + zPrefix + " EMPTY"
		}
		parts := make([]string, len(g.geoms))
		for i, p := range g.geoms {
			if p.Empty() {
				parts[i] = "EMPTY"
			} else {
				parts[i] = "(" + w.formatCoord(p.coords.coords[0], hasZ) + ")"
			}
		}
		return "MULTIPOINT" + zPrefix + " (" + strings.Join(parts, ", ") + ")"
	case GeomTypeMultiLineString:
		if len(g.geoms) == 0 {
			return "MULTILINESTRING" + zPrefix + " EMPTY"
		}
		parts := make([]string, len(g.geoms))
		for i, l := range g.geoms {
			parts[i] = "(" + w.formatCoordList(l.coords, hasZ) + ")"
		}
		return "MULTILINESTRING" + zPrefix + " (" + strings.Join(parts, ", ") + ")"
	case GeomTypeMultiPolygon:
		if len(g.geoms) == 0 {
			return "MULTIPOLYGON" + zPrefix + " EMPTY"
		}
		parts := make([]string, len(g.geoms))
		for i, p := range g.geoms {
			rings := make([]string, len(p.rings))
			for j, r := range p.rings {
				rings[j] = "(" + w.formatCoordList(r.coords, hasZ) + ")"
			}
			parts[i] = "(" + strings.Join(rings, ", ") + ")"
		}
		return "MULTIPOLYGON" + zPrefix + " (" + strings.Join(parts, ", ") + ")"
	case GeomTypeGeometryCollection:
		if len(g.geoms) == 0 {
			return "GEOMETRYCOLLECTION" + zPrefix + " EMPTY"
		}
		parts := make([]string, len(g.geoms))
		for i, ch := range g.geoms {
			parts[i] = w.writeGeom(ch)
		}
		return "GEOMETRYCOLLECTION" + zPrefix + " (" + strings.Join(parts, ", ") + ")"
	}
	return ""
}

func (w *WKTWriter) formatCoordList(cs *CoordSeq, hasZ bool) string {
	if cs == nil || cs.Len() == 0 {
		return ""
	}
	parts := make([]string, cs.Len())
	for i, c := range cs.coords {
		parts[i] = w.formatCoord(c, hasZ)
	}
	return strings.Join(parts, ", ")
}

// WKT returns trimmed WKT for g.
func (g *GEOSGeometry) WKT() string {
	if g == nil {
		return ""
	}
	w := &WKTWriter{Trim: true}
	return string(w.Write(g))
}

// EWKT returns SRID=<srid>;<WKT> if SRID is set, otherwise WKT.
func (g *GEOSGeometry) EWKT() string {
	if g == nil {
		return ""
	}
	wkt := g.WKT()
	if g.hasSRID {
		return fmt.Sprintf("SRID=%d;%s", g.srid, wkt)
	}
	return wkt
}

// FromEWKT parses EWKT or WKT.
func FromEWKT(ewkt string, maxGC ...int) (*GEOSGeometry, error) {
	limit := MaxGeomCollections
	if len(maxGC) > 0 {
		limit = maxGC[0]
	}
	trim := strings.TrimSpace(ewkt)
	if trim == "" {
		return nil, fmt.Errorf("ValueError: Expected WKT but got an empty string.")
	}
	if semi := strings.IndexByte(trim, ';'); semi >= 0 {
		prefix := strings.TrimSpace(trim[:semi])
		body := strings.TrimSpace(trim[semi+1:])
		if !strings.HasPrefix(strings.ToUpper(prefix), "SRID=") {
			return nil, fmt.Errorf("ValueError: EWKT has invalid SRID part.")
		}
		sridStr := strings.TrimSpace(prefix[5:])
		srid, err := strconv.Atoi(sridStr)
		if err != nil {
			return nil, fmt.Errorf("ValueError: EWKT has invalid SRID part.")
		}
		if body == "" {
			return nil, fmt.Errorf("ValueError: Expected WKT but got an empty string.")
		}
		g, err := parseWKT(body, limit)
		if err != nil {
			return nil, err
		}
		g.SetSRID(srid)
		return g, nil
	}
	return parseWKT(trim, limit)
}

// --- WKT Parser ---

type wktParser struct {
	s       string
	pos     int
	gcCount int
	maxGC   int
}

func parseWKT(s string, maxGC int) (*GEOSGeometry, error) {
	if maxGC >= 0 {
		count := strings.Count(strings.ToUpper(s), "GEOMETRYCOLLECTION")
		if count > maxGC {
			return nil, fmt.Errorf("ValueError: WKT contains too many possible GeometryCollections.")
		}
	}
	p := &wktParser{s: strings.TrimSpace(s), maxGC: maxGC}
	if p.s == "" {
		return nil, fmt.Errorf("ValueError: Expected WKT but got an empty string.")
	}
	g, err := p.parseGeom()
	if err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos != len(p.s) {
		return nil, newGEOSException("unexpected trailing characters in WKT")
	}
	return g, nil
}

func (p *wktParser) skipWS() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r') {
		p.pos++
	}
}

func (p *wktParser) readWord() string {
	p.skipWS()
	start := p.pos
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			p.pos++
			continue
		}
		break
	}
	return strings.ToUpper(p.s[start:p.pos])
}

func (p *wktParser) readDimAndEmpty() (hasZ, hasM, isEmpty bool) {
	p.skipWS()
	// optional Z, M, ZM
	save := p.pos
	w := p.readWord()
	switch w {
	case "Z":
		hasZ = true
	case "M":
		hasM = true
	case "ZM":
		hasZ, hasM = true, true
	case "EMPTY":
		return false, false, true
	default:
		p.pos = save
	}
	p.skipWS()
	save2 := p.pos
	if p.readWord() == "EMPTY" {
		return hasZ, hasM, true
	}
	p.pos = save2
	return hasZ, hasM, false
}

func (p *wktParser) expect(ch byte) error {
	p.skipWS()
	if p.pos >= len(p.s) || p.s[p.pos] != ch {
		return newGEOSException(fmt.Sprintf("expected %q in WKT at pos %d", ch, p.pos))
	}
	p.pos++
	return nil
}

func (p *wktParser) readFloat() (float64, error) {
	p.skipWS()
	start := p.pos
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if (c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-' || c == 'e' || c == 'E' {
			p.pos++
			continue
		}
		break
	}
	tok := p.s[start:p.pos]
	if tok == "" {
		// Check for NaN/Inf
		save := p.pos
		w := p.readWord()
		if w == "NAN" {
			return math.NaN(), nil
		}
		if w == "INF" || w == "INFINITY" {
			return math.Inf(1), nil
		}
		p.pos = save
		return 0, newGEOSException(fmt.Sprintf("expected number in WKT at pos %d", start))
	}
	f, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, newGEOSException(fmt.Sprintf("invalid number %q in WKT", tok))
	}
	return f, nil
}

func (p *wktParser) readCoord(hasZ, hasM bool) (Coord, error) {
	x, err := p.readFloat()
	if err != nil {
		return Coord{}, err
	}
	y, err := p.readFloat()
	if err != nil {
		return Coord{}, err
	}
	c := Coord{X: x, Y: y}
	p.skipWS()
	// Check if there is a 3rd or 4th number before ',' or ')'
	if p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != ')' {
		v3, err := p.readFloat()
		if err != nil {
			return Coord{}, err
		}
		if hasM && !hasZ {
			c.M = v3
			c.HasM = true
		} else {
			c.Z = v3
			c.HasZ = true
		}
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != ')' {
			v4, err := p.readFloat()
			if err != nil {
				return Coord{}, err
			}
			c.M = v4
			c.HasM = true
		}
	}
	if hasZ {
		c.HasZ = true
	}
	if hasM {
		c.HasM = true
	}
	return c, nil
}

func (p *wktParser) readCoordList(hasZ, hasM bool) ([]Coord, error) {
	if err := p.expect('('); err != nil {
		return nil, err
	}
	var coords []Coord
	for {
		c, err := p.readCoord(hasZ, hasM)
		if err != nil {
			return nil, err
		}
		coords = append(coords, c)
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] == ',' {
			p.pos++
			continue
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		break
	}
	return coords, nil
}

func (p *wktParser) parseGeom() (*GEOSGeometry, error) {
	typ := p.readWord()
	if typ == "" {
		return nil, newGEOSException("expected geometry type in WKT")
	}
	hasZ, hasM, isEmpty := p.readDimAndEmpty()
	switch typ {
	case "POINT":
		if isEmpty {
			cs := NewCoordSeq(nil, hasZ)
			cs.hasM = hasM
			return &GEOSGeometry{typeID: GeomTypePoint, coords: cs}, nil
		}
		if err := p.expect('('); err != nil {
			return nil, err
		}
		c, err := p.readCoord(hasZ, hasM)
		if err != nil {
			return nil, err
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		cs := NewCoordSeq([]Coord{c}, c.HasZ || hasZ)
		cs.hasM = c.HasM || hasM
		return &GEOSGeometry{typeID: GeomTypePoint, coords: cs}, nil

	case "LINESTRING":
		if isEmpty {
			cs := NewCoordSeq(nil, hasZ)
			cs.hasM = hasM
			return &GEOSGeometry{typeID: GeomTypeLineString, coords: cs}, nil
		}
		cs, err := p.readCoordList(hasZ, hasM)
		if err != nil {
			return nil, err
		}
		if len(cs) < 2 {
			return nil, newGEOSException("LineString requires at least 2 points")
		}
		return NewLineString(cs)

	case "LINEARRING":
		if isEmpty {
			cs := NewCoordSeq(nil, hasZ)
			cs.hasM = hasM
			return &GEOSGeometry{typeID: GeomTypeLinearRing, coords: cs}, nil
		}
		cs, err := p.readCoordList(hasZ, hasM)
		if err != nil {
			return nil, err
		}
		return NewLinearRing(cs)

	case "POLYGON":
		if isEmpty {
			return NewPolygon()
		}
		if err := p.expect('('); err != nil {
			return nil, err
		}
		var rings []*GEOSGeometry
		for {
			cs, err := p.readCoordList(hasZ, hasM)
			if err != nil {
				return nil, err
			}
			if len(cs) < 4 || cs[0].X != cs[len(cs)-1].X || cs[0].Y != cs[len(cs)-1].Y {
				return nil, newGEOSException("WKT Polygon ring is not closed or has fewer than 4 points")
			}
			lr, err := NewLinearRing(cs)
			if err != nil {
				return nil, err
			}
			rings = append(rings, lr)
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ',' {
				p.pos++
				continue
			}
			if err := p.expect(')'); err != nil {
				return nil, err
			}
			break
		}
		return NewPolygon(rings...)

	case "MULTIPOINT":
		if isEmpty {
			return NewMultiPoint()
		}
		if err := p.expect('('); err != nil {
			return nil, err
		}
		var pts []*GEOSGeometry
		for {
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == '(' {
				p.pos++
				p.skipWS()
				if strings.HasPrefix(strings.ToUpper(p.s[p.pos:]), "EMPTY") {
					p.pos += 5
					if err := p.expect(')'); err != nil {
						return nil, err
					}
					pts = append(pts, MustPoint())
				} else {
					c, err := p.readCoord(hasZ, hasM)
					if err != nil {
						return nil, err
					}
					if err := p.expect(')'); err != nil {
						return nil, err
					}
					cs := NewCoordSeq([]Coord{c}, c.HasZ || hasZ)
					cs.hasM = c.HasM || hasM
					pts = append(pts, &GEOSGeometry{typeID: GeomTypePoint, coords: cs})
				}
			} else {
				c, err := p.readCoord(hasZ, hasM)
				if err != nil {
					return nil, err
				}
				cs := NewCoordSeq([]Coord{c}, c.HasZ || hasZ)
				cs.hasM = c.HasM || hasM
				pts = append(pts, &GEOSGeometry{typeID: GeomTypePoint, coords: cs})
			}
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ',' {
				p.pos++
				continue
			}
			if err := p.expect(')'); err != nil {
				return nil, err
			}
			break
		}
		return NewMultiPoint(pts...)

	case "MULTILINESTRING":
		if isEmpty {
			return NewMultiLineString()
		}
		if err := p.expect('('); err != nil {
			return nil, err
		}
		var lines []*GEOSGeometry
		for {
			cs, err := p.readCoordList(hasZ, hasM)
			if err != nil {
				return nil, err
			}
			ls, err := NewLineString(cs)
			if err != nil {
				return nil, err
			}
			lines = append(lines, ls)
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ',' {
				p.pos++
				continue
			}
			if err := p.expect(')'); err != nil {
				return nil, err
			}
			break
		}
		return NewMultiLineString(lines...)

	case "MULTIPOLYGON":
		if isEmpty {
			return NewMultiPolygon()
		}
		if err := p.expect('('); err != nil {
			return nil, err
		}
		var polys []*GEOSGeometry
		for {
			if err := p.expect('('); err != nil {
				return nil, err
			}
			var rings []*GEOSGeometry
			for {
				cs, err := p.readCoordList(hasZ, hasM)
				if err != nil {
					return nil, err
				}
				lr, err := NewLinearRing(cs)
				if err != nil {
					return nil, err
				}
				rings = append(rings, lr)
				p.skipWS()
				if p.pos < len(p.s) && p.s[p.pos] == ',' {
					p.pos++
					continue
				}
				if err := p.expect(')'); err != nil {
					return nil, err
				}
				break
			}
			poly, err := NewPolygon(rings...)
			if err != nil {
				return nil, err
			}
			polys = append(polys, poly)
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ',' {
				p.pos++
				continue
			}
			if err := p.expect(')'); err != nil {
				return nil, err
			}
			break
		}
		return NewMultiPolygon(polys...)

	case "GEOMETRYCOLLECTION":
		p.gcCount++
		if p.maxGC >= 0 && p.gcCount > p.maxGC {
			return nil, fmt.Errorf("ValueError: WKT contains too many possible GeometryCollections.")
		}
		if isEmpty {
			return NewGeometryCollection()
		}
		if err := p.expect('('); err != nil {
			return nil, err
		}
		var geoms []*GEOSGeometry
		for {
			ch, err := p.parseGeom()
			if err != nil {
				return nil, err
			}
			geoms = append(geoms, ch)
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ',' {
				p.pos++
				continue
			}
			if err := p.expect(')'); err != nil {
				return nil, err
			}
			break
		}
		return NewGeometryCollection(geoms...)

	default:
		return nil, newGEOSException(fmt.Sprintf("Error encountered checking Geometry returned from GEOS C function: unknown WKT type %q", typ))
	}
}

// --- WKBReader / WKBWriter ---

// WKBReader parses WKB/EWKB/Hex into GEOSGeometry.
type WKBReader struct {
	MaxGeomCollections int
}

// NewWKBReader constructs a WKBReader.
func NewWKBReader() *WKBReader {
	return &WKBReader{MaxGeomCollections: MaxGeomCollections}
}

// Read parses raw WKB bytes or hex string/bytes into GEOSGeometry.
func (r *WKBReader) Read(input any) (*GEOSGeometry, error) {
	limit := MaxGeomCollections
	if r != nil && r.MaxGeomCollections > 0 {
		limit = r.MaxGeomCollections
	}
	switch v := input.(type) {
	case string:
		return parseHexEWKB(v, limit)
	case []byte:
		if isLikelyASCIIHex(v) {
			return parseHexEWKB(string(v), limit)
		}
		return parseWKB(v, limit)
	default:
		return nil, fmt.Errorf("TypeError: WKBReader.read() expects bytes or hex string, got %T", input)
	}
}

// WKBWriter serializes GEOSGeometry to WKB/EWKB/Hex.
type WKBWriter struct {
	ByteOrder int  // 0 = BigEndian (XDR), 1 = LittleEndian (NDR, default)
	OutDim    int  // 2 or 3 (0 = auto)
	IncludeSRID bool
}

// NewWKBWriter constructs a WKBWriter with NDR (little endian) defaults.
func NewWKBWriter() *WKBWriter {
	return &WKBWriter{ByteOrder: 1}
}

func (w *WKBWriter) SetByteOrder(bo int) error {
	if bo != 0 && bo != 1 {
		return fmt.Errorf("ValueError: Byte order must be 0 or 1")
	}
	w.ByteOrder = bo
	return nil
}

func (w *WKBWriter) SetOutDim(dim int) error {
	if dim != 2 && dim != 3 {
		return fmt.Errorf("ValueError: WKB output dimension must be 2 or 3")
	}
	w.OutDim = dim
	return nil
}

func (w *WKBWriter) Write(g *GEOSGeometry) []byte {
	if g == nil {
		return nil
	}
	var buf bytes.Buffer
	var order binary.ByteOrder = binary.LittleEndian
	byteMarker := byte(1)
	if w.ByteOrder == 0 {
		order = binary.BigEndian
		byteMarker = 0
	}
	outDim := w.OutDim
	if outDim == 0 {
		if g.HasZ() {
			outDim = 3
		} else {
			outDim = 2
		}
	}
	w.writeGeom(&buf, g, order, byteMarker, outDim == 3, w.IncludeSRID && g.hasSRID)
	return buf.Bytes()
}

func (w *WKBWriter) WriteHex(g *GEOSGeometry) []byte {
	b := w.Write(g)
	return []byte(strings.ToUpper(hex.EncodeToString(b)))
}

func (w *WKBWriter) writeGeom(buf *bytes.Buffer, g *GEOSGeometry, order binary.ByteOrder, marker byte, writeZ, writeSRID bool) {
	buf.WriteByte(marker)
	var code uint32
	switch g.typeID {
	case GeomTypePoint:
		code = 1
	case GeomTypeLineString, GeomTypeLinearRing:
		code = 2
	case GeomTypePolygon:
		code = 3
	case GeomTypeMultiPoint:
		code = 4
	case GeomTypeMultiLineString:
		code = 5
	case GeomTypeMultiPolygon:
		code = 6
	case GeomTypeGeometryCollection:
		code = 7
	}
	if writeZ {
		code |= 0x80000000
	}
	if writeSRID {
		code |= 0x20000000
	}
	_ = binary.Write(buf, order, code)
	if writeSRID {
		_ = binary.Write(buf, order, uint32(g.srid))
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			_ = binary.Write(buf, order, math.NaN())
			_ = binary.Write(buf, order, math.NaN())
			if writeZ {
				_ = binary.Write(buf, order, math.NaN())
			}
			return
		}
		c := g.coords.coords[0]
		_ = binary.Write(buf, order, c.X)
		_ = binary.Write(buf, order, c.Y)
		if writeZ {
			_ = binary.Write(buf, order, c.Z)
		}
	case GeomTypeLineString, GeomTypeLinearRing:
		cs := g.coords.coords
		_ = binary.Write(buf, order, uint32(len(cs)))
		for _, c := range cs {
			_ = binary.Write(buf, order, c.X)
			_ = binary.Write(buf, order, c.Y)
			if writeZ {
				_ = binary.Write(buf, order, c.Z)
			}
		}
	case GeomTypePolygon:
		if g.Empty() {
			_ = binary.Write(buf, order, uint32(0))
			return
		}
		_ = binary.Write(buf, order, uint32(len(g.rings)))
		for _, r := range g.rings {
			_ = binary.Write(buf, order, uint32(r.coords.Len()))
			for _, c := range r.coords.coords {
				_ = binary.Write(buf, order, c.X)
				_ = binary.Write(buf, order, c.Y)
				if writeZ {
					_ = binary.Write(buf, order, c.Z)
				}
			}
		}
	default:
		_ = binary.Write(buf, order, uint32(len(g.geoms)))
		for _, ch := range g.geoms {
			w.writeGeom(buf, ch, order, marker, writeZ, false)
		}
	}
}

// WKB, EWKB, Hex, HexEWKB convenience methods on GEOSGeometry.
func (g *GEOSGeometry) WKB() []byte {
	return NewWKBWriter().Write(g)
}

func (g *GEOSGeometry) EWKB() []byte {
	w := NewWKBWriter()
	w.IncludeSRID = true
	return w.Write(g)
}

func (g *GEOSGeometry) Hex() []byte {
	return NewWKBWriter().WriteHex(g)
}

func (g *GEOSGeometry) HexEWKB() []byte {
	w := NewWKBWriter()
	w.IncludeSRID = true
	return w.WriteHex(g)
}

// --- WKB / EWKB Parser ---

func parseHexEWKB(hexStr string, maxGC int) (*GEOSGeometry, error) {
	b, err := hex.DecodeString(strings.TrimSpace(hexStr))
	if err != nil {
		return nil, newGEOSException("Invalid WKB input.")
	}
	return parseWKB(b, maxGC)
}

type wkbReaderState struct {
	data    []byte
	pos     int
	gcCount int
	maxGC   int
}

func parseWKB(data []byte, maxGC int) (*GEOSGeometry, error) {
	st := &wkbReaderState{data: data, maxGC: maxGC}
	if err := st.precheckCollections(); err != nil {
		return nil, err
	}
	st.pos = 0
	st.gcCount = 0
	g, err := st.readGeom()
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (st *wkbReaderState) precheckCollections() error {
	// Walk WKB structure validating byte orders and checking collection count/breadth
	pos := 0
	return st.scanGeom(&pos)
}

func (st *wkbReaderState) scanGeom(pos *int) error {
	if *pos+5 > len(st.data) {
		return newGEOSException("Invalid WKB input.")
	}
	bo := st.data[*pos]
	*pos++
	var order binary.ByteOrder
	switch bo {
	case 0:
		order = binary.BigEndian
	case 1:
		order = binary.LittleEndian
	default:
		return newGEOSException("Invalid WKB input.")
	}
	rawType := order.Uint32(st.data[*pos : *pos+4])
	*pos += 4

	hasZ := false
	hasM := false
	hasSRID := (rawType & 0x20000000) != 0
	if rawType&0x80000000 != 0 {
		hasZ = true
	}
	if rawType&0x40000000 != 0 {
		hasM = true
	}
	baseType := rawType & 0x0FFFFFFF
	if baseType >= 1000 && baseType < 4000 {
		isoDim := baseType / 1000
		baseType = baseType % 1000
		switch isoDim {
		case 1:
			hasZ = true
		case 2:
			hasM = true
		case 3:
			hasZ, hasM = true, true
		}
	}
	if hasSRID {
		if *pos+4 > len(st.data) {
			return newGEOSException("Invalid WKB input.")
		}
		*pos += 4
	}
	coordDims := 2
	if hasZ {
		coordDims++
	}
	if hasM {
		coordDims++
	}
	coordSize := coordDims * 8

	switch baseType {
	case 1: // Point
		if *pos+coordSize > len(st.data) {
			return newGEOSException("Invalid WKB input.")
		}
		*pos += coordSize
	case 2: // LineString
		if *pos+4 > len(st.data) {
			return newGEOSException("Invalid WKB input.")
		}
		n := int(order.Uint32(st.data[*pos : *pos+4]))
		*pos += 4
		if n < 0 || *pos+n*coordSize > len(st.data) || n*coordSize < 0 {
			return newGEOSException("Invalid WKB input.")
		}
		*pos += n * coordSize
	case 3: // Polygon
		if *pos+4 > len(st.data) {
			return newGEOSException("Invalid WKB input.")
		}
		nr := int(order.Uint32(st.data[*pos : *pos+4]))
		*pos += 4
		if nr < 0 || nr > len(st.data) {
			return newGEOSException("Invalid WKB input.")
		}
		for i := 0; i < nr; i++ {
			if *pos+4 > len(st.data) {
				return newGEOSException("Invalid WKB input.")
			}
			np := int(order.Uint32(st.data[*pos : *pos+4]))
			*pos += 4
			if np < 0 || *pos+np*coordSize > len(st.data) {
				return newGEOSException("Invalid WKB input.")
			}
			*pos += np * coordSize
		}
	case 4, 5, 6, 7: // Multi* or GeometryCollection
		if baseType == 7 {
			st.gcCount++
			if st.maxGC >= 0 && st.gcCount > st.maxGC {
				return fmt.Errorf("ValueError: WKB contains too many possible GeometryCollections.")
			}
		}
		if *pos+4 > len(st.data) {
			return newGEOSException("Invalid WKB input.")
		}
		count := order.Uint32(st.data[*pos : *pos+4])
		*pos += 4
		// Each child takes at least 5 bytes (1 byte order + 4 bytes type)
		if uint64(count)*5 > uint64(len(st.data)-*pos) {
			return newGEOSException("Invalid WKB input.")
		}
		for i := uint32(0); i < count; i++ {
			if err := st.scanGeom(pos); err != nil {
				return err
			}
		}
	default:
		return newGEOSException("Invalid WKB input.")
	}
	return nil
}

func (st *wkbReaderState) readGeom() (*GEOSGeometry, error) {
	if st.pos+5 > len(st.data) {
		return nil, newGEOSException("Invalid WKB input.")
	}
	bo := st.data[st.pos]
	st.pos++
	var order binary.ByteOrder
	switch bo {
	case 0:
		order = binary.BigEndian
	case 1:
		order = binary.LittleEndian
	default:
		return nil, newGEOSException("Invalid WKB input.")
	}
	rawType := order.Uint32(st.data[st.pos : st.pos+4])
	st.pos += 4

	hasZ := (rawType & 0x80000000) != 0
	hasM := (rawType & 0x40000000) != 0
	hasSRID := (rawType & 0x20000000) != 0
	baseType := rawType & 0x0FFFFFFF
	if baseType >= 1000 && baseType < 4000 {
		isoDim := baseType / 1000
		baseType = baseType % 1000
		switch isoDim {
		case 1:
			hasZ = true
		case 2:
			hasM = true
		case 3:
			hasZ, hasM = true, true
		}
	}
	var srid int
	if hasSRID {
		srid = int(int32(order.Uint32(st.data[st.pos : st.pos+4])))
		st.pos += 4
	}
	readFloat := func() float64 {
		bits := order.Uint64(st.data[st.pos : st.pos+8])
		st.pos += 8
		return math.Float64frombits(bits)
	}
	readCoord := func() Coord {
		x := readFloat()
		y := readFloat()
		var z, m float64
		if hasZ {
			z = readFloat()
		}
		if hasM {
			m = readFloat()
		}
		return Coord{X: x, Y: y, Z: z, M: m, HasZ: hasZ, HasM: hasM}
	}

	var g *GEOSGeometry
	var err error
	switch baseType {
	case 1:
		c := readCoord()
		if math.IsNaN(c.X) && math.IsNaN(c.Y) {
			seq := NewCoordSeq(nil, hasZ)
			seq.hasM = hasM
			g = &GEOSGeometry{typeID: GeomTypePoint, coords: seq}
		} else {
			seq := NewCoordSeq([]Coord{c}, hasZ)
			seq.hasM = hasM
			g = &GEOSGeometry{typeID: GeomTypePoint, coords: seq}
		}
	case 2:
		n := int(order.Uint32(st.data[st.pos : st.pos+4]))
		st.pos += 4
		cs := make([]Coord, n)
		for i := 0; i < n; i++ {
			cs[i] = readCoord()
		}
		g = &GEOSGeometry{typeID: GeomTypeLineString, coords: NewCoordSeq(cs, hasZ)}
	case 3:
		nr := int(order.Uint32(st.data[st.pos : st.pos+4]))
		st.pos += 4
		if nr == 0 {
			g, err = NewPolygon()
		} else {
			rings := make([]*GEOSGeometry, nr)
			for i := 0; i < nr; i++ {
				np := int(order.Uint32(st.data[st.pos : st.pos+4]))
				st.pos += 4
				cs := make([]Coord, np)
				for j := 0; j < np; j++ {
					cs[j] = readCoord()
				}
				rings[i] = &GEOSGeometry{typeID: GeomTypeLinearRing, coords: NewCoordSeq(cs, hasZ)}
			}
			g = &GEOSGeometry{typeID: GeomTypePolygon, rings: rings}
		}
	case 4, 5, 6, 7:
		count := int(order.Uint32(st.data[st.pos : st.pos+4]))
		st.pos += 4
		children := make([]*GEOSGeometry, count)
		for i := 0; i < count; i++ {
			ch, chErr := st.readGeom()
			if chErr != nil {
				return nil, chErr
			}
			children[i] = ch
		}
		switch baseType {
		case 4:
			g = &GEOSGeometry{typeID: GeomTypeMultiPoint, geoms: children}
		case 5:
			g = &GEOSGeometry{typeID: GeomTypeMultiLineString, geoms: children}
		case 6:
			g = &GEOSGeometry{typeID: GeomTypeMultiPolygon, geoms: children}
		case 7:
			g = &GEOSGeometry{typeID: GeomTypeGeometryCollection, geoms: children}
		}
	default:
		return nil, newGEOSException("Invalid WKB input.")
	}
	if err != nil {
		return nil, err
	}
	if hasSRID {
		g.SetSRID(srid)
	}
	return g, nil
}

// --- GeoJSON ---

// GeoJSON returns the RFC 7946 GeoJSON geometry representation.
func (g *GEOSGeometry) GeoJSON() string {
	return g.GeoJSONWithOptions(false, false, -1)
}

// GeoJSONWithOptions returns GeoJSON with optional bbox, crs, and coordinate precision.
func (g *GEOSGeometry) GeoJSONWithOptions(bbox, crs bool, precision int) string {
	if g == nil {
		return "null"
	}
	obj := g.toGeoJSONMap(precision)
	if bbox && !g.Empty() {
		ext := g.Extent()
		obj["bbox"] = []float64{
			roundPrecision(ext[0], precision),
			roundPrecision(ext[1], precision),
			roundPrecision(ext[2], precision),
			roundPrecision(ext[3], precision),
		}
	}
	if crs && g.hasSRID && g.srid > 0 {
		obj["crs"] = map[string]any{
			"type": "name",
			"properties": map[string]any{
				"name": fmt.Sprintf("EPSG:%d", g.srid),
			},
		}
	}
	b, _ := json.Marshal(obj)
	return string(b)
}

func roundPrecision(v float64, precision int) float64 {
	if precision < 0 {
		return v
	}
	p := math.Pow10(precision)
	return math.Round(v*p) / p
}

func (g *GEOSGeometry) coordSliceJSON(c Coord, hasZ bool, precision int) []float64 {
	if hasZ {
		return []float64{roundPrecision(c.X, precision), roundPrecision(c.Y, precision), roundPrecision(c.Z, precision)}
	}
	return []float64{roundPrecision(c.X, precision), roundPrecision(c.Y, precision)}
}

func (g *GEOSGeometry) coordsListJSON(cs *CoordSeq, hasZ bool, precision int) [][]float64 {
	out := make([][]float64, cs.Len())
	for i, c := range cs.coords {
		out[i] = g.coordSliceJSON(c, hasZ, precision)
	}
	return out
}

func (g *GEOSGeometry) toGeoJSONMap(precision int) map[string]any {
	hasZ := g.HasZ()
	switch g.typeID {
	case GeomTypePoint:
		var coords any = []float64{}
		if !g.Empty() {
			coords = g.coordSliceJSON(g.coords.coords[0], hasZ, precision)
		}
		return map[string]any{"type": "Point", "coordinates": coords}
	case GeomTypeLineString, GeomTypeLinearRing:
		return map[string]any{"type": "LineString", "coordinates": g.coordsListJSON(g.coords, hasZ, precision)}
	case GeomTypePolygon:
		if g.Empty() {
			return map[string]any{"type": "Polygon", "coordinates": [][][]float64{}}
		}
		rings := make([][][]float64, len(g.rings))
		for i, r := range g.rings {
			rings[i] = g.coordsListJSON(r.coords, hasZ, precision)
		}
		return map[string]any{"type": "Polygon", "coordinates": rings}
	case GeomTypeMultiPoint:
		pts := make([][]float64, len(g.geoms))
		for i, p := range g.geoms {
			if p.Empty() {
				pts[i] = []float64{}
			} else {
				pts[i] = g.coordSliceJSON(p.coords.coords[0], hasZ, precision)
			}
		}
		return map[string]any{"type": "MultiPoint", "coordinates": pts}
	case GeomTypeMultiLineString:
		lines := make([][][]float64, len(g.geoms))
		for i, l := range g.geoms {
			lines[i] = g.coordsListJSON(l.coords, hasZ, precision)
		}
		return map[string]any{"type": "MultiLineString", "coordinates": lines}
	case GeomTypeMultiPolygon:
		polys := make([][][][]float64, len(g.geoms))
		for i, p := range g.geoms {
			rings := make([][][]float64, len(p.rings))
			for j, r := range p.rings {
				rings[j] = g.coordsListJSON(r.coords, hasZ, precision)
			}
			polys[i] = rings
		}
		return map[string]any{"type": "MultiPolygon", "coordinates": polys}
	case GeomTypeGeometryCollection:
		geoms := make([]map[string]any, len(g.geoms))
		for i, ch := range g.geoms {
			geoms[i] = ch.toGeoJSONMap(precision)
		}
		return map[string]any{"type": "GeometryCollection", "geometries": geoms}
	}
	return nil
}

func parseGeoJSON(s string, maxGC int) (*GEOSGeometry, error) {
	if err := validateNoExternalCRS(s); err != nil {
		return nil, err
	}
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, newGEOSException("invalid GeoJSON: " + err.Error())
	}
	// Ensure no trailing garbage
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return nil, newGEOSException("trailing data in GeoJSON")
	}
	return geoJSONMapToGEOS(m, maxGC, 0)
}

func validateNoExternalCRS(s string) error {
	// Strict JSON parse using encoding/json (rejects comments, single quotes, trailing commas)
	var raw any
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return newGEOSException("invalid GeoJSON: " + err.Error())
	}
	if hasExternalCRSNode(raw) {
		return newGISError(ErrSuspiciousOperation, "GeoJSON input specified an external CRS.")
	}
	return nil
}

func hasExternalCRSNode(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if strings.EqualFold(strings.ReplaceAll(k, "\x00", ""), "crs") {
				if crsMap, ok := val.(map[string]any); ok {
					for ck, cval := range crsMap {
						cleanKey := strings.TrimSpace(strings.ReplaceAll(ck, "\x00", ""))
						if strings.EqualFold(cleanKey, "type") {
							if s, ok := cval.(string); ok {
								clean := strings.TrimSpace(strings.ReplaceAll(s, "\x00", ""))
								lower := strings.ToLower(clean)
								if lower != "name" {
									return true
								}
							}
						}
						if strings.EqualFold(cleanKey, "properties") {
							if pm, ok := cval.(map[string]any); ok {
								for pk, pval := range pm {
									cleanPK := strings.TrimSpace(strings.ReplaceAll(pk, "\x00", ""))
									if strings.EqualFold(cleanPK, "href") || strings.EqualFold(cleanPK, "url") {
										return true
									}
									if strings.EqualFold(cleanPK, "name") {
										if ps, ok := pval.(string); ok {
											lp := strings.ToLower(strings.TrimSpace(ps))
											if strings.HasPrefix(lp, "http://") || strings.HasPrefix(lp, "https://") {
												return true
											}
										}
									}
								}
							}
						}
					}
				}
			}
			if hasExternalCRSNode(val) {
				return true
			}
		}
	case []any:
		for _, elem := range x {
			if hasExternalCRSNode(elem) {
				return true
			}
		}
	}
	return false
}

func geoJSONMapToGEOS(m map[string]any, maxGC int, gcDepth int) (*GEOSGeometry, error) {
	typ, _ := m["type"].(string)
	var srid int
	var hasSRID bool
	if crsRaw, ok := m["crs"].(map[string]any); ok {
		if props, ok := crsRaw["properties"].(map[string]any); ok {
			if name, ok := props["name"].(string); ok {
				if parsed, ok := parseCRSSrid(name); ok {
					srid = parsed
					hasSRID = true
				}
			}
		}
	}

	var g *GEOSGeometry
	var err error
	switch typ {
	case "Point":
		c, empty, cErr := parseGeoJSONCoordOpt(m["coordinates"])
		if cErr != nil {
			return nil, cErr
		}
		if empty {
			g = MustPoint()
		} else if c.HasZ {
			g = MustPoint(c.X, c.Y, c.Z)
		} else {
			g = MustPoint(c.X, c.Y)
		}
	case "LineString":
		cs, cErr := parseGeoJSONCoords(m["coordinates"])
		if cErr != nil {
			return nil, cErr
		}
		g, err = NewLineString(cs)
	case "Polygon":
		g, err = parseGeoJSONPolygon(m["coordinates"])
	case "MultiPoint":
		cs, cErr := parseGeoJSONCoords(m["coordinates"])
		if cErr != nil {
			return nil, cErr
		}
		pts := make([]*GEOSGeometry, len(cs))
		for i, c := range cs {
			if c.HasZ {
				pts[i] = MustPoint(c.X, c.Y, c.Z)
			} else {
				pts[i] = MustPoint(c.X, c.Y)
			}
		}
		g, err = NewMultiPoint(pts...)
	case "MultiLineString":
		arr, ok := m["coordinates"].([]any)
		if !ok {
			return nil, newGEOSException("invalid MultiLineString coordinates")
		}
		lines := make([]*GEOSGeometry, len(arr))
		for i, item := range arr {
			cs, cErr := parseGeoJSONCoords(item)
			if cErr != nil {
				return nil, cErr
			}
			l, lErr := NewLineString(cs)
			if lErr != nil {
				return nil, lErr
			}
			lines[i] = l
		}
		g, err = NewMultiLineString(lines...)
	case "MultiPolygon":
		arr, ok := m["coordinates"].([]any)
		if !ok {
			return nil, newGEOSException("invalid MultiPolygon coordinates")
		}
		polys := make([]*GEOSGeometry, len(arr))
		for i, item := range arr {
			p, pErr := parseGeoJSONPolygon(item)
			if pErr != nil {
				return nil, pErr
			}
			polys[i] = p
		}
		g, err = NewMultiPolygon(polys...)
	case "GeometryCollection":
		gcDepth++
		if maxGC >= 0 && gcDepth > maxGC {
			return nil, fmt.Errorf("ValueError: GeoJSON contains too many possible GeometryCollections.")
		}
		arr, ok := m["geometries"].([]any)
		if !ok {
			return nil, newGEOSException("invalid GeometryCollection geometries")
		}
		geoms := make([]*GEOSGeometry, len(arr))
		for i, item := range arr {
			sub, ok := item.(map[string]any)
			if !ok {
				return nil, newGEOSException("invalid GeometryCollection element")
			}
			cg, cgErr := geoJSONMapToGEOS(sub, maxGC, gcDepth)
			if cgErr != nil {
				return nil, cgErr
			}
			geoms[i] = cg
		}
		g, err = NewGeometryCollection(geoms...)
	case "Feature":
		sub, ok := m["geometry"].(map[string]any)
		if !ok {
			return nil, newGEOSException("Feature missing geometry")
		}
		return geoJSONMapToGEOS(sub, maxGC, gcDepth)
	default:
		return nil, newGEOSException(fmt.Sprintf("unsupported GeoJSON type %q", typ))
	}
	if err != nil {
		return nil, err
	}
	if hasSRID {
		g.SetSRID(srid)
	}
	return g, nil
}

func parseCRSSrid(name string) (int, bool) {
	u := strings.ToUpper(strings.TrimSpace(name))
	if strings.HasPrefix(u, "EPSG:") {
		if n, err := strconv.Atoi(strings.TrimPrefix(u, "EPSG:")); err == nil {
			return n, true
		}
	}
	if idx := strings.LastIndex(u, ":"); idx >= 0 {
		if n, err := strconv.Atoi(u[idx+1:]); err == nil {
			return n, true
		}
	}
	if idx := strings.LastIndex(u, "/"); idx >= 0 {
		if n, err := strconv.Atoi(u[idx+1:]); err == nil {
			return n, true
		}
	}
	return 0, false
}

func jsonFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

func parseGeoJSONCoordOpt(v any) (Coord, bool, error) {
	arr, ok := v.([]any)
	if !ok {
		return Coord{}, false, newGEOSException("invalid GeoJSON coordinate")
	}
	if len(arr) == 0 {
		return Coord{}, true, nil
	}
	if len(arr) < 2 {
		return Coord{}, false, newGEOSException("GeoJSON coordinate requires at least 2 numbers")
	}
	x, ok1 := jsonFloat(arr[0])
	y, ok2 := jsonFloat(arr[1])
	if !ok1 || !ok2 {
		return Coord{}, false, newGEOSException("invalid GeoJSON coordinate number")
	}
	c := Coord{X: x, Y: y}
	if len(arr) >= 3 {
		if z, ok3 := jsonFloat(arr[2]); ok3 {
			c.Z = z
			c.HasZ = true
		}
	}
	return c, false, nil
}

func parseGeoJSONCoords(v any) ([]Coord, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, newGEOSException("invalid GeoJSON coordinate array")
	}
	out := make([]Coord, len(arr))
	for i, item := range arr {
		c, empty, err := parseGeoJSONCoordOpt(item)
		if err != nil || empty {
			return nil, newGEOSException("invalid GeoJSON coordinate in array")
		}
		out[i] = c
	}
	return out, nil
}

func parseGeoJSONPolygon(v any) (*GEOSGeometry, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, newGEOSException("invalid GeoJSON polygon coordinates")
	}
	if len(arr) == 0 {
		return NewPolygon()
	}
	rings := make([]*GEOSGeometry, len(arr))
	for i, item := range arr {
		cs, err := parseGeoJSONCoords(item)
		if err != nil {
			return nil, err
		}
		lr, err := NewLinearRing(cs)
		if err != nil {
			return nil, err
		}
		rings[i] = lr
	}
	return NewPolygon(rings...)
}

// --- KML / GML / SVG / GeoHash ---

func formatKMLNum(v float64) string {
	if v == float64(int64(v)) && math.Abs(v) < 1e15 {
		return fmt.Sprintf("%.1f", v)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func kmlCoords(cs *CoordSeq) string {
	if cs == nil || cs.Len() == 0 {
		return ""
	}
	parts := make([]string, cs.Len())
	for i, c := range cs.coords {
		z := "0"
		if c.HasZ {
			z = formatKMLNum(c.Z)
		}
		parts[i] = formatKMLNum(c.X) + "," + formatKMLNum(c.Y) + "," + z
	}
	return strings.Join(parts, " ")
}

// KML returns the KML geometry XML string matching Django's GEOSGeometry.kml.
func (g *GEOSGeometry) KML() string {
	if g == nil {
		return ""
	}
	switch g.typeID {
	case GeomTypePoint:
		if g.Empty() {
			return "<Point/>"
		}
		return "<Point><coordinates>" + kmlCoords(g.coords) + "</coordinates></Point>"
	case GeomTypeLineString, GeomTypeLinearRing:
		return "<LineString><coordinates>" + kmlCoords(g.coords) + "</coordinates></LineString>"
	case GeomTypePolygon:
		if g.Empty() {
			return "<Polygon/>"
		}
		var b strings.Builder
		b.WriteString("<Polygon><outerBoundaryIs><LinearRing><coordinates>")
		b.WriteString(kmlCoords(g.rings[0].coords))
		b.WriteString("</coordinates></LinearRing></outerBoundaryIs>")
		for _, h := range g.rings[1:] {
			b.WriteString("<innerBoundaryIs><LinearRing><coordinates>")
			b.WriteString(kmlCoords(h.coords))
			b.WriteString("</coordinates></LinearRing></innerBoundaryIs>")
		}
		b.WriteString("</Polygon>")
		return b.String()
	case GeomTypeMultiPoint, GeomTypeMultiLineString, GeomTypeMultiPolygon, GeomTypeGeometryCollection:
		var b strings.Builder
		b.WriteString("<MultiGeometry>")
		for _, ch := range g.geoms {
			b.WriteString(ch.KML())
		}
		b.WriteString("</MultiGeometry>")
		return b.String()
	}
	return ""
}

func formatGMLNum(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func gmlCoords(cs *CoordSeq) string {
	if cs == nil || cs.Len() == 0 {
		return ""
	}
	parts := make([]string, cs.Len())
	for i, c := range cs.coords {
		if c.HasZ {
			parts[i] = formatGMLNum(c.X) + "," + formatGMLNum(c.Y) + "," + formatGMLNum(c.Z)
		} else {
			parts[i] = formatGMLNum(c.X) + "," + formatGMLNum(c.Y)
		}
	}
	return strings.Join(parts, " ")
}

// GML returns GML 2.1.2 (or GML 3.1.1 when version==3) representation.
func (g *GEOSGeometry) GML(version ...int) string {
	if g == nil {
		return ""
	}
	ver := 2
	if len(version) > 0 && version[0] == 3 {
		ver = 3
	}
	if ver == 3 {
		return g.gml3()
	}
	return g.gml2()
}

func (g *GEOSGeometry) gml2() string {
	srsAttr := ""
	if g.hasSRID && g.srid > 0 {
		srsAttr = fmt.Sprintf(` srsName="EPSG:%d"`, g.srid)
	}
	switch g.typeID {
	case GeomTypePoint:
		return "<gml:Point" + srsAttr + "><gml:coordinates>" + gmlCoords(g.coords) + "</gml:coordinates></gml:Point>"
	case GeomTypeLineString, GeomTypeLinearRing:
		return "<gml:LineString" + srsAttr + "><gml:coordinates>" + gmlCoords(g.coords) + "</gml:coordinates></gml:LineString>"
	case GeomTypePolygon:
		if g.Empty() {
			return "<gml:Polygon" + srsAttr + "/>"
		}
		var b strings.Builder
		b.WriteString("<gml:Polygon" + srsAttr + "><gml:outerBoundaryIs><gml:LinearRing><gml:coordinates>")
		b.WriteString(gmlCoords(g.rings[0].coords))
		b.WriteString("</gml:coordinates></gml:LinearRing></gml:outerBoundaryIs>")
		for _, h := range g.rings[1:] {
			b.WriteString("<gml:innerBoundaryIs><gml:LinearRing><gml:coordinates>")
			b.WriteString(gmlCoords(h.coords))
			b.WriteString("</gml:coordinates></gml:LinearRing></gml:innerBoundaryIs>")
		}
		b.WriteString("</gml:Polygon>")
		return b.String()
	case GeomTypeMultiPoint:
		var b strings.Builder
		b.WriteString("<gml:MultiPoint>")
		for _, ch := range g.geoms {
			b.WriteString("<gml:pointMember>" + ch.gml2() + "</gml:pointMember>")
		}
		b.WriteString("</gml:MultiPoint>")
		return b.String()
	case GeomTypeMultiLineString:
		var b strings.Builder
		b.WriteString("<gml:MultiLineString>")
		for _, ch := range g.geoms {
			b.WriteString("<gml:lineStringMember>" + ch.gml2() + "</gml:lineStringMember>")
		}
		b.WriteString("</gml:MultiLineString>")
		return b.String()
	case GeomTypeMultiPolygon:
		var b strings.Builder
		b.WriteString("<gml:MultiPolygon>")
		for _, ch := range g.geoms {
			b.WriteString("<gml:polygonMember>" + ch.gml2() + "</gml:polygonMember>")
		}
		b.WriteString("</gml:MultiPolygon>")
		return b.String()
	case GeomTypeGeometryCollection:
		var b strings.Builder
		b.WriteString("<gml:MultiGeometry>")
		for _, ch := range g.geoms {
			b.WriteString("<gml:geometryMember>" + ch.gml2() + "</gml:geometryMember>")
		}
		b.WriteString("</gml:MultiGeometry>")
		return b.String()
	}
	return ""
}

func gml3PosList(cs *CoordSeq) string {
	if cs == nil || cs.Len() == 0 {
		return ""
	}
	parts := make([]string, 0, cs.Len()*3)
	for _, c := range cs.coords {
		parts = append(parts, formatGMLNum(c.X), formatGMLNum(c.Y))
		if c.HasZ {
			parts = append(parts, formatGMLNum(c.Z))
		}
	}
	return strings.Join(parts, " ")
}

func (g *GEOSGeometry) gml3() string {
	srsAttr := ""
	if g.hasSRID && g.srid > 0 {
		srsAttr = fmt.Sprintf(` srsName="EPSG:%d"`, g.srid)
	}
	dim := 2
	if g.HasZ() {
		dim = 3
	}
	switch g.typeID {
	case GeomTypePoint:
		return fmt.Sprintf(`<gml:Point%s><gml:pos srsDimension="%d">%s</gml:pos></gml:Point>`, srsAttr, dim, gml3PosList(g.coords))
	case GeomTypeLineString, GeomTypeLinearRing:
		return fmt.Sprintf(`<gml:LineString%s><gml:posList srsDimension="%d">%s</gml:posList></gml:LineString>`, srsAttr, dim, gml3PosList(g.coords))
	case GeomTypePolygon:
		if g.Empty() {
			return fmt.Sprintf("<gml:Polygon%s/>", srsAttr)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "<gml:Polygon%s><gml:exterior><gml:LinearRing><gml:posList>%s</gml:posList></gml:LinearRing></gml:exterior>", srsAttr, gml3PosList(g.rings[0].coords))
		for _, h := range g.rings[1:] {
			fmt.Fprintf(&b, "<gml:interior><gml:LinearRing><gml:posList>%s</gml:posList></gml:LinearRing></gml:interior>", gml3PosList(h.coords))
		}
		b.WriteString("</gml:Polygon>")
		return b.String()
	default:
		return g.gml2()
	}
}

// FromGML parses a GML 2/3 XML fragment into a GEOSGeometry.
func FromGML(gmlStr string) (*GEOSGeometry, error) {
	dec := xml.NewDecoder(strings.NewReader(gmlStr))
	type xmlElem struct {
		name  string
		attrs map[string]string
		text  strings.Builder
		kids  []*xmlElem
	}
	var stack []*xmlElem
	var root *xmlElem
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			el := &xmlElem{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				el.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.kids = append(parent.kids, el)
			} else {
				root = el
			}
			stack = append(stack, el)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil {
		return nil, newGEOSException("invalid GML input")
	}

	parseSpaceFloats := func(s string, dim int) ([]Coord, error) {
		fields := strings.Fields(s)
		if len(fields) == 0 || len(fields)%dim != 0 {
			return nil, newGEOSException("invalid GML pos/posList")
		}
		out := make([]Coord, 0, len(fields)/dim)
		for i := 0; i < len(fields); i += dim {
			x, err1 := strconv.ParseFloat(fields[i], 64)
			y, err2 := strconv.ParseFloat(fields[i+1], 64)
			if err1 != nil || err2 != nil {
				return nil, newGEOSException("invalid GML coordinate")
			}
			c := Coord{X: x, Y: y}
			if dim == 3 {
				z, err3 := strconv.ParseFloat(fields[i+2], 64)
				if err3 != nil {
					return nil, newGEOSException("invalid GML Z coordinate")
				}
				c.Z = z
				c.HasZ = true
			}
			out = append(out, c)
		}
		return out, nil
	}
	parseCommaCoords := func(s string) ([]Coord, error) {
		pairs := strings.Fields(s)
		out := make([]Coord, 0, len(pairs))
		for _, p := range pairs {
			nums := strings.Split(p, ",")
			if len(nums) < 2 {
				return nil, newGEOSException("invalid GML coordinates")
			}
			x, err1 := strconv.ParseFloat(nums[0], 64)
			y, err2 := strconv.ParseFloat(nums[1], 64)
			if err1 != nil || err2 != nil {
				return nil, newGEOSException("invalid GML coordinate")
			}
			c := Coord{X: x, Y: y}
			if len(nums) >= 3 {
				z, err3 := strconv.ParseFloat(nums[2], 64)
				if err3 == nil {
					c.Z = z
					c.HasZ = true
				}
			}
			out = append(out, c)
		}
		return out, nil
	}
	var extractCoords func(el *xmlElem) ([]Coord, error)
	extractCoords = func(el *xmlElem) ([]Coord, error) {
		for _, k := range el.kids {
			switch k.name {
			case "pos", "posList":
				dim := 2
				if dStr, ok := k.attrs["srsDimension"]; ok {
					if d, err := strconv.Atoi(dStr); err == nil && (d == 2 || d == 3) {
						dim = d
					}
				}
				return parseSpaceFloats(k.text.String(), dim)
			case "coordinates":
				return parseCommaCoords(k.text.String())
			case "LinearRing":
				return extractCoords(k)
			}
		}
		return nil, newGEOSException("no coordinates found in GML element " + el.name)
	}
	var build func(el *xmlElem) (*GEOSGeometry, error)
	build = func(el *xmlElem) (*GEOSGeometry, error) {
		switch el.name {
		case "Point":
			cs, err := extractCoords(el)
			if err != nil || len(cs) == 0 {
				return MustPoint(), err
			}
			if cs[0].HasZ {
				return MustPoint(cs[0].X, cs[0].Y, cs[0].Z), nil
			}
			return MustPoint(cs[0].X, cs[0].Y), nil
		case "LineString":
			cs, err := extractCoords(el)
			if err != nil {
				return nil, err
			}
			return NewLineString(cs)
		case "LinearRing":
			cs, err := extractCoords(el)
			if err != nil {
				return nil, err
			}
			return NewLinearRing(cs)
		case "Polygon":
			var rings []*GEOSGeometry
			for _, k := range el.kids {
				if k.name == "outerBoundaryIs" || k.name == "exterior" || k.name == "innerBoundaryIs" || k.name == "interior" {
					cs, err := extractCoords(k)
					if err != nil {
						return nil, err
					}
					lr, err := NewLinearRing(cs)
					if err != nil {
						return nil, err
					}
					rings = append(rings, lr)
				}
			}
			return NewPolygon(rings...)
		case "MultiPoint", "MultiLineString", "MultiPolygon", "MultiGeometry":
			var children []*GEOSGeometry
			for _, k := range el.kids {
				if len(k.kids) > 0 {
					ch, err := build(k.kids[0])
					if err != nil {
						return nil, err
					}
					children = append(children, ch)
				}
			}
			switch el.name {
			case "MultiPoint":
				return NewMultiPoint(children...)
			case "MultiLineString":
				return NewMultiLineString(children...)
			case "MultiPolygon":
				return NewMultiPolygon(children...)
			default:
				return NewGeometryCollection(children...)
			}
		default:
			return nil, newGEOSException("unsupported GML element: " + el.name)
		}
	}
	return build(root)
}

// SVG returns an SVG path fragment for g (matching PostGIS/SpatiaLite ST_AsSVG).
func (g *GEOSGeometry) SVG(relative bool, precision int) string {
	if g == nil || g.Empty() {
		return ""
	}
	fmtNum := func(v float64) string {
		if precision >= 0 {
			s := strconv.FormatFloat(v, 'f', precision, 64)
			if strings.Contains(s, ".") {
				s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
			}
			return s
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	switch g.typeID {
	case GeomTypePoint:
		c := g.coords.coords[0]
		return fmt.Sprintf(`cx="%s" cy="%s"`, fmtNum(c.X), fmtNum(-c.Y))
	case GeomTypeLineString, GeomTypeLinearRing:
		var b strings.Builder
		for i, c := range g.coords.coords {
			if i == 0 {
				fmt.Fprintf(&b, "M %s %s", fmtNum(c.X), fmtNum(-c.Y))
			} else if relative {
				prev := g.coords.coords[i-1]
				fmt.Fprintf(&b, " l %s %s", fmtNum(c.X-prev.X), fmtNum(-(c.Y-prev.Y)))
			} else {
				fmt.Fprintf(&b, " L %s %s", fmtNum(c.X), fmtNum(-c.Y))
			}
		}
		return b.String()
	case GeomTypePolygon:
		var paths []string
		for _, r := range g.rings {
			var b strings.Builder
			for i, c := range r.coords.coords {
				if i == 0 {
					fmt.Fprintf(&b, "M %s %s", fmtNum(c.X), fmtNum(-c.Y))
				} else if relative {
					prev := r.coords.coords[i-1]
					fmt.Fprintf(&b, " l %s %s", fmtNum(c.X-prev.X), fmtNum(-(c.Y-prev.Y)))
				} else {
					fmt.Fprintf(&b, " L %s %s", fmtNum(c.X), fmtNum(-c.Y))
				}
			}
			b.WriteString(" Z")
			paths = append(paths, b.String())
		}
		return strings.Join(paths, " ")
	default:
		var parts []string
		for _, ch := range g.geoms {
			s := ch.SVG(relative, precision)
			if s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	}
}

// GeoHash encodes g's centroid (or point) into a base32 geohash string of given precision.
func (g *GEOSGeometry) GeoHash(precision int) string {
	if g == nil || g.Empty() {
		return ""
	}
	if precision <= 0 {
		precision = 20
	}
	pt := g.Centroid()
	if pt == nil || pt.Empty() {
		return ""
	}
	lon, lat := pt.coords.coords[0].X, pt.coords.coords[0].Y
	const base32 = "0123456789bcdefghjkmnpqrstuvwxyz"
	minLat, maxLat := -90.0, 90.0
	minLon, maxLon := -180.0, 180.0
	isLon := true
	bit := 0
	ch := 0
	var out strings.Builder
	for out.Len() < precision {
		if isLon {
			mid := (minLon + maxLon) / 2
			if lon >= mid {
				ch = (ch << 1) | 1
				minLon = mid
			} else {
				ch <<= 1
				maxLon = mid
			}
		} else {
			mid := (minLat + maxLat) / 2
			if lat >= mid {
				ch = (ch << 1) | 1
				minLat = mid
			} else {
				ch <<= 1
				maxLat = mid
			}
		}
		isLon = !isLon
		bit++
		if bit == 5 {
			out.WriteByte(base32[ch])
			bit = 0
			ch = 0
		}
	}
	return out.String()
}
