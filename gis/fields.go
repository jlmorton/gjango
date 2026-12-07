package gis

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

// SpatialFieldOption configures a BaseSpatialField / GeometryField / RasterField.
type SpatialFieldOption func(*BaseSpatialField)

// WithSRID sets the Spatial Reference System Identifier (default 4326).
func WithSRID(srid int) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.srid = srid
	}
}

// WithSpatialIndex controls whether a spatial index is created (default true).
func WithSpatialIndex(enabled bool) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.spatialIndex = enabled
	}
}

// WithDim sets the coordinate dimension (2 or 3, default 2).
func WithDim(dim int) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.dim = dim
	}
}

// WithGeography toggles PostGIS geography mode (default false).
func WithGeography(enabled bool) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.geography = enabled
	}
}

// WithExtent sets the Oracle / spatial extent 4-tuple (default {-180, -90, 180, 90}).
func WithExtent(extent [4]float64) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.extent = extent
	}
}

// WithTolerance sets the tolerance (default 0.05).
func WithTolerance(tol float64) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.tolerance = tol
	}
}

// WithFieldMaxGeomCollections sets the nested GeometryCollection safety limit on a spatial field.
func WithFieldMaxGeomCollections(n int) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		f.maxGeomCollections = n
	}
}

// WithBaseFieldOpts applies standard orm.FieldOption options to a spatial field.
func WithBaseFieldOpts(opts ...orm.FieldOption) SpatialFieldOption {
	return func(f *BaseSpatialField) {
		for _, opt := range opts {
			if opt != nil {
				opt(&f.BaseField)
			}
		}
	}
}

// SpatialField is implemented by all GeoDjango model fields.
type SpatialField interface {
	orm.Field
	SRID() int
	Dim() int
	Geography() bool
	SpatialIndex() bool
	GeomType() string
	UnitsName(b backend.Backend) string
	Units(b backend.Backend) float64
	Geodetic(b backend.Backend) bool
	Spheroid(b backend.Backend) string
	GetSRID(obj any) int
}

// BaseSpatialField implements orm.Field for GeoDjango geometry and raster fields.
type BaseSpatialField struct {
	orm.BaseField
	internalType       string
	geomType           string
	srid               int
	spatialIndex       bool
	dim                int
	geography          bool
	extent             [4]float64
	tolerance          float64
	maxGeomCollections int
}

func newSpatialField(name, internalType, geomType string, opts ...any) *BaseSpatialField {
	var baseOpts []orm.FieldOption
	var spatialOpts []SpatialFieldOption
	for _, opt := range opts {
		switch o := opt.(type) {
		case orm.FieldOption:
			if o != nil {
				baseOpts = append(baseOpts, o)
			}
		case SpatialFieldOption:
			if o != nil {
				spatialOpts = append(spatialOpts, o)
			}
		}
	}
	f := &BaseSpatialField{
		BaseField:          orm.NewBaseField(name, baseOpts...),
		internalType:       internalType,
		geomType:           geomType,
		srid:               4326,
		spatialIndex:       true,
		dim:                2,
		geography:          false,
		extent:             [4]float64{-180.0, -90.0, 180.0, 90.0},
		tolerance:          0.05,
		maxGeomCollections: MaxGeomCollections,
	}
	for _, so := range spatialOpts {
		so(f)
	}
	return f
}

// GeometryField constructs a GeometryField matching django.contrib.gis.db.models.GeometryField.
func GeometryField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "GeometryField", "GEOMETRY", opts...)
}

// PointField constructs a PointField matching django.contrib.gis.db.models.PointField.
func PointField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "PointField", "POINT", opts...)
}

// LineStringField constructs a LineStringField.
func LineStringField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "LineStringField", "LINESTRING", opts...)
}

// PolygonField constructs a PolygonField.
func PolygonField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "PolygonField", "POLYGON", opts...)
}

// MultiPointField constructs a MultiPointField.
func MultiPointField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "MultiPointField", "MULTIPOINT", opts...)
}

// MultiLineStringField constructs a MultiLineStringField.
func MultiLineStringField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "MultiLineStringField", "MULTILINESTRING", opts...)
}

// MultiPolygonField constructs a MultiPolygonField.
func MultiPolygonField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "MultiPolygonField", "MULTIPOLYGON", opts...)
}

