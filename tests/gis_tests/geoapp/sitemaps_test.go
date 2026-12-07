package geoapp

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoSitemap(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()

	t.Run("GeoSitemapTest/test_geositemap_kml", func(t *testing.T) {
		ks, err := gis.NewKMLSitemap(m.City, m.Country)
		testutil.AssertNoError(t, err)
		idxXML := ks.RenderSitemapXML("http://example.com")
		if !strings.Contains(idxXML, "/sitemaps/kml/geoapp/city/point/") {
			t.Fatalf("missing city point url in %s", idxXML)
		}
		kmzMap, err := gis.NewKMZSitemap(m.City)
		testutil.AssertNoError(t, err)
		if !strings.Contains(kmzMap.RenderSitemapXML("http://example.com"), "/sitemaps/kmz/geoapp/city/point/") {
			t.Fatal("missing kmz url")
		}

		cities, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.City).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		var pms []gis.KMLPlacemark
		for _, c := range cities {
			n, _ := c.GetFieldValue("name")
			p, _ := c.GetFieldValue("point")
			pms = append(pms, gis.KMLPlacemark{Name: n.(string), Geom: p.(*gis.GEOSGeometry)})
		}
		kml := gis.RenderKML(pms)
		if !strings.Contains(kml, "<Placemark>") || !strings.Contains(kml, "<Point>") {
			t.Fatalf("invalid KML: %s", kml)
		}
		kmzBytes, err := gis.RenderKMZ(pms)
		testutil.AssertNoError(t, err)
		zr, err := zip.NewReader(bytes.NewReader(kmzBytes), int64(len(kmzBytes)))
		testutil.AssertNoError(t, err)
		if len(zr.File) != 1 || zr.File[0].Name != "doc.kml" {
			t.Fatal("expected doc.kml in kmz")
		}
	})
}
