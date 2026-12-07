package gis

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

func toGeoExpr(arg any) orm.Expression {
	switch v := arg.(type) {
	case orm.Expression:
		return v
	case string:
		// If it parses cleanly as WKT/EWKT/GeoJSON geometry, treat as Value; otherwise field name F(v).
		t := strings.TrimSpace(v)
		upper := strings.ToUpper(t)
		if strings.HasPrefix(upper, "SRID=") ||
			strings.HasPrefix(upper, "POINT") ||
			strings.HasPrefix(upper, "LINESTRING") ||
			strings.HasPrefix(upper, "POLYGON") ||
			strings.HasPrefix(upper, "MULTIPOINT") ||
			strings.HasPrefix(upper, "MULTILINESTRING") ||
			strings.HasPrefix(upper, "MULTIPOLYGON") ||
			strings.HasPrefix(upper, "GEOMETRYCOLLECTION") ||
			strings.HasPrefix(t, "{") {
			if g, err := NewGEOSGeometry(t); err == nil {
				val := orm.NewValue(g.EWKT())
				val.OutputField = GeometryField("geom", WithSRID(g.SRID()))
				return val
			}
		}
		return orm.F(v)
	case *GEOSGeometry:
		val := orm.NewValue(v.EWKT())
		val.OutputField = GeometryField("geom", WithSRID(v.SRID()))
		return val
	case *OGRGeometry:
		if g := v.GEOS(); g != nil {
			val := orm.NewValue(g.EWKT())
			val.OutputField = GeometryField("geom", WithSRID(g.SRID()))
			return val
		}
		return orm.NewValue(v.EWKT())
	default:
		return orm.NewValue(arg)
	}
}

func firstSpatialField(f *orm.Func) SpatialField {
	for _, expr := range f.Expressions {
		if expr == nil {
			continue
		}
		if out, err := expr.GetOutputField(); err == nil && out != nil {
			if sf, ok := out.(SpatialField); ok {
				return sf
			}
		}
	}
	return nil
}

func requireGeometryField(f *orm.Func, idx int) (orm.Field, error) {
	if idx >= len(f.Expressions) || f.Expressions[idx] == nil {
		return nil, fmt.Errorf("%s requires a geometry expression argument", f.Function)
	}
	out, err := f.Expressions[idx].GetOutputField()
	if err != nil {
		return nil, err
	}
	if _, ok := out.(SpatialField); !ok {
		it := ""
		if out != nil {
			it = out.InternalType()
		}
		return nil, fmt.Errorf("TypeError: %s only accepts geometry fields, got %q", f.Function, it)
	}
	return out, nil
}

func resolveGeometryReturnField(f *orm.Func) (orm.Field, error) {
	sf := firstSpatialField(f)
	if sf == nil {
		return nil, fmt.Errorf("TypeError: %s requires at least one geometry expression", f.Function)
	}
	return GeometryField("geom", WithSRID(sf.SRID())), nil
}

func newGeoSQLFunc(fnName string, args []any, customSQL func(*orm.Func, *orm.SQLCompiler, backend.Backend) (string, []any, error), resolveOut func(*orm.Func) (orm.Field, error)) *orm.Func {
	exprs := make([]orm.Expression, len(args))
	for i, a := range args {
		exprs[i] = toGeoExpr(a)
	}
	return &orm.Func{
		Function:           fnName,
		Template:           "%(function)s(%(expressions)s)",
		ArgJoiner:          ", ",
		Expressions:        exprs,
		CustomSQL:          customSQL,
		ResolveOutputField: resolveOut,
	}
}

func compileArgSQL(e orm.Expression, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
	sqlStr, params, err := e.AsSQL(compiler, b)
	if err != nil {
		return "", nil, err
	}
	if b != nil && b.Vendor() == "postgresql" {
		if _, isVal := e.(*orm.Value); isVal {
			if out, oerr := e.GetOutputField(); oerr == nil && out != nil {
				if _, ok := out.(SpatialField); ok {
					sqlStr = fmt.Sprintf("ST_GeomFromEWKT(%s)", sqlStr)
				}
			}
		}
	}
	return sqlStr, params, nil
}

// --- Options structs for GIS functions ---