// GeometryCollectionField constructs a GeometryCollectionField.
func GeometryCollectionField(name string, opts ...any) *BaseSpatialField {
	return newSpatialField(name, "GeometryCollectionField", "GEOMETRYCOLLECTION", opts...)
}

// RasterField constructs a RasterField matching django.contrib.gis.db.models.RasterField.
func RasterField(name string, opts ...any) *BaseSpatialField {
	// Django RasterField defaults editable=False unless overridden.
	allOpts := append([]any{orm.WithEditable(false)}, opts...)
	f := newSpatialField(name, "RasterField", "RASTER", allOpts...)
	return f
}

func (f *BaseSpatialField) InternalType() string { return f.internalType }
func (f *BaseSpatialField) GeomType() string     { return f.geomType }
func (f *BaseSpatialField) SRID() int            { return f.srid }
func (f *BaseSpatialField) Dim() int             { return f.dim }
func (f *BaseSpatialField) Geography() bool      { return f.geography }
func (f *BaseSpatialField) SpatialIndex() bool   { return f.spatialIndex }
func (f *BaseSpatialField) Extent() [4]float64   { return f.extent }
func (f *BaseSpatialField) Tolerance() float64   { return f.tolerance }
func (f *BaseSpatialField) MaxGeomCollections() int {
	return f.maxGeomCollections
}

func (f *BaseSpatialField) Units(b backend.Backend) float64 {
	info, err := GetSRIDInfo(f.srid, b)
	if err != nil {
		return 0
	}
	return info.Units
}

func (f *BaseSpatialField) UnitsName(b backend.Backend) string {
	info, err := GetSRIDInfo(f.srid, b)
	if err != nil {
		return ""
	}
	return info.UnitsName
}

func (f *BaseSpatialField) GetCol(alias string) *orm.Col {
	return orm.NewCol(alias, f, f)
}

func (f *BaseSpatialField) PreSave(model orm.Model, add bool) (any, error) {
	return f.BaseField.PreSaveValue(model, add)
}

func (f *BaseSpatialField) Spheroid(b backend.Backend) string {
	info, err := GetSRIDInfo(f.srid, b)
	if err != nil {
		return ""
	}
	return info.Spheroid
}

func (f *BaseSpatialField) Geodetic(b backend.Backend) bool {
	if f.geography {
		return true
	}
	info, err := GetSRIDInfo(f.srid, b)
	if err != nil {
		return false
	}
	return info.Geodetic
}

func (f *BaseSpatialField) GetSRID(obj any) int {
	switch v := obj.(type) {
	case *GEOSGeometry:
		if v == nil || !v.HasSRID() || f.srid == -1 {
			return f.srid
		}
		if s := v.SRID(); s == -1 && f.srid != -1 {
			return f.srid
		} else if s != 0 {
			return s
		}
		return f.srid
	case *GDALRaster:
		if v == nil {
			return f.srid
		}
		s := v.SRID()
		if s <= 0 || f.srid == -1 {
			return f.srid
		}
		return s
	}
	return f.srid
}

func (f *BaseSpatialField) DBType(b backend.Backend) string {
	// Store portable EWKT/WKB Raster representations in TEXT so CRUD, fixtures,
	// migrations, and pure-Go spatial SQL scalar functions work uniformly on
	// SQLite3 and PostgreSQL without requiring native C PostGIS/SpatiaLite extensions.
	return "text"
}

func (f *BaseSpatialField) ColumnSpec(reg *orm.Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.BaseField.BuildColumnSpec(f, b)
	spec.Type = f.internalType
	spec.DBType = f.DBType(b)
	return spec, nil
}

func (f *BaseSpatialField) Clone() orm.Field {
	cp := *f
	return &cp
}

// Deconstruct returns field path, positional args, and keyword args matching Django's Field.deconstruct().
func (f *BaseSpatialField) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{}
	if f.IsNull() {
		kwargs["null"] = true
	}
	if f.IsBlank() {
		kwargs["blank"] = true
	}
	if f.IsUnique() {
		kwargs["unique"] = true
	}
	kwargs["srid"] = f.srid
	if !f.spatialIndex {
		kwargs["spatial_index"] = false
	}
	if f.internalType == "RasterField" {
		if f.IsEditable() {
			kwargs["editable"] = true
		}
	} else {
		if f.dim != 2 {
			kwargs["dim"] = f.dim
		}
		if f.geography {
			kwargs["geography"] = true
		}
		if f.extent != [4]float64{-180.0, -90.0, 180.0, 90.0} {
			kwargs["extent"] = f.extent
		}
		if f.tolerance != 0.05 {
			kwargs["tolerance"] = f.tolerance
		}
		if f.maxGeomCollections != MaxGeomCollections {
			kwargs["max_geom_collections"] = f.maxGeomCollections
		}
	}
	path := "django.contrib.gis.db.models.fields." + f.internalType
	return path, nil, kwargs
}

