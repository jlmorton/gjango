package gis

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

// RelateParam holds geometry and DE-9IM pattern for the `relate` lookup.
type RelateParam struct {
	Geom    any
	Pattern string
}

func (p RelateParam) ResolveLookupParams(q *orm.Query, allowJoins bool, reuse map[string]struct{}, summarize bool) (any, error) {
	if e, ok := p.Geom.(orm.Expression); ok {
		re, err := e.ResolveExpression(q, allowJoins, reuse, summarize, false)
		if err != nil {
			return nil, err
		}
		p.Geom = re
	}
	return p, nil
}

// DistanceLookupParam holds geometry, distance threshold, and optional spheroid flag.
type DistanceLookupParam struct {
	Geom     any
	Distance any
	Spheroid string
}

func (p DistanceLookupParam) ResolveLookupParams(q *orm.Query, allowJoins bool, reuse map[string]struct{}, summarize bool) (any, error) {
	if e, ok := p.Geom.(orm.Expression); ok {
		re, err := e.ResolveExpression(q, allowJoins, reuse, summarize, false)
		if err != nil {
			return nil, err
		}
		p.Geom = re
	}
	if e, ok := p.Distance.(orm.Expression); ok {
		re, err := e.ResolveExpression(q, allowJoins, reuse, summarize, false)
		if err != nil {
			return nil, err
		}
		p.Distance = re
	}
	return p, nil
}

var spatialLookupNames = []string{
	"exact", "same_as", "equals",
	"contains", "contains_properly", "within", "intersects",
	"touches", "crosses", "disjoint", "overlaps", "covers", "coveredby",
	"bbcontains", "bboverlaps", "contained",
	"left", "right", "overlaps_left", "overlaps_right",
	"overlaps_below", "overlaps_above", "strictly_below", "strictly_above",
	"relate",
	"distance_gt", "distance_gte", "distance_lt", "distance_lte", "dwithin",
	"isempty", "isvalid",
}

var spatialLookups = map[string]orm.LookupConstructor{}
var rasterLookups = map[string]orm.LookupConstructor{}

func init() {
	for _, name := range spatialLookupNames {
		n := name
		ctor := func(lhs orm.Expression, rhs any) orm.Lookup {
			return &gisLookup{BuiltinLookup: newGISLookup(n, lhs, rhs)}
		}
		spatialLookups[n] = ctor
	}
	for _, name := range []string{
		"contains", "contains_properly", "within", "intersects",
		"disjoint", "touches", "overlaps", "covers", "coveredby",
		"equals", "exact", "same_as", "contained", "bbcontains", "bboverlaps",
		"left", "right", "overlaps_left", "overlaps_right",
		"overlaps_below", "overlaps_above", "strictly_below", "strictly_above",
	} {
		n := name
		rasterLookups[n] = func(lhs orm.Expression, rhs any) orm.Lookup {
			return newRasterLookup(n, lhs, rhs, 0)
		}
	}

	spatialInternalTypes := []string{
		"GeometryField", "PointField", "LineStringField", "PolygonField",
		"MultiPointField", "MultiLineStringField", "MultiPolygonField",
		"GeometryCollectionField",
	}
	for _, it := range spatialInternalTypes {
		for name, ctor := range spatialLookups {
			orm.RegisterFieldClassLookup(it, name, ctor)
		}
	}
	for name, ctor := range rasterLookups {
		orm.RegisterFieldClassLookup("RasterField", name, ctor)
	}
}

type gisLookup struct {
	*orm.BuiltinLookup
}

func nestedGISRHSExpr(rhs any) orm.Expression {
	switch v := rhs.(type) {
	case DistanceLookupParam:
		if e, ok := v.Geom.(orm.Expression); ok {
			return e
		}
	case *DistanceLookupParam:
		if v != nil {
			if e, ok := v.Geom.(orm.Expression); ok {
				return e
			}
		}
	case RelateParam:
		if e, ok := v.Geom.(orm.Expression); ok {
			return e
		}
	case *RelateParam:
		if v != nil {
			if e, ok := v.Geom.(orm.Expression); ok {
				return e
			}
		}
	case []any:
		if len(v) > 0 {
			if e, ok := v[0].(orm.Expression); ok {
				return e
			}
		}
	}
	return nil
}

