package gis

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

// LayerMappingOptions configures LayerMapping.
type LayerMappingOptions struct {
	Layer           any // int or string (default 0)
	SourceSRS       any
	Encoding        string
	Transform       *bool // default true
	Unique          any   // string or []string
	TransactionMode string
	Registry        *orm.Registry
	DB              *conn.DB
}

// FIDRange defines a feature slice/range for LayerMapping.Save.
type FIDRange struct {
	HasStart bool
	Start    int
	HasEnd   bool
	End      int
}

// LayerSaveOptions configures LayerMapping.Save.
type LayerSaveOptions struct {
	Verbose  bool
	FIDRange any // FIDRange, [2]int, []int
	Step     int
	Progress bool
	Silent   bool
	Stream   io.Writer
	Strict   bool
}

// LayerMapping imports OGR vector layer features into ORM models, matching Django's LayerMapping.
type LayerMapping struct {
	Model           *orm.ModelMeta
	DS              *DataSource
	Layer           *Layer
	Mapping         map[string]any
	Encoding        string
	Transform       bool
	SourceSRS       *SpatialReference
	CoordTransform  *CoordTransform
	Unique          []string
	TransactionMode string
	Registry        *orm.Registry
	DB              *conn.DB

	geomField   SpatialField
	geomOGRType string
	fkFields    map[string]fkMapEntry
	scalarMap   map[string]scalarMapEntry
}

type fkMapEntry struct {
	fkField *orm.ForeignKey
	relMeta *orm.ModelMeta
	subMap  map[string]string
}

type scalarMapEntry struct {
	field    orm.Field
	ogrField string
}

// NewLayerMapping initializes a LayerMapping validator & importer.
func NewLayerMapping(model *orm.ModelMeta, dsInput any, mapping map[string]any, opts ...LayerMappingOptions) (*LayerMapping, error) {
	if model == nil {
		return nil, fmt.Errorf("%w: model is required", ErrLayerMap)
	}
	var o LayerMappingOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	encoding := o.Encoding
	if encoding == "" {
		encoding = "utf-8"
	}
	doTransform := true
	if o.Transform != nil {
		doTransform = *o.Transform
	}
	txMode := o.TransactionMode
	if txMode == "" {
		txMode = "commit_on_success"
	}
	if txMode != "commit_on_success" && txMode != "autocommit" {
		return nil, fmt.Errorf("%w: invalid transaction_mode %q", ErrLayerMap, txMode)
	}

	var ds *DataSource
	var err error
	switch d := dsInput.(type) {
	case *DataSource:
		ds = d
	case string:
		ds, err = OpenDataSource(d, encoding)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrLayerMap, err)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported datasource type %T", ErrLayerMap, dsInput)
	}

	var layer *Layer
	switch lk := o.Layer.(type) {
	case nil:
		layer, err = ds.Layer(0)
	case int:
		layer, err = ds.Layer(lk)
	case string:
		layer, err = ds.Layer(lk)
	default:
		return nil, fmt.Errorf("%w: invalid layer key %T", ErrLayerMap, o.Layer)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLayerMap, err)
	}

	lm := &LayerMapping{
		Model:           model,
		DS:              ds,
		Layer:           layer,
		Mapping:         mapping,
		Encoding:        encoding,
		Transform:       doTransform,
		TransactionMode: txMode,
		Registry:        o.Registry,
		DB:              o.DB,
		fkFields:        map[string]fkMapEntry{},
		scalarMap:       map[string]scalarMapEntry{},
	}

	if o.Unique != nil {
		uFields, err := parseUniqueFields(o.Unique, model)
		if err != nil {
			return nil, err
		}
		lm.Unique = uFields
	}

	if err := lm.validateMapping(layer, mapping); err != nil {
		return nil, err
	}
	if err := lm.initSRS(o.SourceSRS); err != nil {
		return nil, err
	}
	return lm, nil
}

func parseUniqueFields(u any, model *orm.ModelMeta) ([]string, error) {
	var raw []string
	switch v := u.(type) {
	case string:
		raw = []string{v}
	case []string:
		raw = v
	case [2]string:
		raw = []string{v[0], v[1]}
	default:
		return nil, fmt.Errorf("TypeError: `unique` keyword must be set with a string, list or tuple")
	}
	for _, fn := range raw {
		f := modelFieldByName(model, fn)
		if f == nil {
			return nil, fmt.Errorf("ValueError: Unique model field %q does not exist", fn)
		}
	}
	return raw, nil
}

