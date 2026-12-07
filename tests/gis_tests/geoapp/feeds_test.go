package geoapp

import (
	"context"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoFeed(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()
	cities, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.City).All().FetchModels(ctx)
	testutil.AssertNoError(t, err)

	var items []gis.GeoFeedItem
	for _, c := range cities {
		n, _ := c.GetFieldValue("name")
		p, _ := c.GetFieldValue("point")
		items = append(items, gis.GeoFeedItem{
			Title:       n.(string),
			Link:        "/cities/" + n.(string),
			Description: n.(string),
			Geometry:    p.(*gis.GEOSGeometry),
		})
	}

	t.Run("GeoFeedTest/test_geofeed_rss", func(t *testing.T) {
		feed := &gis.GeoFeed{
			Kind:  gis.FeedGeoRSS,
			Title: "GeoRSS Feed",
			Link:  "/feeds/rss/",
			Items: items,
		}
		out, err := feed.RenderXML()
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, "<georss:point>") {
			t.Fatalf("missing georss:point in %s", out)
		}
		if err := xml.Unmarshal([]byte(out), new(any)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("GeoFeedTest/test_geofeed_atom", func(t *testing.T) {
		feed := &gis.GeoFeed{
			Kind:  gis.FeedGeoAtom1,
			Title: "GeoAtom Feed",
			Link:  "/feeds/atom/",
			Items: items,
		}
		out, err := feed.RenderXML()
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, `<feed xmlns="http://www.w3.org/2005/Atom"`) || !strings.Contains(out, "<georss:point>") {
			t.Fatalf("invalid Atom feed %s", out)
		}
	})

	t.Run("GeoFeedTest/test_geofeed_w3c", func(t *testing.T) {
		feed := &gis.GeoFeed{
			Kind:  gis.FeedW3CGeo,
			Title: "W3C Geo Feed",
			Link:  "/feeds/w3cgeo/",
			Items: items,
		}
		out, err := feed.RenderXML()
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, "<geo:lat>") || !strings.Contains(out, "<geo:lon>") {
			t.Fatalf("missing geo:lat/lon in %s", out)
		}
		badFeed := &gis.GeoFeed{
			Kind:     gis.FeedW3CGeo,
			Geometry: [4]float64{0, 0, 1, 1},
		}
		if _, err := badFeed.RenderXML(); err == nil {
			t.Fatal("expected ValueError for box in W3CGeoFeed")
		}
	})
}