func mapNestedGISRHSExpr(rhs any, fn func(orm.Expression) (orm.Expression, error)) (any, error) {
	switch v := rhs.(type) {
	case DistanceLookupParam:
		if e, ok := v.Geom.(orm.Expression); ok {
			ne, err := fn(e)
			if err != nil {
				return nil, err
			}
			v.Geom = ne
			return v, nil
		}
	case *DistanceLookupParam:
		if v != nil {
			if e, ok := v.Geom.(orm.Expression); ok {
				ne, err := fn(e)
				if err != nil {
					return nil, err
				}
				cp := *v
				cp.Geom = ne
				return &cp, nil
			}
		}
	case RelateParam:
		if e, ok := v.Geom.(orm.Expression); ok {
			ne, err := fn(e)
			if err != nil {
				return nil, err
			}
			v.Geom = ne
			return v, nil
		}
	case *RelateParam:
		if v != nil {
			if e, ok := v.Geom.(orm.Expression); ok {
				ne, err := fn(e)
				if err != nil {
					return nil, err
				}
				cp := *v
				cp.Geom = ne
				return &cp, nil
			}
		}
	case []any:
		if len(v) > 0 {
			if e, ok := v[0].(orm.Expression); ok {
				ne, err := fn(e)
				if err != nil {
					return nil, err
				}
				cp := append([]any(nil), v...)
				cp[0] = ne
				return cp, nil
			}
		}
	}
	return rhs, nil
}

func (g *gisLookup) ResolveExpression(q *orm.Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (orm.Expression, error) {
	res, err := g.BuiltinLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	bl := res.(*orm.BuiltinLookup)
	nrhs, err := mapNestedGISRHSExpr(bl.Rhs, func(e orm.Expression) (orm.Expression, error) {
		return e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	})
	if err != nil {
		return nil, err
	}
	bl.Rhs = nrhs
	return &gisLookup{BuiltinLookup: bl}, nil
}

func (g *gisLookup) RelabeledClone(changeMap map[string]string) orm.Expression {
	bl := g.BuiltinLookup.RelabeledClone(changeMap).(*orm.BuiltinLookup)
	nrhs, _ := mapNestedGISRHSExpr(bl.Rhs, func(e orm.Expression) (orm.Expression, error) {
		return e.RelabeledClone(changeMap), nil
	})
	bl.Rhs = nrhs
	return &gisLookup{BuiltinLookup: bl}
}

func (g *gisLookup) Clone() orm.Expression {
	bl := g.BuiltinLookup.Clone().(*orm.BuiltinLookup)
	nrhs, _ := mapNestedGISRHSExpr(bl.Rhs, func(e orm.Expression) (orm.Expression, error) {
		return e.Clone(), nil
	})
	bl.Rhs = nrhs
	return &gisLookup{BuiltinLookup: bl}
}

func (g *gisLookup) GetSourceExpressions() []orm.Expression {
	srcs := g.BuiltinLookup.GetSourceExpressions()
	if ne := nestedGISRHSExpr(g.Rhs); ne != nil {
		srcs = append(srcs, ne)
	}
	return srcs
}

func (g *gisLookup) ContainsAggregate() bool {
	if g.BuiltinLookup.ContainsAggregate() {
		return true
	}
	if ne := nestedGISRHSExpr(g.Rhs); ne != nil {
		return ne.ContainsAggregate()
	}
	return false
}

func (g *gisLookup) ContainsOverClause() bool {
	if g.BuiltinLookup.ContainsOverClause() {
		return true
	}
	if ne := nestedGISRHSExpr(g.Rhs); ne != nil {
		return ne.ContainsOverClause()
	}
	return false
}

func (g *gisLookup) ContainsColumnReferences() bool {
	if g.BuiltinLookup.ContainsColumnReferences() {
		return true
	}
	if ne := nestedGISRHSExpr(g.Rhs); ne != nil {
		return ne.ContainsColumnReferences()
	}
	return false
}

func (g *gisLookup) GetGroupByCols() []*orm.Col {
	cols := g.BuiltinLookup.GetGroupByCols()
	if ne := nestedGISRHSExpr(g.Rhs); ne != nil {
		cols = append(cols, ne.GetGroupByCols()...)
	}
	return cols
}

func newGISLookup(name string, lhs orm.Expression, rhs any) *orm.BuiltinLookup {
	l := &orm.BuiltinLookup{
		Name:      name,
		Lhs:       lhs,
		Rhs:       rhs,
		RhsIsExpr: isExpression(rhs),
	}
	if name == "exact" && rhs == nil {
		l.CanUseNoneAsRHSFlag = true
	}
	l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		return gisLookupSQL(bl, compiler, b)
	}
	return l
}

