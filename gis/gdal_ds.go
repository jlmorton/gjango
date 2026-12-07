package gis

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// OGR Field Type identifiers matching GDAL/OGR.
type OFTType int

const (
	OFTInteger OFTType = iota
	OFTIntegerList
	OFTReal
	OFTRealList
	OFTString
	OFTStringList
	OFTWideString
	OFTWideStringList
	OFTBinary
	OFTDate
	OFTTime
	OFTDateTime
	OFTInteger64
)

func (t OFTType) String() string {
	switch t {
	case OFTInteger:
		return "OFTInteger"
	case OFTReal:
		return "OFTReal"
	case OFTString:
		return "OFTString"
	case OFTDate:
		return "OFTDate"
	case OFTTime:
		return "OFTTime"
	case OFTDateTime:
		return "OFTDateTime"
	case OFTInteger64:
		return "OFTInteger64"
	default:
		return "OFTString"
	}
}

// DjangoFieldType returns the Django model field class name for t.
func (t OFTType) DjangoFieldType(width, precision int) string {
	switch t {
	case OFTInteger:
		return "IntegerField"
	case OFTInteger64:
		return "BigIntegerField"
	case OFTReal:
		return "FloatField"
	case OFTDate:
		return "DateField"
	case OFTDateTime:
		return "DateTimeField"
	case OFTTime:
		return "TimeField"
	default:
		return "CharField"
	}
}

// OGRFieldDefn describes a field column in an OGR Layer.
type OGRFieldDefn struct {
	Name      string
	Type      OFTType
	Width     int
	Precision int
}

// OGRField represents a field value on a Feature.
type OGRField struct {
	Name      string
	Type      OFTType
	Width     int
	Precision int
	Value     any
}

func (f *OGRField) String() string {
	if f == nil || f.Value == nil {
		return ""
	}
	return fmt.Sprint(f.Value)
}

