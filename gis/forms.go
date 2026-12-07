package gis

import (
	"fmt"
	"html"
	"strings"
)

// GeometryWidget defines the interface for GeoDjango form widgets.
type GeometryWidget interface {
	TemplateName() string
	MapSRID() int
	Supports3D() bool
	Serialize(val any) string
	Deserialize(val string) (*GEOSGeometry, error)
	Render(name string, val any, attrs map[string]string) string
	MediaCSS() []string
	MediaJS() []string
}

// BaseGeometryWidget renders GeoJSON/WKT textareas or OpenLayers/OSM maps.
type BaseGeometryWidget struct {
	GeomType       string
	MapSRIDVal     int
	DisplayRaw     bool
	Is3DSupported  bool
	Template       string
	Attrs          map[string]string
	MaxCollections int
	DefaultLon     float64
	DefaultLat     float64
	DefaultZoom    int
}

func NewBaseGeometryWidget(attrs ...map[string]string) *BaseGeometryWidget {
	a := map[string]string{}
	if len(attrs) > 0 && attrs[0] != nil {
		for k, v := range attrs[0] {
			a[k] = v
		}
	}
	return &BaseGeometryWidget{
		GeomType:       "GEOMETRY",
		MapSRIDVal:     4326,
		Is3DSupported:  false,
		Template:       "gis/openlayers.html",
		Attrs:          a,
		MaxCollections: MaxGeomCollections,
	}
}

// OpenLayersWidget renders OpenLayers map widget (map_srid=3857, template=gis/openlayers.html).
func NewOpenLayersWidget(attrs ...map[string]string) *BaseGeometryWidget {
	w := NewBaseGeometryWidget(attrs...)
	w.MapSRIDVal = 3857
	w.Template = "gis/openlayers.html"
	w.DefaultLon = 5
	w.DefaultLat = 47
	w.DefaultZoom = 12
	return w
}

// OSMWidget renders OpenStreetMap widget extending OpenLayersWidget.
func NewOSMWidget(attrs ...map[string]string) *BaseGeometryWidget {
	w := NewOpenLayersWidget(attrs...)
	w.Template = "gis/openlayers-osm.html"
	w.DefaultLon = 5
	w.DefaultLat = 47
	w.DefaultZoom = 12
	return w
}

// TextInputWidget represents a plain text input without custom serialize/deserialize.
type TextInputWidget struct {
	Attrs map[string]string
}

func (w *TextInputWidget) TemplateName() string                { return "django/forms/widgets/text.html" }
func (w *TextInputWidget) MapSRID() int                        { return 4326 }
func (w *TextInputWidget) Supports3D() bool                    { return false }
func (w *TextInputWidget) Serialize(val any) string            { return formatWidgetVal(val) }
func (w *TextInputWidget) Deserialize(s string) (*GEOSGeometry, error) { return NewGEOSGeometry(s) }
func (w *TextInputWidget) MediaCSS() []string                  { return nil }
func (w *TextInputWidget) MediaJS() []string                   { return nil }
func (w *TextInputWidget) Render(name string, val any, attrs map[string]string) string {
	s := formatWidgetVal(val)
	id := "id_" + name
	if v, ok := attrs["id"]; ok && v != "" {
		id = v
	}
	return fmt.Sprintf(`<input type="text" name="%s" id="%s" value="%s">`, html.EscapeString(name), html.EscapeString(id), html.EscapeString(s))
}

func (w *BaseGeometryWidget) TemplateName() string { return w.Template }
func (w *BaseGeometryWidget) MapSRID() int         { return w.MapSRIDVal }
func (w *BaseGeometryWidget) Supports3D() bool     { return w.Is3DSupported }

func (w *BaseGeometryWidget) MediaCSS() []string {
	if strings.Contains(w.Template, "openlayers") {
		return []string{"gis/css/ol3.css"}
	}
	return nil
}

func (w *BaseGeometryWidget) MediaJS() []string {
	if strings.Contains(w.Template, "openlayers") {
		return []string{"gis/js/OLMapWidget.js"}
	}
	return nil
}