type AsGeoJSONOptions struct {
	Precision int
	BBox      bool
	CRS       bool
}

type AsGMLOptions struct {
	Version   int
	Precision int
}

type AsKMLOptions struct {
	Precision int
}

type AsSVGOptions struct {
	Relative  bool
	Precision any // int; string triggers TypeError matching Django test_assvg
}

type DistanceFuncOptions struct {
	Spheroid bool
}

type LengthFuncOptions struct {
	Spheroid bool
}

type BoundingCircleOptions struct {
	NumSeg int
}

// --- Constructors for all 36 Django GIS Functions ---

func AreaFunc(expr any) *orm.Func {
	return newGeoSQLFunc("Area", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		sf := firstSpatialField(f)
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_Area(%s)", argSQL), params, nil
		}
		if sf != nil && sf.Geodetic(b) {
			return fmt.Sprintf("geo_area_geodetic(%s)", argSQL), params, nil
		}
		return fmt.Sprintf("st_area(%s)", argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		out, err := requireGeometryField(f, 0)
		if err != nil {
			return nil, err
		}
		return NewAreaField(out), nil
	})
}

func AsGeoJSON(expr any, opts ...AsGeoJSONOptions) *orm.Func {
	o := AsGeoJSONOptions{Precision: 8}
	if len(opts) > 0 {
		o = opts[0]
		if o.Precision == 0 {
			o.Precision = 8
		}
	}
	return newGeoSQLFunc("AsGeoJSON", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		optBits := 0
		if o.BBox {
			optBits |= 1
		}
		if o.CRS {
			optBits |= 4
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_AsGeoJSON(%s, %d, %d)", argSQL, o.Precision, optBits), params, nil
		}
		return fmt.Sprintf("st_asgeojson(%s, %d, %d)", argSQL, o.Precision, optBits), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewTextField("geojson"), nil
	})
}

func AsGML(expr any, opts ...AsGMLOptions) *orm.Func {
	o := AsGMLOptions{Version: 2, Precision: 8}
	if len(opts) > 0 {
		if opts[0].Version != 0 {
			o.Version = opts[0].Version
		}
		if opts[0].Precision != 0 {
			o.Precision = opts[0].Precision
		}
	}
	return newGeoSQLFunc("AsGML", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_AsGML(%d, %s, %d)", o.Version, argSQL, o.Precision), params, nil
		}
		return fmt.Sprintf("st_asgml(%s, %d, %d)", argSQL, o.Version, o.Precision), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewTextField("gml"), nil
	})
}

func AsKML(expr any, opts ...AsKMLOptions) *orm.Func {
	o := AsKMLOptions{Precision: 8}
	if len(opts) > 0 && opts[0].Precision != 0 {
		o.Precision = opts[0].Precision
	}
	return newGeoSQLFunc("AsKML", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_AsKML(%s, %d)", argSQL, o.Precision), params, nil
		}
		return fmt.Sprintf("st_askml(%s, %d)", argSQL, o.Precision), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewTextField("kml"), nil
	})
}

func AsSVG(expr any, opts ...AsSVGOptions) *orm.Func {
	o := AsSVGOptions{Precision: 8}
	var initErr error
	if len(opts) > 0 {
		o.Relative = opts[0].Relative
		if opts[0].Precision != nil {
			switch p := opts[0].Precision.(type) {
			case int:
				o.Precision = p
			default:
				initErr = fmt.Errorf("TypeError: precision must be an integer, got %T", opts[0].Precision)
			}
		}
	}
	fn := newGeoSQLFunc("AsSVG", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		if f.Err != nil {
			return "", nil, f.Err
		}
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		rel := 0
		if o.Relative {
			rel = 1
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_AsSVG(%s, %d, %d)", argSQL, rel, o.Precision), params, nil
		}
		return fmt.Sprintf("st_assvg(%s, %d, %d)", argSQL, rel, o.Precision), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if f.Err != nil {
			return nil, f.Err
		}
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewTextField("svg"), nil
	})
	fn.Err = initErr
	return fn
}