func (f *OGRField) AsInt64() (int64, bool) {
	if f == nil || f.Value == nil {
		return 0, false
	}
	switch v := f.Value.(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func (f *OGRField) AsFloat64() (float64, bool) {
	if f == nil || f.Value == nil {
		return 0, false
	}
	switch v := f.Value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}
	return 0, false
}

// Feature represents a single record (FID, geometry, attributes) in an OGR Layer.
type Feature struct {
	FID        int
	Geom       *OGRGeometry
	fieldDefs  []OGRFieldDefn
	values     map[string]any
	fieldOrder []string
}

func (f *Feature) Len() int { return len(f.fieldOrder) }

func (f *Feature) Fields() []string {
	out := make([]string, len(f.fieldOrder))
	copy(out, f.fieldOrder)
	return out
}

func (f *Feature) Field(key any) (*OGRField, error) {
	var name string
	var def OGRFieldDefn
	switch k := key.(type) {
	case int:
		if k < 0 || k >= len(f.fieldOrder) {
			return nil, fmt.Errorf("IndexError: Index out of range when accessing field in a feature: %d.", k)
		}
		name = f.fieldOrder[k]
		def = f.fieldDefs[k]
	case string:
		found := false
		for i, n := range f.fieldOrder {
			if n == k {
				name = n
				def = f.fieldDefs[i]
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("IndexError: Invalid OFT field name given: %s.", k)
		}
	default:
		return nil, fmt.Errorf("TypeError: invalid feature field key %T", key)
	}
	return &OGRField{
		Name:      name,
		Type:      def.Type,
		Width:     def.Width,
		Precision: def.Precision,
		Value:     f.values[name],
	}, nil
}

func (f *Feature) Get(name string) (any, error) {
	fld, err := f.Field(name)
	if err != nil {
		return nil, err
	}
	return fld.Value, nil
}

func (f *Feature) GeomType() OGRGeomType {
	if f.Geom == nil {
		return OGRGeomType{Num: 100, Name: "None"}
	}
	return f.Geom.GeomType()
}

// Layer represents a vector layer in an OGR DataSource.
type Layer struct {
	Name          string
	SRS           *SpatialReference
	GeomType      OGRGeomType
	FieldDefs     []OGRFieldDefn
	features      []*Feature
	spatialFilter *OGRGeometry
}

func (l *Layer) String() string { return l.Name }

func (l *Layer) NumFields() int { return len(l.FieldDefs) }

func (l *Layer) Fields() []string {
	out := make([]string, len(l.FieldDefs))
	for i, d := range l.FieldDefs {
		out[i] = d.Name
	}
	return out
}

func (l *Layer) FieldTypes() []OGRFieldDefn {
	out := make([]OGRFieldDefn, len(l.FieldDefs))
	copy(out, l.FieldDefs)
	return out
}

func (l *Layer) FieldWidths() []int {
	out := make([]int, len(l.FieldDefs))
	for i, d := range l.FieldDefs {
		out[i] = d.Width
	}
	return out
}

func (l *Layer) FieldPrecisions() []int {
	out := make([]int, len(l.FieldDefs))
	for i, d := range l.FieldDefs {
		out[i] = d.Precision
	}
	return out
}

func (l *Layer) filteredFeatures() []*Feature {
	if l.spatialFilter == nil {
		return l.features
	}
	var out []*Feature
	for _, f := range l.features {
		if f.Geom != nil && f.Geom.Intersects(l.spatialFilter) {
			out = append(out, f)
		}
	}
	return out
}

func (l *Layer) Len() int { return len(l.filteredFeatures()) }

func (l *Layer) Features() []*Feature {
	ff := l.filteredFeatures()
	out := make([]*Feature, len(ff))
	copy(out, ff)
	return out
}

func (l *Layer) FeatureByFID(fid int) (*Feature, error) {
	if fid < 0 {
		return nil, fmt.Errorf("IndexError: Negative indices are not allowed on OGR Layers.")
	}
	for _, f := range l.features {
		if f.FID == fid {
			return f, nil
		}
	}
	return nil, fmt.Errorf("IndexError: Invalid feature id: %d.", fid)
}

func (l *Layer) Slice(start, end int) []*Feature {
	ff := l.filteredFeatures()
	if start < 0 {
		start = 0
	}
	if end > len(ff) {
		end = len(ff)
	}
	if start >= end {
		return nil
	}
	return ff[start:end]
}

func (l *Layer) Extent() *Envelope {
	ff := l.filteredFeatures()
	if len(ff) == 0 {
		e, _ := NewEnvelope(0, 0, 0, 0)
		return e
	}
	var env *Envelope
	for _, f := range ff {
		if f.Geom == nil || f.Geom.Empty() {
			continue
		}
		fe := f.Geom.Envelope()
		if env == nil {
			env = fe
		} else {
			_ = env.ExpandToInclude(fe)
		}
	}
	if env == nil {
		e, _ := NewEnvelope(0, 0, 0, 0)
		return e
	}
	return env
}

func (l *Layer) GetFields(fieldName string) ([]any, error) {
	found := false
	for _, d := range l.FieldDefs {
		if d.Name == fieldName {
			found = true
			break
		}
	}
	if !found {
		return nil, newGDALException(fmt.Sprintf("invalid field name: %s", fieldName))
	}
	ff := l.filteredFeatures()
	out := make([]any, len(ff))
	for i, f := range ff {
		out[i] = f.values[fieldName]
	}
	return out, nil
}

func (l *Layer) GetGEOSGeoms() []*GEOSGeometry {
	ff := l.filteredFeatures()
	out := make([]*GEOSGeometry, 0, len(ff))
	for _, f := range ff {
		if f.Geom != nil {
			out = append(out, f.Geom.GEOS())
		} else {
			out = append(out, nil)
		}
	}
	return out
}

func (l *Layer) GetOGRGeoms() []*OGRGeometry {
	ff := l.filteredFeatures()
	out := make([]*OGRGeometry, 0, len(ff))
	for _, f := range ff {
		if f.Geom != nil {
			out = append(out, f.Geom.Clone())
		} else {
			out = append(out, nil)
		}
	}
	return out
}

func (l *Layer) SpatialFilter() *OGRGeometry { return l.spatialFilter }

func (l *Layer) SetSpatialFilter(filter any) error {
	if filter == nil {
		l.spatialFilter = nil
		return nil
	}
	switch v := filter.(type) {
	case *OGRGeometry:
		l.spatialFilter = v.Clone()
		return nil
	case [4]float64:
		l.spatialFilter = PolygonFromBBox(v[0], v[1], v[2], v[3]).OGR()
		return nil
	case []float64:
		if len(v) != 4 {
			return fmt.Errorf("ValueError: spatial_filter tuple/list must have 4 elements")
		}
		l.spatialFilter = PolygonFromBBox(v[0], v[1], v[2], v[3]).OGR()
		return nil
	default:
		return fmt.Errorf("TypeError: spatial_filter must be OGRGeometry or 4-tuple, got %T", filter)
	}
}

// DataSource mirrors django.contrib.gis.gdal.DataSource.
type DataSource struct {
	Name     string
	Driver   *Driver
	Layers   []*Layer
	Encoding string
}

// OpenDataSource opens a Shapefile (.shp), dBASE (.dbf), GeoJSON (.geojson/.json), or OGR VRT (.vrt).
func OpenDataSource(path string, encoding ...string) (*DataSource, error) {
	enc := "utf-8"
	if len(encoding) > 0 && encoding[0] != "" {
		enc = strings.ToLower(strings.TrimSpace(encoding[0]))
		if !isSupportedEncoding(enc) {
			return nil, fmt.Errorf("LookupError: unknown encoding: %s", encoding[0])
		}
	}
	if _, err := os.Stat(path); err != nil {
		return nil, newGDALException(fmt.Sprintf("Could not open the datasource at %q: %v", path, err))
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".shp":
		return openShapefileDS(path, enc)
	case ".dbf":
		return openDBFOnlyDS(path, enc)
	case ".geojson", ".json":
		return openGeoJSONDS(path)
	case ".vrt":
		return openVRTDS(path)
	default:
		return nil, newGDALException(fmt.Sprintf("Unsupported DataSource format %q", path))
	}
}

func isSupportedEncoding(enc string) bool {
	switch strings.ToLower(strings.ReplaceAll(enc, "-", "")) {
	case "utf8", "ascii", "latin1", "iso88591", "cp1252", "windows1252":
		return true
	}
	return false
}

func (ds *DataSource) Len() int { return len(ds.Layers) }

func (ds *DataSource) Layer(key any) (*Layer, error) {
	switch k := key.(type) {
	case int:
		if k < 0 || k >= len(ds.Layers) {
			return nil, fmt.Errorf("IndexError: Index out of range when accessing layers in a datasource: %d.", k)
		}
		return ds.Layers[k], nil
	case string:
		for _, l := range ds.Layers {
			if l.Name == k {
				return l, nil
			}
		}
		return nil, fmt.Errorf("IndexError: Invalid OGR layer name given: %s.", k)
	default:
		return nil, fmt.Errorf("TypeError: invalid layer key %T", key)
	}
}

// --- ESRI Shapefile + DBF Reader ---

func openShapefileDS(shpPath, enc string) (*DataSource, error) {
	shpBytes, err := os.ReadFile(shpPath)
	if err != nil {
		return nil, newGDALException(err.Error())
	}
	if len(shpBytes) < 100 {
		return nil, newGDALException("invalid shapefile header")
	}
	fileCode := binary.BigEndian.Uint32(shpBytes[0:4])
	if fileCode != 9994 {
		return nil, newGDALException("invalid shapefile magic number")
	}
	shpType := int(binary.LittleEndian.Uint32(shpBytes[32:36]))

	var geoms []*OGRGeometry
	pos := 100
	for pos+8 <= len(shpBytes) {
		_ = binary.BigEndian.Uint32(shpBytes[pos : pos+4]) // recNum
		contentLenWords := int(binary.BigEndian.Uint32(shpBytes[pos+4 : pos+8]))
		pos += 8
		contentBytes := contentLenWords * 2
		if pos+contentBytes > len(shpBytes) {
			break
		}
		rec := shpBytes[pos : pos+contentBytes]
		pos += contentBytes
		g, gErr := parseShpRecord(rec)
		if gErr != nil {
			return nil, gErr
		}
		geoms = append(geoms, g)
	}

	base := strings.TrimSuffix(shpPath, filepath.Ext(shpPath))
	var srs *SpatialReference
	if prjBytes, err := os.ReadFile(base + ".prj"); err == nil {
		if parsedSRS, sErr := NewSpatialReference(string(prjBytes)); sErr == nil {
			srs = parsedSRS
		}
	}

	var fieldDefs []OGRFieldDefn
	var attrRows []map[string]any
	if dbfBytes, err := os.ReadFile(base + ".dbf"); err == nil {
		fieldDefs, attrRows, err = parseDBF(dbfBytes, enc)
		if err != nil {
			return nil, err
		}
	}

	layerGeomType := shpTypeToOGRType(shpType)
	fieldOrder := make([]string, len(fieldDefs))
	for i, d := range fieldDefs {
		fieldOrder[i] = d.Name
	}
	features := make([]*Feature, len(geoms))
	for i, g := range geoms {
		if g != nil && srs != nil {
			g.SetSRS(srs.Clone())
		}
		vals := map[string]any{}
		if i < len(attrRows) {
			vals = attrRows[i]
		}
		features[i] = &Feature{
			FID:        i,
			Geom:       g,
			fieldDefs:  fieldDefs,
			values:     vals,
			fieldOrder: fieldOrder,
		}
	}

	layerName := strings.TrimSuffix(filepath.Base(shpPath), filepath.Ext(shpPath))
	drv, _ := NewDriver("ESRI Shapefile")
	return &DataSource{
		Name:     shpPath,
		Driver:   drv,
		Encoding: enc,
		Layers: []*Layer{
			{
				Name:      layerName,
				SRS:       srs,
				GeomType:  layerGeomType,
				FieldDefs: fieldDefs,
				features:  features,
			},
		},
	}, nil
}

func openDBFOnlyDS(dbfPath, enc string) (*DataSource, error) {
	dbfBytes, err := os.ReadFile(dbfPath)
	if err != nil {
		return nil, newGDALException(err.Error())
	}
	fieldDefs, attrRows, err := parseDBF(dbfBytes, enc)
	if err != nil {
		return nil, err
	}
	fieldOrder := make([]string, len(fieldDefs))
	for i, d := range fieldDefs {
		fieldOrder[i] = d.Name
	}
	features := make([]*Feature, len(attrRows))
	for i, row := range attrRows {
		features[i] = &Feature{
			FID:        i,
			fieldDefs:  fieldDefs,
			values:     row,
			fieldOrder: fieldOrder,
		}
	}
	layerName := strings.TrimSuffix(filepath.Base(dbfPath), filepath.Ext(dbfPath))
	drv, _ := NewDriver("ESRI Shapefile")
	return &DataSource{
		Name:     dbfPath,
		Driver:   drv,
		Encoding: enc,
		Layers: []*Layer{
			{
				Name:      layerName,
				GeomType:  OGRGeomType{Num: 100, Name: "None"},
				FieldDefs: fieldDefs,
				features:  features,
			},
		},
	}, nil
}

func shpTypeToOGRType(shpType int) OGRGeomType {
	switch shpType {
	case 0:
		return OGRGeomType{Num: 100, Name: "None"}
	case 1:
		return OGRGeomType{Num: 1, Name: "Point"}
	case 3:
		return OGRGeomType{Num: 2, Name: "LineString"}
	case 5:
		return OGRGeomType{Num: 3, Name: "Polygon"}
	case 8:
		return OGRGeomType{Num: 4, Name: "MultiPoint"}
	case 11, 21:
		gt, _ := NewOGRGeomType(WKB25Bit + 1)
		return gt
	case 13, 23:
		gt, _ := NewOGRGeomType(WKB25Bit + 2)
		return gt
	case 15, 25:
		gt, _ := NewOGRGeomType(WKB25Bit + 3)
		return gt
	case 18, 28:
		gt, _ := NewOGRGeomType(WKB25Bit + 4)
		return gt
	default:
		return OGRGeomType{Num: 0, Name: "Unknown"}
	}
}

func parseShpRecord(rec []byte) (*OGRGeometry, error) {
	if len(rec) < 4 {
		return nil, newGDALException("truncated shapefile record")
	}
	recType := int(binary.LittleEndian.Uint32(rec[0:4]))
	readF64 := func(off int) float64 {
		return math.Float64frombits(binary.LittleEndian.Uint64(rec[off : off+8]))
	}
	switch recType {
	case 0: // Null Shape -> Empty Point
		return MustPoint().OGR(), nil
	case 1, 21: // Point / PointM
		if len(rec) < 20 {
			return nil, newGDALException("truncated Point record")
		}
		x, y := readF64(4), readF64(12)
		return MustPoint(x, y).OGR(), nil
	case 11: // PointZ
		if len(rec) < 28 {
			return nil, newGDALException("truncated PointZ record")
		}
		x, y, z := readF64(4), readF64(12), readF64(20)
		return MustPoint(x, y, z).OGR(), nil
	case 3, 13, 23: // PolyLine / PolyLineZ / PolyLineM
		return parseShpPolyLine(rec, recType == 13)
	case 5, 15, 25: // Polygon / PolygonZ / PolygonM
		return parseShpPolygon(rec, recType == 15)
	case 8, 18, 28: // MultiPoint
		if len(rec) < 40 {
			return nil, newGDALException("truncated MultiPoint record")
		}
		nPts := int(binary.LittleEndian.Uint32(rec[36:40]))
		pts := make([]*GEOSGeometry, nPts)
		off := 40
		for i := 0; i < nPts; i++ {
			pts[i] = MustPoint(readF64(off), readF64(off+8))
			off += 16
		}
		mp, _ := NewMultiPoint(pts...)
		return mp.OGR(), nil
	default:
		return nil, newGDALException(fmt.Sprintf("unsupported shapefile geometry type %d", recType))
	}
}

func parseShpPartsAndPoints(rec []byte, hasZ bool) ([][]Coord, error) {
	if len(rec) < 44 {
		return nil, newGDALException("truncated shapefile poly record")
	}
	nParts := int(binary.LittleEndian.Uint32(rec[36:40]))
	nPoints := int(binary.LittleEndian.Uint32(rec[40:44]))
	partsOff := 44
	ptsOff := partsOff + 4*nParts
	zOff := ptsOff + 16*nPoints + 16 // skip Zmin, Zmax
	if ptsOff+16*nPoints > len(rec) {
		return nil, newGDALException("truncated shapefile points")
	}
	parts := make([]int, nParts)
	for i := 0; i < nParts; i++ {
		parts[i] = int(binary.LittleEndian.Uint32(rec[partsOff+i*4 : partsOff+i*4+4]))
	}
	readF64 := func(off int) float64 {
		return math.Float64frombits(binary.LittleEndian.Uint64(rec[off : off+8]))
	}
	allPts := make([]Coord, nPoints)
	for i := 0; i < nPoints; i++ {
		c := Coord{X: readF64(ptsOff + i*16), Y: readF64(ptsOff + i*16 + 8)}
		if hasZ && zOff+nPoints*8 <= len(rec) {
			c.Z = readF64(zOff + i*8)
			c.HasZ = true
		}
		allPts[i] = c
	}
	out := make([][]Coord, nParts)
	for i := 0; i < nParts; i++ {
		start := parts[i]
		end := nPoints
		if i+1 < nParts {
			end = parts[i+1]
		}
		out[i] = allPts[start:end]
	}
	return out, nil
}

func parseShpPolyLine(rec []byte, hasZ bool) (*OGRGeometry, error) {
	rings, err := parseShpPartsAndPoints(rec, hasZ)
	if err != nil {
		return nil, err
	}
	if len(rings) == 1 {
		ls, err := NewLineString(rings[0])
		if err != nil {
			return nil, err
		}
		og := ls.OGR()
		og.is3D = hasZ
		return og, nil
	}
	lines := make([]*GEOSGeometry, len(rings))
	for i, r := range rings {
		ls, err := NewLineString(r)
		if err != nil {
			return nil, err
		}
		lines[i] = ls
	}
	mls, err := NewMultiLineString(lines...)
	if err != nil {
		return nil, err
	}
	og := mls.OGR()
	og.is3D = hasZ
	return og, nil
}

func parseShpPolygon(rec []byte, hasZ bool) (*OGRGeometry, error) {
	parts, err := parseShpPartsAndPoints(rec, hasZ)
	if err != nil {
		return nil, err
	}
	// In Shapefiles, CW rings (signed area < 0) are exterior shells, CCW rings (signed area > 0) are holes.
	type ringItem struct {
		coords []Coord
		isHole bool
	}
	var items []ringItem
	for _, p := range parts {
		if len(p) < 3 {
			continue
		}
		sa := ringSignedArea(p)
		items = append(items, ringItem{coords: p, isHole: sa > 0})
	}
	var shells [][][]Coord
	var holes [][]Coord
	for _, it := range items {
		if !it.isHole {
			shells = append(shells, [][]Coord{it.coords})
		} else {
			holes = append(holes, it.coords)
		}
	}
	if len(shells) == 0 && len(items) > 0 {
		// Fallback if ring orientation was reversed
		for _, it := range items {
			shells = append(shells, [][]Coord{it.coords})
		}
		holes = nil
	}
	for _, h := range holes {
		hp := pt2{h[0].X, h[0].Y}
		best := -1
		bestArea := math.Inf(1)
		for si, sh := range shells {
			if pointInRing(hp, sh[0]) >= 0 {
				a := math.Abs(ringSignedArea(sh[0]))
				if a < bestArea {
					bestArea = a
					best = si
				}
			}
		}
		if best >= 0 {
			shells[best] = append(shells[best], h)
		}
	}
	if len(shells) == 1 {
		rings := make([]*GEOSGeometry, len(shells[0]))
		for i, rc := range shells[0] {
			lr, _ := NewLinearRing(rc)
			rings[i] = lr
		}
		poly, _ := NewPolygon(rings...)
		og := poly.OGR()
		og.is3D = hasZ
		return og, nil
	}
	polys := make([]*GEOSGeometry, len(shells))
	for pi, sh := range shells {
		rings := make([]*GEOSGeometry, len(sh))
		for i, rc := range sh {
			lr, _ := NewLinearRing(rc)
			rings[i] = lr
		}
		polys[pi], _ = NewPolygon(rings...)
	}
	mp, _ := NewMultiPolygon(polys...)
	og := mp.OGR()
	og.is3D = hasZ
	return og, nil
}

func parseDBF(data []byte, enc string) ([]OGRFieldDefn, []map[string]any, error) {
	if len(data) < 32 {
		return nil, nil, newGDALException("invalid DBF header")
	}
	numRecords := int(binary.LittleEndian.Uint32(data[4:8]))
	headerLen := int(binary.LittleEndian.Uint16(data[8:10]))
	recLen := int(binary.LittleEndian.Uint16(data[10:12]))

	type dbfCol struct {
		name      string
		typ       byte
		length    int
		decimals  int
		oft       OFTType
	}
	var cols []dbfCol
	pos := 32
	for pos+32 <= headerLen && pos < len(data) && data[pos] != 0x0D {
		rawName := data[pos : pos+11]
		if idx := bytes.IndexByte(rawName, 0); idx >= 0 {
			rawName = rawName[:idx]
		}
		name := string(rawName)
		ftype := data[pos+11]
		flen := int(data[pos+16])
		fdec := int(data[pos+17])
		var oft OFTType
		switch ftype {
		case 'N', 'F':
			if fdec == 0 {
				if flen > 9 {
					oft = OFTInteger64
				} else {
					oft = OFTInteger
				}
			} else {
				oft = OFTReal
			}
		case 'D':
			oft = OFTDate
		case 'L':
			oft = OFTInteger
		default:
			oft = OFTString
		}
		cols = append(cols, dbfCol{name: name, typ: ftype, length: flen, decimals: fdec, oft: oft})
		pos += 32
	}

	fieldDefs := make([]OGRFieldDefn, len(cols))
	for i, c := range cols {
		fieldDefs[i] = OGRFieldDefn{Name: c.name, Type: c.oft, Width: c.length, Precision: c.decimals}
	}

	rows := make([]map[string]any, 0, numRecords)
	recOff := headerLen
	for r := 0; r < numRecords && recOff+recLen <= len(data); r++ {
		rec := data[recOff : recOff+recLen]
		recOff += recLen
		if rec[0] == '*' {
			continue // deleted record
		}
		row := make(map[string]any, len(cols))
		colOff := 1
		for _, c := range cols {
			if colOff+c.length > len(rec) {
				break
			}
			raw := rec[colOff : colOff+c.length]
			colOff += c.length
			strVal := strings.TrimSpace(decodeDBFBytes(raw, enc))
			switch c.typ {
			case 'N', 'F':
				if strVal == "" {
					row[c.name] = nil
				} else if c.decimals == 0 {
					if iv, err := strconv.ParseInt(strVal, 10, 64); err == nil {
						row[c.name] = int(iv)
						if c.oft == OFTInteger64 || iv > math.MaxInt32 || iv < math.MinInt32 {
							row[c.name] = iv
						}
					} else if fv, err := strconv.ParseFloat(strVal, 64); err == nil {
						row[c.name] = int64(fv)
					}
				} else {
					if fv, err := strconv.ParseFloat(strVal, 64); err == nil {
						row[c.name] = fv
					}
				}
			case 'D':
				if len(strVal) == 8 {
					if dt, err := time.Parse("20060102", strVal); err == nil {
						row[c.name] = dt
					} else {
						row[c.name] = nil
					}
				} else {
					row[c.name] = nil
				}
			case 'L':
				switch strings.ToUpper(strVal) {
				case "T", "Y", "1":
					row[c.name] = 1
				case "F", "N", "0":
					row[c.name] = 0
				default:
					row[c.name] = nil
				}
			default:
				row[c.name] = strings.TrimRight(decodeDBFBytes(raw, enc), " \x00")
			}
		}
		rows = append(rows, row)
	}
	return fieldDefs, rows, nil
}

func decodeDBFBytes(b []byte, enc string) string {
	// For latin1 / cp1252, convert bytes > 0x7f to UTF-8 runes directly
	norm := strings.ToLower(strings.ReplaceAll(enc, "-", ""))
	if norm == "latin1" || norm == "iso88591" || norm == "cp1252" || norm == "windows1252" {
		runes := make([]rune, len(b))
		for i, c := range b {
			runes[i] = rune(c)
		}
		return string(runes)
	}
	return string(b)
}

// --- GeoJSON DataSource Reader ---

func openGeoJSONDS(path string) (*DataSource, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, newGDALException(err.Error())
	}
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, newGDALException("invalid GeoJSON: " + err.Error())
	}
	featsRaw, _ := doc["features"].([]any)
	// Preserve property key discovery order from non-null values
	var fieldOrder []string
	fieldSeen := map[string]OFTType{}
	for _, fr := range featsRaw {
		fm, ok := fr.(map[string]any)
		if !ok {
			continue
		}
		props, _ := fm["properties"].(map[string]any)
		for k, v := range props {
			if _, exists := fieldSeen[k]; !exists {
				fieldOrder = append(fieldOrder, k)
				fieldSeen[k] = inferGeoJSONFieldType(v)
			} else if fieldSeen[k] == OFTString && v != nil {
				fieldSeen[k] = inferGeoJSONFieldType(v)
			}
		}
	}
	fieldDefs := make([]OGRFieldDefn, len(fieldOrder))
	for i, name := range fieldOrder {
		fieldDefs[i] = OGRFieldDefn{Name: name, Type: fieldSeen[name]}
	}

	srs, _ := NewSpatialReference(4326)
	var features []*Feature
	var layerGeomType OGRGeomType
	for idx, fr := range featsRaw {
		fm, ok := fr.(map[string]any)
		if !ok {
			continue
		}
		var og *OGRGeometry
		if gMap, ok := fm["geometry"].(map[string]any); ok {
			if geosG, gErr := geoJSONMapToGEOS(gMap, MaxGeomCollections, 0); gErr == nil {
				og = geosG.OGR()
				og.SetSRS(srs.Clone())
				if layerGeomType.Num == 0 {
					layerGeomType = og.GeomType()
				}
			}
		}
		props, _ := fm["properties"].(map[string]any)
		vals := make(map[string]any, len(fieldDefs))
		for _, def := range fieldDefs {
			rawVal := props[def.Name]
			vals[def.Name] = convertGeoJSONProp(rawVal, def.Type)
		}
		features = append(features, &Feature{
			FID:        idx,
			Geom:       og,
			fieldDefs:  fieldDefs,
			values:     vals,
			fieldOrder: fieldOrder,
		})
	}
	layerName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	drv, _ := NewDriver("GeoJSON")
	return &DataSource{
		Name:   path,
		Driver: drv,
		Layers: []*Layer{
			{
				Name:      layerName,
				SRS:       srs,
				GeomType:  layerGeomType,
				FieldDefs: fieldDefs,
				features:  features,
			},
		},
	}, nil
}