func isExpression(v any) bool {
	if v == nil {
		return false
	}
	_, ok := v.(orm.Expression)
	return ok
}

func lhsSpatialField(lhs orm.Expression) SpatialField {
	f, err := lhs.GetOutputField()
	if err != nil || f == nil {
		return nil
	}
	sf, _ := f.(SpatialField)
	return sf
}

func prepareGeomParam(rhs any, lhsField SpatialField) (sqlFrag string, params []any, err error) {
	if expr, ok := rhs.(orm.Expression); ok {
		return "", []any{expr}, nil
	}
	var g *GEOSGeometry
	switch v := rhs.(type) {
	case *GEOSGeometry:
		if v == nil {
			return "", nil, fmt.Errorf("nil geometry lookup parameter")
		}
		g = v.Clone()
	case *OGRGeometry:
		if v == nil {
			return "", nil, fmt.Errorf("nil OGRGeometry lookup parameter")
		}
		g = v.GEOS()
		if g == nil {
			return "", nil, fmt.Errorf("failed converting OGRGeometry to GEOS")
		}
	case string, []byte:
		if s, ok := v.(string); ok && strings.HasPrefix(s, "/vsi") {
			return "", nil, fmt.Errorf("%w: disallowed raster lookup path", ErrDisallowedRaster)
		}
		g, err = NewGEOSGeometry(v)
		if err != nil {
			return "", nil, err
		}
	default:
		return "", nil, fmt.Errorf("Cannot use object with type %T for a spatial lookup parameter", rhs)
	}
	if lhsField != nil {
		targetSRID := lhsField.SRID()
		if g.HasSRID() && targetSRID > 0 && g.SRID() != targetSRID {
			if transformed, tErr := g.Transform(targetSRID, true); tErr == nil {
				g = transformed
			}
		} else if !g.HasSRID() && targetSRID > 0 {
			g.SetSRID(targetSRID)
		}
	}
	return "?", []any{g.EWKT()}, nil
}

func compileGeomOperand(rhs any, lhsField SpatialField, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
	if expr, ok := rhs.(orm.Expression); ok {
		sqlStr, params, err := expr.AsSQL(compiler, b)
		if err != nil {
			return "", nil, err
		}
		return sqlStr, params, nil
	}
	_, params, err := prepareGeomParam(rhs, lhsField)
	if err != nil {
		return "", nil, err
	}
	if b != nil && b.Vendor() == "postgresql" {
		return "ST_GeomFromEWKT(?)", params, nil
	}
	return "?", params, nil
}