func (f *BaseSpatialField) GetPrepValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	if f.internalType == "RasterField" {
		switch x := val.(type) {
		case *GDALRaster:
			return x, nil
		case map[string]any:
			if drv, hasDrv := x["driver"].(string); hasDrv && drv != "" && !strings.EqualFold(drv, "MEM") {
				return nil, fmt.Errorf("%w: Only in-memory (MEM) data definitions can be assigned to RasterField (got: %q). Wrap the definition in GDALRaster() to use another driver.", ErrGDAL, drv)
			}
			r, err := NewGDALRaster(val)
			if err != nil {
				return nil, err
			}
			if r.SRID() <= 0 && f.srid > 0 {
				_ = r.SetSRID(f.srid)
			}
			return r, nil
		default:
			r, err := NewGDALRaster(val)
			if err != nil {
				return nil, err
			}
			if r.SRID() <= 0 && f.srid > 0 {
				_ = r.SetSRID(f.srid)
			}
			return r, nil
		}
	}

	var g *GEOSGeometry
	switch v := val.(type) {
	case *GEOSGeometry:
		if v == nil {
			return nil, nil
		}
		g = v.Clone()
	case *OGRGeometry:
		if v == nil {
			return nil, nil
		}
		g = v.GEOS()
		if g == nil {
			return nil, fmt.Errorf("failed converting OGRGeometry to GEOS")
		}
	case string, []byte:
		if f.internalType != "RasterField" {
			// Check for disallowed VSI/JSON raster payloads if byte or VSI path
			if s, ok := v.(string); ok && strings.HasPrefix(s, "/vsi") {
				return nil, fmt.Errorf("%w: disallowed raster lookup path %q", ErrDisallowedRaster, s)
			}
		}
		var err error
		g, err = NewGEOSGeometry(v, WithMaxGeomCollections(f.maxGeomCollections))
		if err != nil {
			return nil, err
		}
	default:
		if _, ok := val.(map[string]any); ok {
			return nil, fmt.Errorf("%w: disallowed raster lookup dict", ErrDisallowedRaster)
		}
		return nil, fmt.Errorf("Cannot use object with type %T for a spatial lookup parameter", val)
	}
	targetSRID := f.GetSRID(g)
	if g.SRID() <= 0 && targetSRID > 0 {
		g.SetSRID(targetSRID)
	}
	return g, nil
}

func checkRasterLookupValue(val any) error {
	switch v := val.(type) {
	case string:
		t := strings.TrimSpace(v)
		if strings.HasPrefix(t, "{") {
			return fmt.Errorf("%w: Disallowed raster lookup using JSON", ErrDisallowedRaster)
		}
		if strings.HasPrefix(t, "/vsi") {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(t), ".tif") || strings.Contains(t, string([]rune{'/'})) {
			return fmt.Errorf("%w: Disallowed raster file lookup %q", ErrDisallowedRaster, t)
		}
	case map[string]any:
		return fmt.Errorf("%w: Disallowed raster lookup using dict", ErrDisallowedRaster)
	case []byte:
		return fmt.Errorf("%w: Disallowed raster lookup using bytes", ErrDisallowedRaster)
	}
	return nil
}

func (f *BaseSpatialField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if val == nil {
		return nil, nil
	}
	if !prepared {
		var err error
		val, err = f.GetPrepValue(val)
		if err != nil {
			return nil, err
		}
		if val == nil {
			return nil, nil
		}
	}
	if f.internalType == "RasterField" {
		if r, ok := val.(*GDALRaster); ok {
			if f.srid > 0 && r.SRID() > 0 && r.SRID() != f.srid {
				if transformed, tErr := r.Transform(f.srid, "MEM", ""); tErr == nil {
					r = transformed
				}
			} else if r.SRID() <= 0 && f.srid > 0 {
				_ = r.SetSRID(f.srid)
			}
			return r.HexWKB(), nil
		}
		return val, nil
	}
	if g, ok := val.(*GEOSGeometry); ok {
		if g == nil {
			return nil, nil
		}
		if f.srid > 0 && g.HasSRID() && g.SRID() != f.srid {
			if transformed, err := g.Transform(f.srid, true); err == nil {
				g = transformed
			}
		} else if !g.HasSRID() && f.srid > 0 {
			g.SetSRID(f.srid)
		}
		return g.EWKT(), nil
	}
	return val, nil
}