func inferGeoJSONFieldType(v any) OFTType {
	switch x := v.(type) {
	case bool:
		return OFTInteger
	case json.Number:
		s := x.String()
		if strings.ContainsAny(s, ".eE") {
			return OFTReal
		}
		return OFTInteger
	case float64:
		return OFTReal
	case string:
		if _, err := time.Parse("2006-01-02T15:04:05", x); err == nil {
			return OFTDateTime
		}
		if _, err := time.Parse(time.RFC3339, x); err == nil {
			return OFTDateTime
		}
		return OFTString
	default:
		return OFTString
	}
}

func convertGeoJSONProp(v any, oft OFTType) any {
	if v == nil {
		return nil
	}
	switch oft {
	case OFTInteger:
		switch x := v.(type) {
		case bool:
			if x {
				return 1
			}
			return 0
		case json.Number:
			if iv, err := x.Int64(); err == nil {
				return int(iv)
			}
		case float64:
			return int(x)
		}
	case OFTReal:
		switch x := v.(type) {
		case json.Number:
			if fv, err := x.Float64(); err == nil {
				return fv
			}
		case float64:
			return x
		}
	case OFTDateTime:
		if s, ok := v.(string); ok {
			for _, layout := range []string{"2006-01-02T15:04:05", time.RFC3339} {
				if dt, err := time.Parse(layout, s); err == nil {
					return dt
				}
			}
			return s
		}
	}
	return fmt.Sprint(v)
}