func gisLookupSQL(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
	lhsSQL, lhsParams, err := bl.ProcessLHS(compiler, b)
	if err != nil {
		return "", nil, err
	}
	sf := lhsSpatialField(bl.Lhs)
	isPG := b != nil && b.Vendor() == "postgresql"

	switch bl.Name {
	case "isempty":
		want := true
		if bv, ok := bl.Rhs.(bool); ok {
			want = bv
		}
		fn := "st_isempty"
		if isPG {
			fn = "ST_IsEmpty"
		}
		if isPG {
			if want {
				return fmt.Sprintf("%s(%s)", fn, lhsSQL), lhsParams, nil
			}
			return fmt.Sprintf("NOT %s(%s)", fn, lhsSQL), lhsParams, nil
		}
		cmp := 1
		if !want {
			cmp = 0
		}
		return fmt.Sprintf("%s(%s) = %d", fn, lhsSQL, cmp), lhsParams, nil

	case "isvalid":
		want := true
		if bv, ok := bl.Rhs.(bool); ok {
			want = bv
		}
		fn := "st_isvalid"
		if isPG {
			fn = "ST_IsValid"
		}
		if isPG {
			if want {
				return fmt.Sprintf("%s(%s)", fn, lhsSQL), lhsParams, nil
			}
			return fmt.Sprintf("NOT %s(%s)", fn, lhsSQL), lhsParams, nil
		}
		cmp := 1
		if !want {
			cmp = 0
		}
		return fmt.Sprintf("%s(%s) = %d", fn, lhsSQL, cmp), lhsParams, nil

	case "relate":
		geomArg, pat, err := extractRelateArgs(bl.Rhs)
		if err != nil {
			return "", nil, err
		}
		if len(pat) != 9 {
			return "", nil, fmt.Errorf("Invalid DE-9IM pattern %q", pat)
		}
		rhsSQL, rhsParams, err := compileGeomOperand(geomArg, sf, compiler, b)
		if err != nil {
			return "", nil, err
		}
		params := append(lhsParams, rhsParams...)
		params = append(params, pat)
		if isPG {
			return fmt.Sprintf("ST_Relate(%s, %s, ?)", lhsSQL, rhsSQL), params, nil
		}
		return fmt.Sprintf("st_relate(%s, %s, ?) = 1", lhsSQL, rhsSQL), params, nil

	case "distance_gt", "distance_gte", "distance_lt", "distance_lte", "dwithin":
		return compileDistanceLookupSQL(bl.Name, lhsSQL, lhsParams, bl.Rhs, sf, compiler, b)
	}

	// Binary spatial predicate or bbox lookup
	if bl.Name == "exact" && bl.Rhs == nil {
		return fmt.Sprintf("%s IS NULL", lhsSQL), lhsParams, nil
	}
	rhsSQL, rhsParams, err := compileGeomOperand(bl.Rhs, sf, compiler, b)
	if err != nil {
		return "", nil, err
	}
	params := append(lhsParams, rhsParams...)

	if isPG {
		lhsCast := lhsSQL
		if sf != nil && sf.Geography() {
			lhsCast = fmt.Sprintf("%s::geometry", lhsSQL)
		}
		pgOps := map[string]string{
			"exact":          "=",
			"same_as":        "~=",
			"bbcontains":     "~",
			"bboverlaps":     "&&",
			"contained":      "@",
			"left":           "<<",
			"right":          ">>",
			"overlaps_left":  "&<",
			"overlaps_right": "&>",
			"overlaps_below": "&<|",
			"overlaps_above": "|&>",
			"strictly_below": "<<|",
			"strictly_above": "|>>",
		}
		if op, ok := pgOps[bl.Name]; ok {
			return fmt.Sprintf("%s %s %s", lhsCast, op, rhsSQL), params, nil
		}
		pgFuncs := map[string]string{
			"equals":            "ST_Equals",
			"contains":          "ST_Contains",
			"contains_properly": "ST_ContainsProperly",
			"within":            "ST_Within",
			"intersects":        "ST_Intersects",
			"touches":           "ST_Touches",
			"crosses":           "ST_Crosses",
			"disjoint":          "ST_Disjoint",
			"overlaps":          "ST_Overlaps",
			"covers":            "ST_Covers",
			"coveredby":         "ST_CoveredBy",
		}
		if fn, ok := pgFuncs[bl.Name]; ok {
			return fmt.Sprintf("%s(%s, %s)", fn, lhsCast, rhsSQL), params, nil
		}
		return "", nil, fmt.Errorf("unsupported spatial lookup %q", bl.Name)
	}

	sqliteFuncs := map[string]string{
		"exact":             "st_equals",
		"same_as":           "st_equals",
		"equals":            "st_equals",
		"contains":          "st_contains",
		"contains_properly": "st_containsproperly",
		"within":            "st_within",
		"intersects":        "st_intersects",
		"touches":           "st_touches",
		"crosses":           "st_crosses",
		"disjoint":          "st_disjoint",
		"overlaps":          "st_overlaps",
		"covers":            "st_covers",
		"coveredby":         "st_coveredby",
		"bbcontains":        "mbrcontains",
		"bboverlaps":        "mbroverlaps",
		"contained":         "mbrwithin",
		"left":              "geo_bb_left",
		"right":             "geo_bb_right",
		"overlaps_left":     "geo_bb_overlaps_left",
		"overlaps_right":    "geo_bb_overlaps_right",
		"overlaps_below":    "geo_bb_overlaps_below",
		"overlaps_above":    "geo_bb_overlaps_above",
		"strictly_below":    "geo_bb_strictly_below",
		"strictly_above":    "geo_bb_strictly_above",
	}
	fn, ok := sqliteFuncs[bl.Name]
	if !ok {
		return "", nil, fmt.Errorf("unsupported spatial lookup %q", bl.Name)
	}
	return fmt.Sprintf("%s(%s, %s) = 1", fn, lhsSQL, rhsSQL), params, nil
}

