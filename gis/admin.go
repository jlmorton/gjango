package gis

// GISModelAdmin provides GeoDjango ModelAdmin defaults using OSMWidget.
type GISModelAdmin struct {
	GISWidget        *BaseGeometryWidget
	MapWidth         int
	MapHeight        int
	ExtraJS          []string
	DefaultLon       float64
	DefaultLat       float64
	DefaultZoom      int
	DisplayWKT       bool
	Modifiable       bool
}

// NewGISModelAdmin creates a GISModelAdmin configured with OSMWidget matching Django's GISModelAdmin.
func NewGISModelAdmin() *GISModelAdmin {
	w := NewOSMWidget()
	return &GISModelAdmin{
		GISWidget:   w,
		MapWidth:    600,
		MapHeight:   400,
		DefaultLon:  w.DefaultLon,
		DefaultLat:  w.DefaultLat,
		DefaultZoom: w.DefaultZoom,
		Modifiable:  true,
	}
}

// FormfieldForDBField returns a GISFormField configured with this admin's GIS widget
// when dbField is a SpatialField.
func (a *GISModelAdmin) FormfieldForDBField(dbField SpatialField, request any) *GISFormField {
	w := NewOSMWidget()
	if a.GISWidget != nil {
		cp := *a.GISWidget
		w = &cp
	}
	w.GeomType = dbField.GeomType()
	w.Is3DSupported = dbField.Dim() > 2
	if dbField.Dim() > 2 && !w.Supports3D() {
		return newFormGeomField(dbField.GeomType(), WithFormSRID(dbField.SRID()), WithFormWidget(&TextInputWidget{}))
	}
	return newFormGeomField(dbField.GeomType(), WithFormSRID(dbField.SRID()), WithFormWidget(w))
}
