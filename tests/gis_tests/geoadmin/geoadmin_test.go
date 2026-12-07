package geoadmin

import (
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoAdmin(t *testing.T) {
	cityMeta := &orm.ModelMeta{
		AppLabel: "geoadmin", ModelName: "city", ObjectName: "City", DBTable: "geoadmin_city",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			gis.PointField("point"),
		},
	}
	pointFieldRaw, err := cityMeta.GetField("point")
	testutil.AssertNoError(t, err)
	pointField := pointFieldRaw.(gis.SpatialField)

	t.Run("GeoAdminTest/test_widget_empty_string", func(t *testing.T) {
		admin := gis.NewGISModelAdmin()
		ff := admin.FormfieldForDBField(pointField, nil)
		rendered := ff.Widget.Render("point", "", nil)
		if !strings.Contains(rendered, `name="point"`) {
			t.Fatalf("unexpected empty render: %s", rendered)
		}
	})

	t.Run("GeoAdminTest/test_widget_invalid_string", func(t *testing.T) {
		admin := gis.NewGISModelAdmin()
		ff := admin.FormfieldForDBField(pointField, nil)
		_, err := ff.Clean("INVALID()")
		if err == nil {
			t.Fatal("expected validation error on INVALID()")
		}
		rendered := ff.Widget.Render("point", "INVALID()", nil)
		if !strings.Contains(rendered, `name="point"`) {
			t.Fatalf("unexpected invalid render: %s", rendered)
		}
	})

	t.Run("GeoAdminTest/test_widget_has_changed", func(t *testing.T) {
		admin := gis.NewGISModelAdmin()
		ff := admin.FormfieldForDBField(pointField, nil)
		initial := gis.NewPointWithSRID(13.4197458572965953, 52.5194108501149799, 4326)
		dataSame := "SRID=3857;POINT(1493879.2754093995 6894592.019687599)"
		dataAlmostSame := "SRID=3857;POINT(1493879.2754093990 6894592.019687590)"
		dataChanged := "SRID=3857;POINT(1493884.0527237 6894593.8111804)"

		if !ff.HasChanged(nil, dataChanged) {
			t.Fatal("expected HasChanged(nil, dataChanged) = true")
		}
		if !ff.HasChanged(initial, "") {
			t.Fatal("expected HasChanged(initial, '') = true")
		}
		if ff.HasChanged(nil, "") {
			t.Fatal("expected HasChanged(nil, '') = false")
		}
		if ff.HasChanged(initial, dataSame) {
			t.Fatal("expected HasChanged(initial, dataSame) = false")
		}
		if ff.HasChanged(initial, dataAlmostSame) {
			t.Fatal("expected HasChanged(initial, dataAlmostSame) = false")
		}
		if !ff.HasChanged(initial, dataChanged) {
			t.Fatal("expected HasChanged(initial, dataChanged) = true")
		}
	})

	t.Run("GeoAdminTest/test_raster_lookup_not_allowed", func(t *testing.T) {
		reg := orm.NewRegistry()
		cityMeta.New = func() orm.Model { return orm.NewDynamicModel(cityMeta) }
		reg.Register(cityMeta)
		tc := ormtest.NewTestCase(t, reg)
		q := orm.NewQuery(cityMeta)
		err := q.AddFilter("point__intersects", "/vsicurl/someurl")
		if err != nil {
			return
		}
		_, _, err = orm.NewSQLCompiler(q, tc.DB().Backend()).AsSQL(true, true)
		if err == nil {
			t.Fatal("expected disallowed raster lookup error for /vsicurl/someurl")
		}
	})

	t.Run("GISAdminTests/test_default_gis_widget_kwargs", func(t *testing.T) {
		admin := gis.NewGISModelAdmin()
		ff := admin.FormfieldForDBField(pointField, nil)
		w := ff.Widget.(*gis.BaseGeometryWidget)
		if w.DefaultLat != 47 || w.DefaultLon != 5 || w.DefaultZoom != 12 {
			t.Fatalf("got (%v, %v, %d), want (47, 5, 12)", w.DefaultLat, w.DefaultLon, w.DefaultZoom)
		}
	})

	t.Run("GISAdminTests/test_custom_gis_widget_kwargs", func(t *testing.T) {
		admin := gis.NewGISModelAdmin()
		admin.GISWidget.DefaultLat = 55
		admin.GISWidget.DefaultLon = 37
		ff := admin.FormfieldForDBField(pointField, nil)
		w := ff.Widget.(*gis.BaseGeometryWidget)
		if w.DefaultLat != 55 || w.DefaultLon != 37 || w.DefaultZoom != 12 {
			t.Fatalf("got (%v, %v, %d), want (55, 37, 12)", w.DefaultLat, w.DefaultLon, w.DefaultZoom)
		}
	})
	_ = testutil.DataPath
}