func AsWKB(expr any) *orm.Func {
	return newGeoSQLFunc("AsWKB", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_AsBinary(%s)", argSQL), params, nil
		}
		return fmt.Sprintf("st_asbinary(%s)", argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewBinaryField("wkb"), nil
	})
}

func AsWKT(expr any) *orm.Func {
	return newGeoSQLFunc("AsWKT", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_AsText(%s)", argSQL), params, nil
		}
		return fmt.Sprintf("st_astext(%s)", argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewTextField("wkt"), nil
	})
}

func Azimuth(expr1, expr2 any) *orm.Func {
	return newGeoSQLFunc("Azimuth", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_azimuth"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Azimuth"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, s1, s2), append(p1, p2...), nil
	}, func(f *orm.Func) (orm.Field, error) {
		return orm.NewFloatField("azimuth"), nil
	})
}

func BoundingCircle(expr any, opts ...BoundingCircleOptions) *orm.Func {
	segs := 48
	if len(opts) > 0 && opts[0].NumSeg > 0 {
		segs = opts[0].NumSeg
	}
	return newGeoSQLFunc("BoundingCircle", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("ST_MinimumBoundingCircle(%s, %d)", argSQL, segs), params, nil
		}
		return fmt.Sprintf("st_minimumboundingcircle(%s, %d)", argSQL, segs), params, nil
	}, resolveGeometryReturnField)
}

func Centroid(expr any) *orm.Func {
	return newGeoSQLFunc("Centroid", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_centroid"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Centroid"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, resolveGeometryReturnField)
}

func Difference(expr1, expr2 any) *orm.Func {
	return newGeoSQLFunc("Difference", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_difference"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Difference"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, s1, s2), append(p1, p2...), nil
	}, resolveGeometryReturnField)
}

func DistanceFunc(expr1, expr2 any, opts ...DistanceFuncOptions) *orm.Func {
	spheroid := false
	if len(opts) > 0 {
		spheroid = opts[0].Spheroid
	}
	return newGeoSQLFunc("Distance", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		sf := firstSpatialField(f)
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		params := append(p1, p2...)
		if b != nil && b.Vendor() == "postgresql" {
			if sf != nil && sf.Geodetic(b) && !sf.Geography() {
				if spheroid {
					return fmt.Sprintf("ST_DistanceSpheroid(%s, %s, 'SPHEROID[\"WGS 84\",6378137,298.257223563]')", s1, s2), params, nil
				}
				return fmt.Sprintf("ST_DistanceSphere(%s, %s)", s1, s2), params, nil
			}
			return fmt.Sprintf("ST_Distance(%s, %s)", s1, s2), params, nil
		}
		if sf != nil && sf.Geodetic(b) {
			sphFlag := 0
			if spheroid || sf.Geography() {
				sphFlag = 1
			}
			return fmt.Sprintf("geo_distance_geodetic(%s, %s, %d)", s1, s2, sphFlag), params, nil
		}
		return fmt.Sprintf("st_distance(%s, %s)", s1, s2), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		sf := firstSpatialField(f)
		if sf == nil {
			return nil, fmt.Errorf("TypeError: Distance requires at least one geometry expression")
		}
		return NewDistanceField(sf), nil
	})
}

func EnvelopeFunc(expr any) *orm.Func {
	return newGeoSQLFunc("Envelope", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_envelope"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Envelope"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, resolveGeometryReturnField)
}

func ForcePolygonCW(expr any) *orm.Func {
	return newGeoSQLFunc("ForcePolygonCW", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_forcepolygoncw"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_ForcePolygonCW"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, resolveGeometryReturnField)
}

func FromWKB(expr any, srid ...int) *orm.Func {
	s := 0
	if len(srid) > 0 {
		s = srid[0]
	}
	return newGeoSQLFunc("FromWKB", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_geomfromwkb"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_GeomFromWKB"
		}
		if s > 0 {
			return fmt.Sprintf("%s(%s, %d)", fn, argSQL, s), params, nil
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if s > 0 {
			return GeometryField("geom", WithSRID(s)), nil
		}
		return GeometryField("geom"), nil
	})
}

