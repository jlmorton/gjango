package gis

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"strings"

	"github.com/jlmorton/gjango/orm"
)

// KMLSource represents a (AppLabel, ModelName, FieldName) triple for KMLSitemap / KMZSitemap.
type KMLSource struct {
	AppLabel  string
	ModelName string
	FieldName string
}

// KMLSitemap generates KML sitemap index and KML/KMZ document feeds matching Django's KMLSitemap & KMZSitemap.
type KMLSitemap struct {
	GeoFormat string
	Locations []KMLSource
}

// NewKMLSitemap builds a KMLSitemap discovering GeometryFields from the provided models/sources.
func NewKMLSitemap(sources ...any) (*KMLSitemap, error) {
	return buildKMLSitemap("kml", sources...)
}

// NewKMZSitemap builds a KMZSitemap discovering GeometryFields from the provided models/sources.
func NewKMZSitemap(sources ...any) (*KMLSitemap, error) {
	return buildKMLSitemap("kmz", sources...)
}

func buildKMLSitemap(geoFmt string, sources ...any) (*KMLSitemap, error) {
	var locs []KMLSource
	for _, src := range sources {
		switch s := src.(type) {
		case *orm.ModelMeta:
			for _, f := range s.Fields {
				if _, ok := f.(SpatialField); ok {
					locs = append(locs, KMLSource{
						AppLabel:  s.AppLabel,
						ModelName: s.ModelName,
						FieldName: f.Name(),
					})
				}
			}
		case KMLSource:
			locs = append(locs, s)
		case [3]string:
			locs = append(locs, KMLSource{AppLabel: s[0], ModelName: s[1], FieldName: s[2]})
		case []string:
			if len(s) != 3 {
				return nil, fmt.Errorf("ValueError: Must specify a 3-tuple of (app_label, module_name, field_name)")
			}
			locs = append(locs, KMLSource{AppLabel: s[0], ModelName: s[1], FieldName: s[2]})
		default:
			return nil, fmt.Errorf("TypeError: KML Sources must be a model or a 3-tuple")
		}
	}
	return &KMLSitemap{
		GeoFormat: geoFmt,
		Locations: locs,
	}, nil
}

// RenderSitemapXML generates a Google Geo Sitemap XML document referencing KML/KMZ endpoints.
func (s *KMLSitemap) RenderSitemapXML(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:geo="http://www.google.com/geo/schemas/sitemap/1.0">`)
	for _, loc := range s.Locations {
		url := fmt.Sprintf("%s/sitemaps/%s/%s/%s/%s/", baseURL, s.GeoFormat, loc.AppLabel, loc.ModelName, loc.FieldName)
		buf.WriteString("<url>")
		fmt.Fprintf(&buf, "<loc>%s</loc>", html.EscapeString(url))
		fmt.Fprintf(&buf, "<geo:geo><geo:format>%s</geo:format></geo:geo>", html.EscapeString(s.GeoFormat))
		buf.WriteString("</url>")
	}
	buf.WriteString("</urlset>")
	return buf.String()
}

// KMLPlacemark represents an item rendered inside RenderKML / RenderKMZ.
type KMLPlacemark struct {
	Name        string
	Description string
	Geom        *GEOSGeometry
}

// RenderKML produces KML XML for a slice of placemarks.
func RenderKML(placemarks []KMLPlacemark) string {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<kml xmlns="http://www.opengis.net/kml/2.2"><Document>`)
	for _, pm := range placemarks {
		buf.WriteString("<Placemark>")
		fmt.Fprintf(&buf, "<name>%s</name>", html.EscapeString(pm.Name))
		if pm.Description != "" {
			fmt.Fprintf(&buf, "<description>%s</description>", html.EscapeString(pm.Description))
		}
		if pm.Geom != nil {
			g := pm.Geom
			if g.HasSRID() && g.SRID() != 4326 {
				if tr, err := g.Transform(4326, true); err == nil {
					g = tr
				}
			}
			buf.WriteString(g.KML())
		}
		buf.WriteString("</Placemark>")
	}
	buf.WriteString(`</Document></kml>`)
	return buf.String()
}

// RenderKMZ packages RenderKML output into a compressed ZIP archive with doc.kml.
func RenderKMZ(placemarks []KMLPlacemark) ([]byte, error) {
	kml := RenderKML(placemarks)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("doc.kml")
	if err != nil {
		return nil, err
	}
	if _, err := w.Write([]byte(kml)); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