func extractRelateArgs(rhs any) (any, string, error) {
	switch v := rhs.(type) {
	case RelateParam:
		return v.Geom, v.Pattern, nil
	case *RelateParam:
		return v.Geom, v.Pattern, nil
	case []any:
		if len(v) != 2 {
			return nil, "", fmt.Errorf("Invalid relate parameters: expected (geom, pattern)")
		}
		pat, ok := v[1].(string)
		if !ok {
			return nil, "", fmt.Errorf("Invalid relate pattern type %T", v[1])
		}
		return v[0], pat, nil
	default:
		return nil, "", fmt.Errorf("Invalid parameters for relate lookup: %T", rhs)
	}
}

func compileDistanceLookupSQL(name, lhsSQL string, lhsParams []any, rhs any, sf SpatialField, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
	var geomArg, distArg any
	var spheroid string
	switch v := rhs.(type) {
	case DistanceLookupParam:
		geomArg, distArg, spheroid = v.Geom, v.Distance, v.Spheroid
	case *DistanceLookupParam:
		geomArg, distArg, spheroid = v.Geom, v.Distance, v.Spheroid
	case []any:
		if len(v) < 2 || len(v) > 3 {
			return "", nil, fmt.Errorf("2 or 3-element slice required for %s lookup", name)
		}
		geomArg, distArg = v[0], v[1]
		if len(v) == 3 {
			spheroid, _ = v[2].(string)
		}
	default:
		return "", nil, fmt.Errorf("Invalid distance lookup parameter %T", rhs)
	}

	isGeodetic := sf != nil && sf.Geodetic(b)
	isGeog := sf != nil && sf.Geography()

	var distVal float64
	switch d := distArg.(type) {
	case *Distance:
		if isGeodetic && !isGeog && name == "dwithin" {
			return "", nil, fmt.Errorf("Only numeric values of degree units are allowed on geographic DWithin queries.")
		}
		if isGeodetic {
			v, err := d.Get("m")
			if err != nil {
				return "", nil, err
			}
			distVal = v
		} else {
			att := "m"
			if sf != nil {
				if uName := sf.UnitsName(b); uName != "" {
					if a, err := DistanceUnitAttname(uName); err == nil {
						att = a
					}
				}
			}
			v, err := d.Get(att)
			if err != nil {
				return "", nil, err
			}
			distVal = v
		}
	default:
		fv, ok := floatFromAny(distArg)
		if !ok {
			return "", nil, fmt.Errorf("invalid distance threshold %T", distArg)
		}
		distVal = fv
	}

	rhsSQL, rhsParams, err := compileGeomOperand(geomArg, sf, compiler, b)
	if err != nil {
		return "", nil, err
	}
	params := append(lhsParams, rhsParams...)
	params = append(params, distVal)
	isPG := b != nil && b.Vendor() == "postgresql"

	if name == "dwithin" {
		if isPG {
			return fmt.Sprintf("ST_DWithin(%s, %s, ?)", lhsSQL, rhsSQL), params, nil
		}
		if isGeodetic {
			// Numerically supplied values on geodetic dwithin could be degrees (<=180 on unitless) or meters.
			// SpatiaLite test_dwithin passes meters (32000) unless float degree on geodetic non-Distance?
			// In distapp: au_dists uses 32000 for spatialite & D(mi=500) for geogapp.
			if _, isDistObj := distArg.(*Distance); isDistObj || isGeog {
				return fmt.Sprintf("geo_dwithin_geodetic(%s, %s, ?) = 1", lhsSQL, rhsSQL), params, nil
			}
			return fmt.Sprintf("geo_dwithin_geodetic(%s, %s, ?) = 1", lhsSQL, rhsSQL), params, nil
		}
		return fmt.Sprintf("st_dwithin(%s, %s, ?) = 1", lhsSQL, rhsSQL), params, nil
	}

	op := map[string]string{
		"distance_gt":  ">",
		"distance_gte": ">=",
		"distance_lt":  "<",
		"distance_lte": "<=",
	}[name]

	if isPG {
		if isGeodetic && !isGeog {
			if spheroid == "spheroid" {
				return fmt.Sprintf("ST_DistanceSpheroid(%s, %s, 'SPHEROID[\"WGS 84\",6378137,298.257223563]') %s ?", lhsSQL, rhsSQL, op), params, nil
			}
			return fmt.Sprintf("ST_DistanceSphere(%s, %s) %s ?", lhsSQL, rhsSQL, op), params, nil
		}
		return fmt.Sprintf("ST_Distance(%s, %s) %s ?", lhsSQL, rhsSQL, op), params, nil
	}

	if isGeodetic {
		sphFlag := 0
		if spheroid == "spheroid" || isGeog {
			sphFlag = 1
		}
		params = append(params[:len(params)-1], sphFlag, distVal)
		return fmt.Sprintf("geo_distance_geodetic(%s, %s, ?) %s ?", lhsSQL, rhsSQL, op), params, nil
	}
	return fmt.Sprintf("st_distance(%s, %s) %s ?", lhsSQL, rhsSQL, op), params, nil
}

