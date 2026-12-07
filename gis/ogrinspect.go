package gis

import (
	"fmt"
	"strings"
)

// OGRInspectOptions configures OGRInspect model & mapping generation.
type OGRInspectOptions struct {
	LayerKey   any // int or string
	MultiGeom  bool
	GeomName   string
	Nulls      []string
	Decimal    any // bool or []string
	SRID       int
	Blank      []string
	NameField  string
	Mapping    bool
}

// OGRInspect generates a Django-style GeoDjango model module (and optional LayerMapping dict) from an OGR DataSource.
func OGRInspect(dsInput any, modelName string, opts ...OGRInspectOptions) (string, error) {
	var o OGRInspectOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.GeomName == "" {
		o.GeomName = "geom"
	}

	var ds *DataSource
	var err error
	switch v := dsInput.(type) {
	case *DataSource:
		ds = v
	case string:
		ds, err = OpenDataSource(v)
		if err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("%w: unsupported datasource type %T", ErrGDAL, dsInput)
	}

	var layer *Layer
	switch lk := o.LayerKey.(type) {
	case nil:
		layer, err = ds.Layer(0)
	case int:
		layer, err = ds.Layer(lk)
	case string:
		layer, err = ds.Layer(lk)
	default:
		return "", fmt.Errorf("%w: invalid layer key %T", ErrGDAL, o.LayerKey)
	}
	if err != nil {
		return "", err
	}

	var decimalSet map[string]bool
	decimalAll := false
	switch d := o.Decimal.(type) {
	case bool:
		decimalAll = d
	case []string:
		decimalSet = map[string]bool{}
		for _, n := range d {
			decimalSet[n] = true
		}
	}

	nullSet := map[string]bool{}
	for _, n := range o.Nulls {
		nullSet[n] = true
	}
	blankSet := map[string]bool{}
	for _, n := range o.Blank {
		blankSet[n] = true
	}

	var sb strings.Builder
	sb.WriteString("# This is an auto-generated Django model module created by ogrinspect.\n")
	sb.WriteString("from django.contrib.gis.db import models\n\n\n")
	fmt.Fprintf(&sb, "class %s(models.Model):\n", modelName)

	var mappingLines []string
	fieldDefs := layer.FieldDefs
	for _, fd := range fieldDefs {
		pyField := normalizePythonFieldName(fd.Name)
		extraOpts := ""
		if nullSet[pyField] || nullSet[fd.Name] {
			extraOpts += ", null=True"
		}
		if blankSet[pyField] || blankSet[fd.Name] {
			extraOpts += ", blank=True"
		}
		var decl string
		switch fd.Type {
		case OFTInteger, OFTInteger64:
			decl = fmt.Sprintf("models.IntegerField(%s)", strings.TrimPrefix(extraOpts, ", "))
		case OFTReal:
			if decimalAll || (decimalSet != nil && (decimalSet[pyField] || decimalSet[fd.Name])) {
				decl = fmt.Sprintf("models.DecimalField(max_digits=%d, decimal_places=%d%s)", fd.Width, fd.Precision, extraOpts)
			} else {
				decl = fmt.Sprintf("models.FloatField(%s)", strings.TrimPrefix(extraOpts, ", "))
			}
		case OFTDate:
			decl = fmt.Sprintf("models.DateField(%s)", strings.TrimPrefix(extraOpts, ", "))
		case OFTTime:
			decl = fmt.Sprintf("models.TimeField(%s)", strings.TrimPrefix(extraOpts, ", "))
		case OFTDateTime:
			decl = fmt.Sprintf("models.DateTimeField(%s)", strings.TrimPrefix(extraOpts, ", "))
		default:
			decl = fmt.Sprintf("models.CharField(max_length=%d%s)", fd.Width, extraOpts)
		}
		fmt.Fprintf(&sb, "    %s = %s\n", pyField, decl)
		mappingLines = append(mappingLines, fmt.Sprintf("    '%s': '%s',", pyField, fd.Name))
	}

	geomType := strings.ToUpper(layer.GeomType.Name)
	if o.MultiGeom {
		switch geomType {
		case "POINT", "POINT25D":
			geomType = "MULTIPOINT"
		case "LINESTRING", "LINESTRING25D":
			geomType = "MULTILINESTRING"
		case "POLYGON", "POLYGON25D":
			geomType = "MULTIPOLYGON"
		}
	}
	fieldCls := geomTypeToDjangoField(geomType)
	sridArg := ""
	srid := o.SRID
	if srid == 0 && layer.SRS != nil {
		if ls, ok := layer.SRS.SRID(); ok && ls > 0 && ls != 4326 {
			srid = ls
		}
	}
	if srid != 0 && srid != 4326 {
		sridArg = fmt.Sprintf("srid=%d", srid)
	}
	fmt.Fprintf(&sb, "    %s = models.%s(%s)\n", o.GeomName, fieldCls, sridArg)
	mappingLines = append(mappingLines, fmt.Sprintf("    '%s': '%s',", o.GeomName, geomType))

	if o.NameField != "" {
		fmt.Fprintf(&sb, "\n    def __str__(self): return self.%s\n", o.NameField)
	}

	if o.Mapping {
		fmt.Fprintf(&sb, "\n\n# Auto-generated `LayerMapping` dictionary for %s model\n", modelName)
		fmt.Fprintf(&sb, "%s_mapping = {\n", strings.ToLower(modelName))
		for _, line := range mappingLines {
			sb.WriteString(line + "\n")
		}
		sb.WriteString("}\n")
	}

	return sb.String(), nil
}

func normalizePythonFieldName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func geomTypeToDjangoField(gt string) string {
	switch strings.ToUpper(gt) {
	case "POINT", "POINT25D":
		return "PointField"
	case "LINESTRING", "LINESTRING25D":
		return "LineStringField"
	case "POLYGON", "POLYGON25D":
		return "PolygonField"
	case "MULTIPOINT", "MULTIPOINT25D":
		return "MultiPointField"
	case "MULTILINESTRING", "MULTILINESTRING25D":
		return "MultiLineStringField"
	case "MULTIPOLYGON", "MULTIPOLYGON25D":
		return "MultiPolygonField"
	case "GEOMETRYCOLLECTION":
		return "GeometryCollectionField"
	default:
		return "GeometryField"
	}
}
