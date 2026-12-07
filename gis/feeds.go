package gis

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"strings"
)

// GeoFeedKind identifies Django's GeoRSSFeed, GeoAtom1Feed, or W3CGeoFeed format.
type GeoFeedKind int

const (
	FeedGeoRSS GeoFeedKind = iota
	FeedGeoAtom1
	FeedW3CGeo
)

// GeoFeedItem represents one item in a GeoRSS / GeoAtom / W3CGeo feed.
type GeoFeedItem struct {
	Title       string
	Link        string
	Description string
	UniqueID    string
	Geometry    any // *GEOSGeometry or [4]float64 / []float64 bbox
}

// GeoFeed represents a syndicated feed with spatial geometry metadata.
type GeoFeed struct {
	Kind        GeoFeedKind
	Title       string
	Link        string
	Description string
	Geometry    any
	Items       []GeoFeedItem
}

// RenderXML generates the RSS 2.0 or Atom 1.0 feed XML with georss / geo tags.
func (f *GeoFeed) RenderXML() (string, error) {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")

	if f.Kind == FeedGeoAtom1 {
		buf.WriteString(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:georss="http://www.georss.org/georss">`)
		fmt.Fprintf(&buf, "<title>%s</title>", html.EscapeString(f.Title))
		fmt.Fprintf(&buf, `<link href="%s" rel="alternate"/>`, html.EscapeString(f.Link))
		fmt.Fprintf(&buf, "<id>%s</id>", html.EscapeString(f.Link))
		if err := writeGeoElement(&buf, f.Kind, f.Geometry); err != nil {
			return "", err
		}
		for _, it := range f.Items {
			buf.WriteString("<entry>")
			fmt.Fprintf(&buf, "<title>%s</title>", html.EscapeString(it.Title))
			fmt.Fprintf(&buf, `<link href="%s" rel="alternate"/>`, html.EscapeString(it.Link))
			id := it.UniqueID
			if id == "" {
				id = it.Link
			}
			fmt.Fprintf(&buf, "<id>%s</id>", html.EscapeString(id))
			fmt.Fprintf(&buf, `<summary type="html">%s</summary>`, html.EscapeString(it.Description))
			if err := writeGeoElement(&buf, f.Kind, it.Geometry); err != nil {
				return "", err
			}
			buf.WriteString("</entry>")
		}
		buf.WriteString("</feed>")
		return buf.String(), nil
	}

	// RSS 2.0 (GeoRSS or W3CGeo)
	if f.Kind == FeedW3CGeo {
		buf.WriteString(`<rss version="2.0" xmlns:geo="http://www.w3.org/2003/01/geo/wgs84_pos#">`)
	} else {
		buf.WriteString(`<rss version="2.0" xmlns:georss="http://www.georss.org/georss">`)
	}
	buf.WriteString("<channel>")
	fmt.Fprintf(&buf, "<title>%s</title>", html.EscapeString(f.Title))
	fmt.Fprintf(&buf, "<link>%s</link>", html.EscapeString(f.Link))
	fmt.Fprintf(&buf, "<description>%s</description>", html.EscapeString(f.Description))
	if err := writeGeoElement(&buf, f.Kind, f.Geometry); err != nil {
		return "", err
	}
	for _, it := range f.Items {
		buf.WriteString("<item>")
		fmt.Fprintf(&buf, "<title>%s</title>", html.EscapeString(it.Title))
		fmt.Fprintf(&buf, "<link>%s</link>", html.EscapeString(it.Link))
		fmt.Fprintf(&buf, "<description>%s</description>", html.EscapeString(it.Description))
		id := it.UniqueID
		if id == "" {
			id = it.Link
		}
		fmt.Fprintf(&buf, "<guid>%s</guid>", html.EscapeString(id))
		if err := writeGeoElement(&buf, f.Kind, it.Geometry); err != nil {
			return "", err
		}
		buf.WriteString("</item>")
	}
	buf.WriteString("</channel></rss>")
	// Validate well-formedness
	if err := xml.Unmarshal(buf.Bytes(), new(any)); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func writeGeoElement(buf *bytes.Buffer, kind GeoFeedKind, geom any) error {
	if geom == nil {
		return nil
	}
	if box, ok := toBoxCoords(geom); ok {
		if kind == FeedW3CGeo {
			return fmt.Errorf("ValueError: Only points are allowed in W3CGeoFeed")
		}
		fmt.Fprintf(buf, "<georss:box>%g %g %g %g</georss:box>", box[1], box[0], box[3], box[2])
		return nil
	}
	g, ok := geom.(*GEOSGeometry)
	if !ok {
		return fmt.Errorf("ValueError: invalid feed geometry %T", geom)
	}
	if kind == FeedW3CGeo {
		if g.GeomType() != "Point" {
			return fmt.Errorf("ValueError: Only points are allowed in W3CGeoFeed")
		}
		cs := g.coords.Coords()
		if len(cs) > 0 {
			fmt.Fprintf(buf, "<geo:lat>%g</geo:lat><geo:lon>%g</geo:lon>", cs[0].Y, cs[0].X)
		}
		return nil
	}
	switch g.GeomType() {
	case "Point":
		cs := g.coords.Coords()
		if len(cs) > 0 {
			fmt.Fprintf(buf, "<georss:point>%g %g</georss:point>", cs[0].Y, cs[0].X)
		}
	case "LineString", "LinearRing":
		buf.WriteString("<georss:line>")
		buf.WriteString(formatGeoRSSCoords(g.coords.Coords()))
		buf.WriteString("</georss:line>")
	case "Polygon":
		if len(g.rings) > 0 {
			buf.WriteString("<georss:polygon>")
			buf.WriteString(formatGeoRSSCoords(g.rings[0].coords.Coords()))
			buf.WriteString("</georss:polygon>")
		}
	default:
		// Fallback to envelope box
		ext := g.Extent()
		fmt.Fprintf(buf, "<georss:box>%g %g %g %g</georss:box>", ext[1], ext[0], ext[3], ext[2])
	}
	return nil
}

func toBoxCoords(v any) ([4]float64, bool) {
	switch x := v.(type) {
	case [4]float64:
		return x, true
	case []float64:
		if len(x) == 4 {
			return [4]float64{x[0], x[1], x[2], x[3]}, true
		}
	case [2]*GEOSGeometry:
		if x[0] != nil && x[1] != nil {
			c0, c1 := x[0].coords.Coords(), x[1].coords.Coords()
			if len(c0) > 0 && len(c1) > 0 {
				return [4]float64{c0[0].X, c0[0].Y, c1[0].X, c1[0].Y}, true
			}
		}
	case []*GEOSGeometry:
		if len(x) == 2 && x[0] != nil && x[1] != nil {
			c0, c1 := x[0].coords.Coords(), x[1].coords.Coords()
			if len(c0) > 0 && len(c1) > 0 {
				return [4]float64{c0[0].X, c0[0].Y, c1[0].X, c1[0].Y}, true
			}
		}
	}
	return [4]float64{}, false
}

func formatGeoRSSCoords(cs []Coord) string {
	parts := make([]string, 0, len(cs)*2)
	for _, c := range cs {
		parts = append(parts, fmt.Sprintf("%g %g", c.Y, c.X))
	}
	return strings.Join(parts, " ")
}