func modelFieldByName(meta *orm.ModelMeta, name string) orm.Field {
	if meta == nil {
		return nil
	}
	for _, f := range meta.Fields {
		if f.Name() == name {
			return f
		}
	}
	return nil
}

func (lm *LayerMapping) validateMapping(layer *Layer, mapping map[string]any) error {
	layerFields := map[string]bool{}
	for _, fn := range layer.Fields() {
		layerFields[fn] = true
	}

	for modelFieldName, mapVal := range mapping {
		f := modelFieldByName(lm.Model, modelFieldName)
		if f == nil {
			return fmt.Errorf("%w: Model field %q does not exist in %s", ErrLayerMap, modelFieldName, lm.Model.ObjectName)
		}
		if fk, isFK := f.(*orm.ForeignKey); isFK {
			subMap, ok := mapVal.(map[string]string)
			if !ok {
				// Also allow map[string]any
				if anyMap, ok2 := mapVal.(map[string]any); ok2 {
					subMap = map[string]string{}
					for k, v := range anyMap {
						subMap[k] = fmt.Sprintf("%v", v)
					}
				} else {
					return fmt.Errorf("TypeError: ForeignKey mapping must be a dictionary, got %T", mapVal)
				}
			}
			relMeta := fk.TargetMeta
			for relField, ogrCol := range subMap {
				if relMeta != nil && modelFieldByName(relMeta, relField) == nil {
					return fmt.Errorf("%w: ForeignKey model field %q does not exist", ErrLayerMap, relField)
				}
				if !layerFields[ogrCol] {
					return fmt.Errorf("%w: ForeignKey OGR field %q does not exist in layer", ErrLayerMap, ogrCol)
				}
			}
			lm.fkFields[modelFieldName] = fkMapEntry{fkField: fk, relMeta: relMeta, subMap: subMap}
			continue
		}

		ogrStr, ok := mapVal.(string)
		if !ok {
			return fmt.Errorf("%w: mapping value for %q must be a string", ErrLayerMap, modelFieldName)
		}
		if sf, isSF := f.(SpatialField); isSF {
			upperOGR := strings.ToUpper(strings.TrimSpace(ogrStr))
			switch upperOGR {
			case "POINT", "LINESTRING", "POLYGON", "MULTIPOINT", "MULTILINESTRING", "MULTIPOLYGON", "GEOMETRYCOLLECTION", "GEOMETRY",
				"POINT25D", "LINESTRING25D", "POLYGON25D", "MULTIPOINT25D", "MULTILINESTRING25D", "MULTIPOLYGON25D":
			default:
				return fmt.Errorf("%w: invalid OGR geometry type %q", ErrLayerMap, ogrStr)
			}
			lm.geomField = sf
			lm.geomOGRType = upperOGR
			continue
		}
		if !layerFields[ogrStr] {
			return fmt.Errorf("%w: OGR field %q does not exist in layer", ErrLayerMap, ogrStr)
		}
		lm.scalarMap[modelFieldName] = scalarMapEntry{field: f, ogrField: ogrStr}
	}
	return nil
}

func (lm *LayerMapping) initSRS(sourceSRS any) error {
	if sourceSRS != nil {
		s, err := NewSpatialReference(sourceSRS)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLayerMap, err)
		}
		lm.SourceSRS = s
	} else if lm.Layer.SRS != nil {
		lm.SourceSRS = lm.Layer.SRS
	}

	if !lm.Transform {
		return nil
	}
	if lm.SourceSRS == nil {
		return fmt.Errorf("%w: Layer does not have SpatialReference and no `source_srs` given", ErrLayerMap)
	}
	if lm.geomField != nil && lm.geomField.SRID() > 0 {
		targetSRS, err := NewSpatialReference(lm.geomField.SRID())
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLayerMap, err)
		}
		ct, err := NewCoordTransform(lm.SourceSRS, targetSRS)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLayerMap, err)
		}
		lm.CoordTransform = ct
	}
	return nil
}