func (w *BaseGeometryWidget) Serialize(val any) string {
	if val == nil {
		return ""
	}
	g, ok := val.(*GEOSGeometry)
	if !ok {
		parsed, err := NewGEOSGeometry(val, WithMaxGeomCollections(w.MaxCollections))
		if err != nil {
			return ""
		}
		g = parsed
	}
	if g == nil {
		return ""
	}
	if w.MapSRIDVal > 0 && g.HasSRID() && g.SRID() != w.MapSRIDVal {
		if t, err := g.Transform(w.MapSRIDVal, true); err == nil {
			g = t
		}
	}
	return g.GeoJSON()
}

func (w *BaseGeometryWidget) Deserialize(val string) (*GEOSGeometry, error) {
	t := strings.TrimSpace(val)
	if t == "" {
		return nil, nil
	}
	g, err := NewGEOSGeometry(t, WithMaxGeomCollections(w.MaxCollections))
	if err != nil {
		return nil, err
	}
	if !g.HasSRID() {
		g.SetSRID(w.MapSRIDVal)
	}
	return g, nil
}

func (w *BaseGeometryWidget) Render(name string, val any, attrs map[string]string) string {
	merged := map[string]string{
		"name":         name,
		"id":           "id_" + name,
		"geom_type":    w.GeomType,
		"map_srid":     fmt.Sprintf("%d", w.MapSRIDVal),
		"display_raw":  fmt.Sprintf("%t", w.DisplayRaw),
		"default_lon":  fmt.Sprintf("%g", w.DefaultLon),
		"default_lat":  fmt.Sprintf("%g", w.DefaultLat),
		"default_zoom": fmt.Sprintf("%d", w.DefaultZoom),
	}
	for k, v := range w.Attrs {
		merged[k] = v
	}
	for k, v := range attrs {
		merged[k] = v
	}
	serialized := w.Serialize(val)
	if s, ok := val.(string); ok && serialized == "" {
		serialized = s
	}
	return fmt.Sprintf(
		`<div id="%s_div_map" class="dj_map_wrapper"><div id="%s_map" class="dj_map"></div><textarea id="%s" class="vSerializedField required" name="%s" data-geom-type="%s" data-map-srid="%s" data-default-lon="%s" data-default-lat="%s" data-default-zoom="%s">%s</textarea></div>`,
		html.EscapeString(merged["id"]),
		html.EscapeString(merged["id"]),
		html.EscapeString(merged["id"]),
		html.EscapeString(name),
		html.EscapeString(merged["geom_type"]),
		html.EscapeString(merged["map_srid"]),
		html.EscapeString(merged["default_lon"]),
		html.EscapeString(merged["default_lat"]),
		html.EscapeString(merged["default_zoom"]),
		html.EscapeString(serialized),
	)
}

func formatWidgetVal(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case *GEOSGeometry:
		if v == nil {
			return ""
		}
		return v.EWKT()
	case string:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// --- GIS Form Fields ---

// GISFormField implements Django's django.contrib.gis.forms.fields.GeometryField and subclasses.
type GISFormField struct {
	GeomType       string
	SRID           int
	Required       bool
	Widget         GeometryWidget
	MaxCollections int
	ErrorMessages  map[string]string
}

type GISFormFieldOption func(*GISFormField)

func WithFormSRID(srid int) GISFormFieldOption {
	return func(f *GISFormField) { f.SRID = srid }
}
func WithFormRequired(req bool) GISFormFieldOption {
	return func(f *GISFormField) { f.Required = req }
}
func WithFormWidget(w GeometryWidget) GISFormFieldOption {
	return func(f *GISFormField) { f.Widget = w }
}
func WithFormGeomType(gt string) GISFormFieldOption {
	return func(f *GISFormField) { f.GeomType = strings.ToUpper(gt) }
}
func WithFormMaxCollections(n int) GISFormFieldOption {
	return func(f *GISFormField) { f.MaxCollections = n }
}

func newFormGeomField(geomType string, opts ...GISFormFieldOption) *GISFormField {
	f := &GISFormField{
		GeomType:       geomType,
		SRID:           4326,
		Required:       true,
		Widget:         NewOpenLayersWidget(),
		MaxCollections: MaxGeomCollections,
		ErrorMessages: map[string]string{
			"required":          "No geometry value provided.",
			"invalid_geom":      "Invalid geometry value.",
			"invalid_geom_type": "Invalid geometry type.",
			"transform_error":   "An error occurred when transforming the geometry to the SRID of the geometry form field.",
		},
	}
	if w, ok := f.Widget.(*BaseGeometryWidget); ok {
		w.GeomType = geomType
	}
	for _, opt := range opts {
		if opt != nil {
			opt(f)
		}
	}
	if w, ok := f.Widget.(*BaseGeometryWidget); ok {
		w.GeomType = f.GeomType
		if f.MaxCollections != 0 {
			w.MaxCollections = f.MaxCollections
		}
	}
	return f
}

func FormGeometryField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("GEOMETRY", opts...)
}
func FormPointField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("POINT", opts...)
}
func FormLineStringField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("LINESTRING", opts...)
}
func FormPolygonField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("POLYGON", opts...)
}
func FormMultiPointField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("MULTIPOINT", opts...)
}
func FormMultiLineStringField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("MULTILINESTRING", opts...)
}
func FormMultiPolygonField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("MULTIPOLYGON", opts...)
}
func FormGeometryCollectionField(opts ...GISFormFieldOption) *GISFormField {
	return newFormGeomField("GEOMETRYCOLLECTION", opts...)
}