func FromWKT(expr any, srid ...int) *orm.Func {
	s := 0
	if len(srid) > 0 {
		s = srid[0]
	}
	return newGeoSQLFunc("FromWKT", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_geomfromtext"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_GeomFromText"
		}
		if s > 0 {
			return fmt.Sprintf("%s(%s, %d)", fn, argSQL, s), params, nil
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if s > 0 {
			return GeometryField("geom", WithSRID(s)), nil
		}
		return GeometryField("geom"), nil
	})
}

func GeoHash(expr any, precision ...int) *orm.Func {
	hasPrec := len(precision) > 0
	prec := 20
	if hasPrec {
		prec = precision[0]
	}
	return newGeoSQLFunc("GeoHash", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			if hasPrec {
				return fmt.Sprintf("ST_GeoHash(%s, %d)", argSQL, prec), params, nil
			}
			return fmt.Sprintf("ST_GeoHash(%s)", argSQL), params, nil
		}
		if hasPrec {
			return fmt.Sprintf("st_geohash(%s, %d)", argSQL, prec), params, nil
		}
		return fmt.Sprintf("st_geohash(%s)", argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewTextField("geohash"), nil
	})
}

func GeometryDistance(expr1, expr2 any) *orm.Func {
	return newGeoSQLFunc("GeometryDistance", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		params := append(p1, p2...)
		if b != nil && b.Vendor() == "postgresql" {
			return fmt.Sprintf("(%s <-> %s)", s1, s2), params, nil
		}
		return fmt.Sprintf("st_distance(%s, %s)", s1, s2), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		return orm.NewFloatField("geom_distance"), nil
	})
}

func Intersection(expr1, expr2 any) *orm.Func {
	return newGeoSQLFunc("Intersection", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_intersection"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Intersection"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, s1, s2), append(p1, p2...), nil
	}, resolveGeometryReturnField)
}

func IsEmpty(expr any) *orm.Func {
	return newGeoSQLFunc("IsEmpty", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_isempty"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_IsEmpty"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewBooleanField("isempty"), nil
	})
}

func IsValid(expr any) *orm.Func {
	return newGeoSQLFunc("IsValid", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_isvalid"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_IsValid"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewBooleanField("isvalid"), nil
	})
}

func LengthFunc(expr any, opts ...LengthFuncOptions) *orm.Func {
	spheroid := true
	if len(opts) > 0 {
		spheroid = opts[0].Spheroid
	}
	return newGeoSQLFunc("Length", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		sf := firstSpatialField(f)
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" {
			if sf != nil && sf.Geodetic(b) && !sf.Geography() {
				if spheroid {
					return fmt.Sprintf("ST_LengthSpheroid(%s, 'SPHEROID[\"WGS 84\",6378137,298.257223563]')", argSQL), params, nil
				}
				return fmt.Sprintf("ST_LengthSphere(%s)", argSQL), params, nil
			}
			return fmt.Sprintf("ST_Length(%s)", argSQL), params, nil
		}
		return fmt.Sprintf("st_length(%s)", argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		out, err := requireGeometryField(f, 0)
		if err != nil {
			return nil, err
		}
		return NewDistanceField(out), nil
	})
}

func LineLocatePoint(linestring, point any) *orm.Func {
	return newGeoSQLFunc("LineLocatePoint", []any{linestring, point}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_linelocatepoint"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_LineLocatePoint"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, s1, s2), append(p1, p2...), nil
	}, func(f *orm.Func) (orm.Field, error) {
		return orm.NewFloatField("line_locate_point"), nil
	})
}

func MakeValid(expr any) *orm.Func {
	return newGeoSQLFunc("MakeValid", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_makevalid"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_MakeValid"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, resolveGeometryReturnField)
}

func MemSize(expr any) *orm.Func {
	return newGeoSQLFunc("MemSize", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_memsize"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_MemSize"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewIntegerField("memsize"), nil
	})
}

func NumGeometries(expr any) *orm.Func {
	return newGeoSQLFunc("NumGeometries", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_numgeometries"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_NumGeometries"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewIntegerField("num_geometries"), nil
	})
}

func NumPoints(expr any) *orm.Func {
	return newGeoSQLFunc("NumPoints", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_numpoints"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_NumPoints"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return orm.NewIntegerField("num_points"), nil
	})
}