func (f *BaseSpatialField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if expr, ok := val.(orm.Expression); ok {
		return expr, nil
	}
	return f.GetDBPrepValue(val, b, false)
}

func (f *BaseSpatialField) FromDBValue(val any, expr orm.Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if f.internalType == "RasterField" {
		if r, ok := val.(*GDALRaster); ok {
			return r, nil
		}
		s := asStringVal(val)
		if s == "" {
			return nil, nil
		}
		return NewGDALRaster(s)
	}
	if g, ok := val.(*GEOSGeometry); ok {
		return g, nil
	}
	s := asStringVal(val)
	if s == "" {
		return nil, nil
	}
	g, err := NewGEOSGeometry(s)
	if err != nil {
		return nil, err
	}
	if !g.HasSRID() && f.srid > 0 {
		g.SetSRID(f.srid)
	}
	return g, nil
}

// ToPython converts serialized fixture values into Go geometry/raster objects.
func (f *BaseSpatialField) ToPython(val any) (any, error) {
	return f.FromDBValue(val, nil, nil)
}

// ValueToStringVal formats a geometry or raster field value for ORM serializers / dumpdata.
func (f *BaseSpatialField) ValueToStringVal(val any) (string, bool) {
	if val == nil {
		return "", true
	}
	if f.internalType == "RasterField" {
		if r, ok := val.(*GDALRaster); ok {
			return r.HexWKB(), true
		}
		return asStringVal(val), true
	}
	if g, ok := val.(*GEOSGeometry); ok {
		if g == nil {
			return "", true
		}
		return g.EWKT(), true
	}
	return asStringVal(val), true
}

func (f *BaseSpatialField) GetLookup(name string) (orm.LookupConstructor, bool) {
	if f.internalType == "RasterField" {
		if ctor, ok := rasterLookups[name]; ok {
			return ctor, true
		}
		if name == "isnull" {
			return f.BaseField.DefaultLookupFor("TextField", name)
		}
		return nil, false
	}
	if ctor, ok := spatialLookups[name]; ok {
		return ctor, true
	}
	if name == "isnull" {
		return f.BaseField.DefaultLookupFor("TextField", name)
	}
	return f.BaseField.DefaultLookupFor(f.internalType, name)
}

func (f *BaseSpatialField) GetTransform(name string) (orm.TransformConstructor, bool) {
	if f.internalType == "RasterField" {
		if idx, err := parsePositiveInt(name); err == nil {
			return newRasterBandTransform(idx), true
		}
	}
	return f.BaseField.DefaultTransformFor(f.internalType, name)
}

func asStringVal(val any) string {
	switch v := val.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func parsePositiveInt(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	n := 0
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("not an integer")
		}
		n = n*10 + int(ch-'0')
	}
	return n, nil
}

// --- Conversion output fields (DistanceField, AreaField, ExtentField) ---

type DistanceField struct {
	*orm.FloatField
	GeoField orm.Field
}

func NewDistanceField(geoField orm.Field) *DistanceField {
	return &DistanceField{
		FloatField: orm.NewFloatField("distance"),
		GeoField:   geoField,
	}
}

func (d *DistanceField) InternalType() string { return "DistanceField" }
func (d *DistanceField) Clone() orm.Field {
	return &DistanceField{FloatField: d.FloatField.Clone().(*orm.FloatField), GeoField: d.GeoField}
}
func (d *DistanceField) GetPrepValue(val any) (any, error) {
	if dist, ok := val.(*Distance); ok {
		return dist, nil
	}
	return d.FloatField.GetPrepValue(val)
}
func (d *DistanceField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if val == nil {
		return nil, nil
	}
	if dist, ok := val.(*Distance); ok {
		att := getDistanceAttForField(d.GeoField, b)
		if att == "" {
			att = "m"
		}
		return dist.Get(att)
	}
	return d.FloatField.GetDBPrepValue(val, b, prepared)
}
func (d *DistanceField) FromDBValue(val any, expr orm.Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	fval, ok := floatFromAny(val)
	if !ok {
		return val, nil
	}
	att := getDistanceAttForField(d.GeoField, b)
	if att == "" {
		return fval, nil
	}
	return NewDistance(att, fval)
}