// CheckSRS verifies SRS configuration when Transform is enabled.
func (lm *LayerMapping) CheckSRS() error {
	if lm.Transform && lm.SourceSRS == nil {
		return fmt.Errorf("%w: No source SRS available", ErrLayerMap)
	}
	return nil
}

var errLayerMapRollback = errors.New("layermap atomic rollback")

type layerMapDBErr struct {
	err error
}

func (e *layerMapDBErr) Error() string { return e.err.Error() }
func (e *layerMapDBErr) Unwrap() error { return e.err }

// Save iterates features in the OGR layer and persists model rows.
func (lm *LayerMapping) Save(opts ...LayerSaveOptions) error {
	var o LayerSaveOptions
	if len(opts) > 0 {
		o = opts[0]
	} else {
		o.Silent = true
	}
	if o.Stream == nil {
		o.Stream = os.Stdout
	}
	if o.FIDRange != nil && o.Step > 0 {
		return fmt.Errorf("%w: `fid_range` and `step` cannot be used simultaneously", ErrLayerMap)
	}

	feats := lm.Layer.Features()
	startIdx := 0
	endIdx := len(feats)
	if o.FIDRange != nil {
		fr, err := parseFIDRange(o.FIDRange, len(feats))
		if err != nil {
			return err
		}
		startIdx, endIdx = fr[0], fr[1]
	}

	qs := orm.NewQuerySet[*orm.DynamicModel](lm.DB, lm.Model)
	ctx := context.Background()

	runBatch := func(runCtx context.Context, strict bool, atomicTx bool) error {
		stepCount := 0
		dbAborted := false
		for i := startIdx; i < endIdx; i++ {
			feat := feats[i]
			if atomicTx && dbAborted {
				if !o.Silent {
					fmt.Fprintf(o.Stream, "Failed feature %d: transaction aborted\n", feat.FID)
				}
				continue
			}
			if err := lm.saveFeature(runCtx, qs, feat, strict); err != nil {
				if strict {
					return err
				}
				var dbErr *layerMapDBErr
				if atomicTx && errors.As(err, &dbErr) {
					dbAborted = true
				}
				if !o.Silent {
					fmt.Fprintf(o.Stream, "Failed feature %d: %v\n", feat.FID, err)
				}
				continue
			}
			stepCount++
			if o.Step > 0 && stepCount%o.Step == 0 && o.Progress && !o.Silent {
				fmt.Fprintf(o.Stream, "Saved %d features...\n", stepCount)
			}
		}
		if atomicTx && dbAborted {
			return errLayerMapRollback
		}
		if !o.Silent {
			fmt.Fprintf(o.Stream, "Saved %d features.\n", stepCount)
		}
		return nil
	}

	if lm.TransactionMode == "commit_on_success" && lm.DB != nil {
		err := conn.Atomic(ctx, lm.DB, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return runBatch(txCtx, o.Strict, true)
		})
		if errors.Is(err, errLayerMapRollback) && !o.Strict {
			return nil
		}
		return err
	}
	return runBatch(ctx, o.Strict, false)
}

func parseFIDRange(r any, n int) ([2]int, error) {
	var start, end int
	switch v := r.(type) {
	case FIDRange:
		if v.HasStart {
			start = v.Start
		}
		if v.HasEnd {
			end = v.End
		} else {
			end = n
		}
	case [2]int:
		start, end = v[0], v[1]
	case []int:
		if len(v) != 2 {
			return [2]int{}, fmt.Errorf("%w: fid_range must have length 2", ErrLayerMap)
		}
		start, end = v[0], v[1]
	default:
		return [2]int{}, fmt.Errorf("TypeError: fid_range must be a 2-tuple or FIDRange, got %T", r)
	}
	if start < 0 {
		start = 0
	}
	if end > n {
		end = n
	}
	if start > end {
		start = end
	}
	return [2]int{start, end}, nil
}