func (f *GISFormField) PrepareValue(val any) any {
	if val == nil || val == "" {
		return nil
	}
	if g, ok := val.(*GEOSGeometry); ok {
		return g
	}
	if s, ok := val.(string); ok {
		if g, err := f.ToPython(s); err == nil {
			return g
		}
		return s
	}
	return val
}

func (f *GISFormField) ToPython(val any) (*GEOSGeometry, error) {
	if val == nil {
		return nil, nil
	}
	if g, ok := val.(*GEOSGeometry); ok {
		if g == nil {
			return nil, nil
		}
		return g.Clone(), nil
	}
	s, ok := val.(string)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrValidation, f.ErrorMessages["invalid_geom"])
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	// Reject /vsi paths and raster dicts
	if strings.HasPrefix(s, "/vsi") {
		return nil, fmt.Errorf("%w: %s", ErrValidation, f.ErrorMessages["invalid_geom"])
	}

	var g *GEOSGeometry
	var err error
	if _, isText := f.Widget.(*TextInputWidget); !isText && f.Widget != nil {
		g, err = f.Widget.Deserialize(s)
	} else {
		g, err = NewGEOSGeometry(s, WithMaxGeomCollections(f.MaxCollections))
	}
	if err != nil || g == nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, f.ErrorMessages["invalid_geom"])
	}
	if !g.HasSRID() && f.Widget != nil {
		g.SetSRID(f.Widget.MapSRID())
	}
	return g, nil
}

func (f *GISFormField) Clean(val any) (*GEOSGeometry, error) {
	g, err := f.ToPython(val)
	if err != nil {
		return nil, err
	}
	if g == nil {
		if f.Required {
			return nil, fmt.Errorf("%w: %s", ErrValidation, f.ErrorMessages["required"])
		}
		return nil, nil
	}
	if strings.ToUpper(g.GeomType()) != strings.ToUpper(f.GeomType) && f.GeomType != "GEOMETRY" {
		return nil, fmt.Errorf("%w: %s", ErrValidation, f.ErrorMessages["invalid_geom_type"])
	}
	if f.SRID > 0 && g.HasSRID() && g.SRID() != f.SRID {
		t, err := g.Transform(f.SRID, true)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrValidation, f.ErrorMessages["transform_error"])
		}
		g = t
	} else if !g.HasSRID() && f.SRID > 0 {
		g.SetSRID(f.SRID)
	}
	return g, nil
}

func (f *GISFormField) HasChanged(initial, data any) bool {
	if initial == nil && (data == nil || data == "") {
		return false
	}
	gInit, _ := f.ToPython(initial)
	gData, err := f.ToPython(data)
	if err != nil {
		return true
	}
	if gInit == nil && gData == nil {
		return false
	}
	if gInit == nil || gData == nil {
		return true
	}
	// Compare transformed to same SRID or exact coordinates
	if gInit.HasSRID() && gData.HasSRID() && gInit.SRID() != gData.SRID() {
		if t, err := gData.Transform(gInit.SRID(), true); err == nil {
			gData = t
		}
	}
	return !gInit.EqualsExact(gData, 1e-6)
}