type AreaField struct {
	*orm.FloatField
	GeoField orm.Field
}

func NewAreaField(geoField orm.Field) *AreaField {
	return &AreaField{
		FloatField: orm.NewFloatField("area"),
		GeoField:   geoField,
	}
}

func (a *AreaField) InternalType() string { return "AreaField" }
func (a *AreaField) Clone() orm.Field {
	return &AreaField{FloatField: a.FloatField.Clone().(*orm.FloatField), GeoField: a.GeoField}
}
func (a *AreaField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if val == nil {
		return nil, nil
	}
	if ar, ok := val.(*Area); ok {
		att := getAreaAttForField(a.GeoField, b)
		if att == "" {
			att = "sq_m"
		}
		return ar.Get(att)
	}
	return a.FloatField.GetDBPrepValue(val, b, prepared)
}
func (a *AreaField) FromDBValue(val any, expr orm.Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	fval, ok := floatFromAny(val)
	if !ok {
		return val, nil
	}
	att := getAreaAttForField(a.GeoField, b)
	if att == "" {
		return fval, nil
	}
	return NewArea(att, fval)
}

type ExtentField struct {
	*orm.TextField
	Is3D bool
}

func NewExtentField(is3D bool) *ExtentField {
	return &ExtentField{
		TextField: orm.NewTextField("extent"),
		Is3D:      is3D,
	}
}

func (e *ExtentField) InternalType() string { return "ExtentField" }
func (e *ExtentField) Clone() orm.Field {
	return &ExtentField{TextField: e.TextField.Clone().(*orm.TextField), Is3D: e.Is3D}
}
func (e *ExtentField) FromDBValue(val any, expr orm.Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	s := asStringVal(val)
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	// Accept "BOX(xmin ymin,xmax ymax)" / "BOX3D(...)" / WKT Polygon / comma-separated floats
	if strings.HasPrefix(strings.ToUpper(s), "BOX") {
		idx := strings.IndexByte(s, '(')
		end := strings.LastIndexByte(s, ')')
		if idx >= 0 && end > idx {
			parts := strings.Split(s[idx+1:end], ",")
			if len(parts) == 2 {
				c1 := strings.Fields(strings.TrimSpace(parts[0]))
				c2 := strings.Fields(strings.TrimSpace(parts[1]))
				if len(c1) >= 2 && len(c2) >= 2 {
					var out []float64
					for _, tok := range c1 {
						v, _ := parseFloatStr(tok)
						out = append(out, v)
					}
					for _, tok := range c2 {
						v, _ := parseFloatStr(tok)
						out = append(out, v)
					}
					return out, nil
				}
			}
		}
	}
	if strings.Contains(s, ",") && !strings.ContainsAny(s, "()") {
		parts := strings.Split(s, ",")
		out := make([]float64, 0, len(parts))
		for _, p := range parts {
			if v, err := parseFloatStr(strings.TrimSpace(p)); err == nil {
				out = append(out, v)
			}
		}
		if len(out) == 4 || len(out) == 6 {
			return out, nil
		}
	}
	if g, err := NewGEOSGeometry(s); err == nil {
		if e.Is3D && g.HasZ() {
			ex := g.Extent3D()
			return ex, nil
		}
		ext := g.Extent()
		return []float64{ext[0], ext[1], ext[2], ext[3]}, nil
	}
	return val, nil
}

func getDistanceAttForField(f orm.Field, b backend.Backend) string {
	sf, ok := f.(SpatialField)
	if !ok || sf == nil {
		return ""
	}
	if sf.Geodetic(b) {
		return "m"
	}
	uName := sf.UnitsName(b)
	if uName == "" {
		return ""
	}
	att, err := DistanceUnitAttname(uName)
	if err != nil {
		return ""
	}
	return att
}

func getAreaAttForField(f orm.Field, b backend.Backend) string {
	uName := ""
	if sf, ok := f.(SpatialField); ok && sf != nil {
		if sf.Geodetic(b) {
			return "sq_m"
		}
		uName = sf.UnitsName(b)
	}
	if uName == "" {
		return ""
	}
	att, err := DistanceUnitAttname(uName)
	if err != nil {
		return ""
	}
	return "sq_" + att
}

func parseFloatStr(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}