func (lm *LayerMapping) saveFeature(ctx context.Context, qs *orm.QuerySet[*orm.DynamicModel], feat *Feature, strict bool) error {
	values := orm.KV{}

	// 1. Scalar fields
	for _, entry := range lm.scalarMap {
		raw, err := feat.Get(entry.ogrField)
		if err != nil {
			return err
		}
		converted, err := convertOGRFieldVal(entry.field, raw)
		if err != nil {
			return err
		}
		values[entry.field.Attname()] = converted
	}

	// 2. ForeignKey fields
	for _, entry := range lm.fkFields {
		if entry.relMeta == nil {
			return fmt.Errorf("%w: unresolved ForeignKey %s", ErrMissingForeignKey, entry.fkField.Name())
		}
		relQS := orm.NewQuerySet[*orm.DynamicModel](lm.DB, entry.relMeta)
		kv := orm.KV{}
		for relF, ogrCol := range entry.subMap {
			v, err := feat.Get(ogrCol)
			if err != nil {
				return err
			}
			kv[relF] = v
		}
		relObj, err := relQS.Filter(kv).Get(ctx)
		if err != nil || relObj == nil {
			return fmt.Errorf("%w: missing ForeignKey for %v: %v", ErrMissingForeignKey, entry.subMap, err)
		}
		values[entry.fkField.Attname()] = relObj.PK()
	}

	// 3. Geometry field
	var featGeom *GEOSGeometry
	if lm.geomField != nil {
		ogrG := feat.Geom
		if ogrG != nil {
			g := ogrG.GEOS()
			if g != nil {
				if lm.CoordTransform != nil && lm.Transform {
					if tr, err := g.Transform(lm.geomField.SRID(), true); err == nil {
						g = tr
					}
				} else if lm.geomField.SRID() > 0 && !g.HasSRID() {
					g.SetSRID(lm.geomField.SRID())
				}
				g = coerceGeometryType(g, lm.geomOGRType, lm.geomField.GeomType())
				featGeom = g
				values[lm.geomField.Attname()] = g
			}
		}
	}

	// 4. Unique check & geometry accumulation
	if len(lm.Unique) > 0 {
		uKV := orm.KV{}
		for _, uf := range lm.Unique {
			f := modelFieldByName(lm.Model, uf)
			if f != nil {
				uKV[uf] = values[f.Attname()]
			}
		}
		existing, err := qs.Filter(uKV).Get(ctx)
		if err == nil && existing != nil {
			if lm.geomField != nil && featGeom != nil {
				curVal, _ := existing.GetFieldValue(lm.geomField.Attname())
				var curGeom *GEOSGeometry
				switch cg := curVal.(type) {
				case *GEOSGeometry:
					curGeom = cg
				case string:
					curGeom, _ = NewGEOSGeometry(cg)
				}
				merged := mergeIntoMulti(curGeom, featGeom)
				_, err := qs.Filter(orm.KV{"pk": existing.PK()}).Update(ctx, orm.KV{lm.geomField.Attname(): merged})
				if err != nil {
					return &layerMapDBErr{err: err}
				}
				return nil
			}
			return nil
		}
	}

	_, err := qs.Create(ctx, values)
	if err != nil {
		return &layerMapDBErr{err: err}
	}
	return nil
}

func convertOGRFieldVal(f orm.Field, raw any) (any, error) {
	if raw == nil {
		return nil, nil
	}
	it := f.InternalType()
	switch it {
	case "DecimalField":
		var fval float64
		switch v := raw.(type) {
		case float64:
			fval = v
		case float32:
			fval = float64(v)
		case int:
			fval = float64(v)
		case int64:
			fval = float64(v)
		case string:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return nil, fmt.Errorf("%w: %q", ErrInvalidDecimal, v)
			}
			fval = parsed
		default:
			return nil, fmt.Errorf("%w: %v", ErrInvalidDecimal, raw)
		}
		if math.IsNaN(fval) || math.IsInf(fval, 0) {
			return nil, fmt.Errorf("%w: non-finite float", ErrInvalidDecimal)
		}
		// Inspect MaxDigits / DecimalPlaces if Field exposes BaseField via reflection
		maxDigits, decPlaces := fieldDecimalLimits(f)
		roundedStr := fmt.Sprintf("%.*f", decPlaces, fval)
		if maxDigits > 0 {
			digitsOnly := strings.ReplaceAll(strings.TrimLeft(roundedStr, "-+"), ".", "")
			if len(digitsOnly) > maxDigits {
				return nil, fmt.Errorf("%w: %s exceeds max_digits=%d", ErrInvalidDecimal, roundedStr, maxDigits)
			}
		}
		return roundedStr, nil

	case "CharField", "TextField", "SlugField":
		s := fmt.Sprintf("%v", raw)
		if ml := fieldMaxLength(f); ml > 0 && len(s) > ml {
			return nil, fmt.Errorf("%w: string length %d exceeds max_length=%d", ErrInvalidString, len(s), ml)
		}
		return s, nil

	case "DateTimeField":
		if s, ok := raw.(string); ok {
			s = strings.TrimSpace(s)
			for _, layout := range []string{
				time.RFC3339Nano,
				"2006-01-02T15:04:05-0700",
				"2006-01-02T15:04:05Z07:00",
				"2006-01-02T15:04:05",
				"2006-01-02 15:04:05",
			} {
				if parsed, err := time.Parse(layout, s); err == nil {
					return parsed.UTC(), nil
				}
			}
		}
		return raw, nil

	default:
		return raw, nil
	}
}

