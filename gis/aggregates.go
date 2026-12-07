package gis

import (
	"fmt"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
)

func newGeoAggregate(fnName string, expr any, sqlNamePG, sqlNameSQLite string, outField orm.Field, outResolver func(*orm.Func) (orm.Field, error), opts ...orm.AggregateOption) *orm.Aggregate {
	f := orm.Func{
		Function:           fnName,
		Template:           "%(function)s(%(expressions)s)",
		ArgJoiner:          ", ",
		Expressions:        []orm.Expression{toGeoExpr(expr)},
		ForceAggregate:     true,
		ResolveOutputField: outResolver,
		CustomSQL: func(fn *orm.Func, c *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			argSQL, params, err := compileArgSQL(fn.Expressions[0], c, b)
			if err != nil {
				return "", nil, err
			}
			sqlFn := sqlNameSQLite
			if b != nil && b.Vendor() == "postgresql" {
				sqlFn = sqlNamePG
			}
			return fmt.Sprintf("%s(%s)", sqlFn, argSQL), params, nil
		},
	}
	f.OutputField = outField
	agg := &orm.Aggregate{
		Func:          f,
		AllowDistinct: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(agg)
		}
	}
	return agg
}

// Collect aggregates geometries into a GeometryCollection.
func Collect(expr any, opts ...orm.AggregateOption) *orm.Aggregate {
	return newGeoAggregate("Collect", expr, "ST_Collect", "st_collect", GeometryField("geom"), resolveGeometryReturnField, opts...)
}

// Extent aggregates bounding box [xmin, ymin, xmax, ymax].
func Extent(expr any, opts ...orm.AggregateOption) *orm.Aggregate {
	return newGeoAggregate("Extent", expr, "ST_Extent", "st_extent", NewExtentField(false), func(f *orm.Func) (orm.Field, error) {
		return NewExtentField(false), nil
	}, opts...)
}

// Extent3D aggregates 3D bounding box [xmin, ymin, zmin, xmax, ymax, zmax].
func Extent3D(expr any, opts ...orm.AggregateOption) *orm.Aggregate {
	return newGeoAggregate("Extent3D", expr, "ST_3DExtent", "st_3dextent", NewExtentField(true), func(f *orm.Func) (orm.Field, error) {
		return NewExtentField(true), nil
	}, opts...)
}

// MakeLine aggregates Point geometries into a LineString.
func MakeLine(expr any, opts ...orm.AggregateOption) *orm.Aggregate {
	return newGeoAggregate("MakeLine", expr, "ST_MakeLine", "st_makeline", GeometryField("geom"), resolveGeometryReturnField, opts...)
}

// UnionAgg aggregates geometries by geometric union.
func UnionAgg(expr any, opts ...orm.AggregateOption) *orm.Aggregate {
	return newGeoAggregate("Union", expr, "ST_Union", "geo_unionagg", GeometryField("geom"), resolveGeometryReturnField, opts...)
}