// --- OGR VRT + CSV Reader ---

func openVRTDS(vrtPath string) (*DataSource, error) {
	xmlBytes, err := os.ReadFile(vrtPath)
	if err != nil {
		return nil, newGDALException(err.Error())
	}
	type vrtGeomField struct {
		Encoding string `xml:"encoding,attr"`
		X        string `xml:"x,attr"`
		Y        string `xml:"y,attr"`
		Z        string `xml:"z,attr"`
	}
	type vrtSrcDS struct {
		Relative string `xml:"relativeToVRT,attr"`
		Path     string `xml:",chardata"`
	}
	type vrtLayer struct {
		Name         string       `xml:"name,attr"`
		Src          vrtSrcDS     `xml:"SrcDataSource"`
		GeometryType string       `xml:"GeometryType"`
		GeomField    vrtGeomField `xml:"GeometryField"`
	}
	type vrtDoc struct {
		Layer vrtLayer `xml:"OGRVRTLayer"`
	}
	var doc vrtDoc
	if err := xml.Unmarshal(xmlBytes, &doc); err != nil {
		return nil, newGDALException("invalid VRT XML: " + err.Error())
	}
	csvPath := strings.TrimSpace(doc.Layer.Src.Path)
	if doc.Layer.Src.Relative == "1" || !filepath.IsAbs(csvPath) {
		csvPath = filepath.Join(filepath.Dir(vrtPath), csvPath)
	}
	f, err := os.Open(csvPath)
	if err != nil {
		return nil, newGDALException("failed to open VRT CSV source: " + err.Error())
	}
	defer f.Close()
	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil || len(records) == 0 {
		return nil, newGDALException("failed to read VRT CSV")
	}
	header := records[0]
	colIdx := map[string]int{}
	fieldDefs := make([]OGRFieldDefn, len(header))
	for i, h := range header {
		colIdx[h] = i
		fieldDefs[i] = OGRFieldDefn{Name: h, Type: OFTString}
	}
	xCol, xOK := colIdx[doc.Layer.GeomField.X]
	yCol, yOK := colIdx[doc.Layer.GeomField.Y]
	zCol, zOK := colIdx[doc.Layer.GeomField.Z]

	hasZ := zOK || strings.Contains(doc.Layer.GeometryType, "25D")
	gt, _ := NewOGRGeomType("Point")
	if hasZ {
		gt, _ = NewOGRGeomType("Point25D")
	}

	features := make([]*Feature, 0, len(records)-1)
	for rowIdx, rec := range records[1:] {
		vals := make(map[string]any, len(header))
		for i, h := range header {
			if i < len(rec) {
				vals[h] = rec[i]
			}
		}
		var og *OGRGeometry
		if xOK && yOK && xCol < len(rec) && yCol < len(rec) {
			xv, _ := strconv.ParseFloat(rec[xCol], 64)
			yv, _ := strconv.ParseFloat(rec[yCol], 64)
			if zOK && zCol < len(rec) {
				zv, _ := strconv.ParseFloat(rec[zCol], 64)
				og = MustPoint(xv, yv, zv).OGR()
				og.is3D = true
			} else {
				og = MustPoint(xv, yv).OGR()
			}
		}
		features = append(features, &Feature{
			FID:        rowIdx + 1, // VRT CSV FIDs are 1-based!
			Geom:       og,
			fieldDefs:  fieldDefs,
			values:     vals,
			fieldOrder: header,
		})
	}
	layerName := doc.Layer.Name
	if layerName == "" {
		layerName = strings.TrimSuffix(filepath.Base(vrtPath), filepath.Ext(vrtPath))
	}
	drv, _ := NewDriver("OGR_VRT")
	return &DataSource{
		Name:   vrtPath,
		Driver: drv,
		Layers: []*Layer{
			{
				Name:      layerName,
				GeomType:  gt,
				FieldDefs: fieldDefs,
				features:  features,
			},
		},
	}, nil
}

// Helper for reading files inside zip if needed
func readZipMember(zipPath, inner string) ([]byte, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if zf.Name == inner {
			rc, err := zf.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("file %q not found in zip %q", inner, zipPath)
}