func fieldDecimalLimits(f orm.Field) (int, int) {
	rv := reflect.ValueOf(f)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return 0, 2
	}
	bf := rv.FieldByName("BaseField")
	if !bf.IsValid() {
		return 0, 2
	}
	md := bf.FieldByName("MaxDigits")
	dp := bf.FieldByName("DecimalPlaces")
	m, d := 0, 2
	if md.IsValid() {
		m = int(md.Int())
	}
	if dp.IsValid() {
		d = int(dp.Int())
	}
	return m, d
}

func fieldMaxLength(f orm.Field) int {
	rv := reflect.ValueOf(f)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return 0
	}
	bf := rv.FieldByName("BaseField")
	if !bf.IsValid() {
		return 0
	}
	ml := bf.FieldByName("MaxLength")
	if ml.IsValid() {
		return int(ml.Int())
	}
	return 0
}

func coerceGeometryType(g *GEOSGeometry, targetOGR, targetField string) *GEOSGeometry {
	if g == nil {
		return nil
	}
	t := strings.ToUpper(targetOGR)
	if t == "" {
		t = strings.ToUpper(targetField)
	}
	gt := strings.ToUpper(g.GeomType())
	switch t {
	case "MULTIPOLYGON":
		if gt == "POLYGON" {
			if mp, err := NewMultiPolygon(g); err == nil {
				if g.HasSRID() {
					mp.SetSRID(g.SRID())
				}
				return mp
			}
		}
	case "MULTILINESTRING":
		if gt == "LINESTRING" {
			if ml, err := NewMultiLineString(g); err == nil {
				if g.HasSRID() {
					ml.SetSRID(g.SRID())
				}
				return ml
			}
		}
	case "MULTIPOINT":
		if gt == "POINT" {
			if mp, err := NewMultiPoint(g); err == nil {
				if g.HasSRID() {
					mp.SetSRID(g.SRID())
				}
				return mp
			}
		}
	case "GEOMETRYCOLLECTION":
		if gt != "GEOMETRYCOLLECTION" {
			if gc, err := NewGeometryCollection(g); err == nil {
				if g.HasSRID() {
					gc.SetSRID(g.SRID())
				}
				return gc
			}
		}
	}
	return g
}

func mergeIntoMulti(existing, addition *GEOSGeometry) *GEOSGeometry {
	if existing == nil {
		return addition
	}
	if addition == nil {
		return existing
	}
	parts := append([]*GEOSGeometry{}, existing.Geoms()...)
	if len(parts) == 0 {
		parts = []*GEOSGeometry{existing}
	}
	addParts := addition.Geoms()
	if len(addParts) == 0 {
		addParts = []*GEOSGeometry{addition}
	}
	parts = append(parts, addParts...)

	var res *GEOSGeometry
	var err error
	switch existing.GeomType() {
	case "MultiPolygon":
		res, err = NewMultiPolygon(parts...)
	case "MultiLineString":
		res, err = NewMultiLineString(parts...)
	case "MultiPoint":
		res, err = NewMultiPoint(parts...)
	default:
		res, err = NewGeometryCollection(parts...)
	}
	if err != nil {
		return existing
	}
	if existing.HasSRID() {
		res.SetSRID(existing.SRID())
	}
	return res
}