// --- RasterBandTransform & RasterLookup ---

func newRasterBandTransform(bandIdx int) orm.TransformConstructor {
	return func(lhs orm.Expression) *orm.Transform {
		tr := orm.NewTransform(fmt.Sprintf("%d", bandIdx), lhs)
		tr.CustomLookups = map[string]orm.LookupConstructor{}
		for name := range rasterLookups {
			n := name
			tr.CustomLookups[n] = func(l orm.Expression, rhs any) orm.Lookup {
				return newRasterLookup(n, l, rhs, bandIdx)
			}
		}
		return tr
	}
}

func newRasterLookup(name string, lhs orm.Expression, rhs any, bandIdx int) *orm.BuiltinLookup {
	// Unwrap RasterBandTransform if present
	actualLHS := lhs
	actualBand := bandIdx
	if tr, ok := lhs.(*orm.Transform); ok {
		actualLHS = tr.Lhs
		if idx, err := parsePositiveInt(tr.LookupName); err == nil {
			actualBand = idx
		}
	}
	l := &orm.BuiltinLookup{
		Name: name,
		Lhs:  actualLHS,
		Rhs:  rhs,
	}
	l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := bl.ProcessLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		if err := checkRasterLookupValue(bl.Rhs); err != nil {
			return "", nil, err
		}
		var rhsParam any
		switch v := bl.Rhs.(type) {
		case *GDALRaster:
			rhsParam = v.HexWKB()
		case *GEOSGeometry:
			rhsParam = v.EWKT()
		case *OGRGeometry:
			g := v.GEOS()
			if g == nil {
				return "", nil, fmt.Errorf("failed converting OGRGeometry to GEOS")
			}
			rhsParam = g.EWKT()
		case string:
			// Could be WKT/EWKT or /vsimem/ raster
			if strings.HasPrefix(v, "/vsimem/") {
				r, err := NewGDALRaster(v)
				if err != nil {
					return "", nil, err
				}
				rhsParam = r.HexWKB()
			} else {
				g, err := NewGEOSGeometry(v)
				if err != nil {
					return "", nil, err
				}
				rhsParam = g.EWKT()
			}
		default:
			return "", nil, fmt.Errorf("invalid raster lookup RHS %T", bl.Rhs)
		}
		params := append(lhsParams, actualBand, rhsParam, bl.Name)
		return fmt.Sprintf("geo_raster_lookup(%s, ?, ?, ?) = 1", lhsSQL), params, nil
	}
	return l
}