func Perimeter(expr any) *orm.Func {
	return newGeoSQLFunc("Perimeter", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_perimeter"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Perimeter"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, func(f *orm.Func) (orm.Field, error) {
		out, err := requireGeometryField(f, 0)
		if err != nil {
			return nil, err
		}
		return NewDistanceField(out), nil
	})
}

func PointOnSurface(expr any) *orm.Func {
	return newGeoSQLFunc("PointOnSurface", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_pointonsurface"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_PointOnSurface"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, resolveGeometryReturnField)
}

func Reverse(expr any) *orm.Func {
	return newGeoSQLFunc("Reverse", []any{expr}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQL, params, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_reverse"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Reverse"
		}
		return fmt.Sprintf("%s(%s)", fn, argSQL), params, nil
	}, resolveGeometryReturnField)
}

func Scale(expr any, x, y any, z ...any) *orm.Func {
	args := []any{expr, orm.NewValue(x), orm.NewValue(y)}
	if len(z) > 0 {
		args = append(args, orm.NewValue(z[0]))
	}
	return newGeoSQLFunc("Scale", args, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		var parts []string
		var params []any
		for _, e := range f.Expressions {
			s, p, err := compileArgSQL(e, c, b)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, s)
			params = append(params, p...)
		}
		fn := "st_scale"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Scale"
		}
		return fmt.Sprintf("%s(%s)", fn, strings.Join(parts, ", ")), params, nil
	}, resolveGeometryReturnField)
}

func SnapToGrid(expr any, args ...any) *orm.Func {
	all := []any{expr}
	for _, a := range args {
		all = append(all, orm.NewValue(a))
	}
	return newGeoSQLFunc("SnapToGrid", all, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		var parts []string
		var params []any
		for _, e := range f.Expressions {
			s, p, err := compileArgSQL(e, c, b)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, s)
			params = append(params, p...)
		}
		fn := "st_snaptogrid"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_SnapToGrid"
		}
		return fmt.Sprintf("%s(%s)", fn, strings.Join(parts, ", ")), params, nil
	}, resolveGeometryReturnField)
}

func SymDifference(expr1, expr2 any) *orm.Func {
	return newGeoSQLFunc("SymDifference", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_symdifference"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_SymDifference"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, s1, s2), append(p1, p2...), nil
	}, resolveGeometryReturnField)
}

func TransformFunc(expr any, srid int) *orm.Func {
	return newGeoSQLFunc("Transform", []any{expr, orm.NewValue(srid)}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_transform"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Transform"
		}
		return fmt.Sprintf("%s(%s, ?)", fn, s1), append(p1, srid), nil
	}, func(f *orm.Func) (orm.Field, error) {
		if _, err := requireGeometryField(f, 0); err != nil {
			return nil, err
		}
		return GeometryField("geom", WithSRID(srid)), nil
	})
}

func Translate(expr any, x, y any, z ...any) *orm.Func {
	args := []any{expr, orm.NewValue(x), orm.NewValue(y)}
	if len(z) > 0 {
		args = append(args, orm.NewValue(z[0]))
	}
	return newGeoSQLFunc("Translate", args, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		var parts []string
		var params []any
		for _, e := range f.Expressions {
			s, p, err := compileArgSQL(e, c, b)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, s)
			params = append(params, p...)
		}
		fn := "st_translate"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Translate"
		}
		return fmt.Sprintf("%s(%s)", fn, strings.Join(parts, ", ")), params, nil
	}, resolveGeometryReturnField)
}

func Union(expr1, expr2 any) *orm.Func {
	return newGeoSQLFunc("Union", []any{expr1, expr2}, func(f *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		s1, p1, err := compileArgSQL(f.Expressions[0], c, b)
		if err != nil {
			return "", nil, err
		}
		s2, p2, err := compileArgSQL(f.Expressions[1], c, b)
		if err != nil {
			return "", nil, err
		}
		fn := "st_union"
		if b != nil && b.Vendor() == "postgresql" {
			fn = "ST_Union"
		}
		return fmt.Sprintf("%s(%s, %s)", fn, s1, s2), append(p1, p2...), nil
	}, resolveGeometryReturnField)
}
