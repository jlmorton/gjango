package relatedapp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

type relatedModels struct {
	Location          *orm.ModelMeta
	City              *orm.ModelMeta
	AugmentedLocation *orm.ModelMeta
	DirectoryEntry    *orm.ModelMeta
	Parcel            *orm.ModelMeta
	Author            *orm.ModelMeta
	Article           *orm.ModelMeta
	Book              *orm.ModelMeta
	Event             *orm.ModelMeta
}

func setupRelatedApp(t *testing.T, loadFixtures bool) (*ormtest.TestCase, relatedModels) {
	t.Helper()
	reg := orm.NewRegistry()

	loc := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "location", ObjectName: "Location", DBTable: "relatedapp_location",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.PointField("point"),
		},
	}
	city := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "city", ObjectName: "City", DBTable: "relatedapp_city",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
			orm.NewCharField("state", orm.WithMaxLength(2)),
			orm.NewForeignKey("location", "relatedapp.Location", orm.WithTargetMeta(loc), orm.WithRelatedName("city")),
		},
	}
	augLoc := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "augmentedlocation", ObjectName: "AugmentedLocation", DBTable: "relatedapp_augmentedlocation",
		Fields: []orm.Field{
			orm.NewOneToOneField("location_ptr", "relatedapp.Location", orm.WithTargetMeta(loc), orm.WithRelFieldOption(orm.WithPrimaryKey()), orm.WithRelatedName("augmentedlocation")),
			orm.NewTextField("extra_text", orm.WithBlank(), orm.WithDefault("")),
		},
	}
	dirEntry := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "directoryentry", ObjectName: "DirectoryEntry", DBTable: "relatedapp_directoryentry",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("listing_text", orm.WithMaxLength(50)),
			orm.NewForeignKey("location", "relatedapp.AugmentedLocation", orm.WithTargetMeta(augLoc)),
		},
	}
	parcel := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "parcel", ObjectName: "Parcel", DBTable: "relatedapp_parcel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			orm.NewForeignKey("city", "relatedapp.City", orm.WithTargetMeta(city), orm.WithRelatedName("parcel")),
			gis.PointField("center1"),
			gis.PointField("center2", gis.WithSRID(2276), orm.WithColumn("mycenter")),
			gis.PolygonField("border1"),
			gis.PolygonField("border2", gis.WithSRID(2276)),
		},
	}
	author := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "author", ObjectName: "Author", DBTable: "relatedapp_author",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(100)),
			orm.NewDateField("dob"),
		},
	}
	article := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "article", ObjectName: "Article", DBTable: "relatedapp_article",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("title", orm.WithMaxLength(100)),
			orm.NewOneToOneField("author", "relatedapp.Author", orm.WithTargetMeta(author), orm.WithRelatedName("article")),
		},
	}
	book := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "book", ObjectName: "Book", DBTable: "relatedapp_book",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("title", orm.WithMaxLength(100)),
			orm.NewForeignKey("author", "relatedapp.Author", orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("books")),
		},
	}
	event := &orm.ModelMeta{
		AppLabel: "relatedapp", ModelName: "event", ObjectName: "Event", DBTable: "relatedapp_event",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(100)),
			orm.NewDateTimeField("when"),
		},
	}

	m := relatedModels{loc, city, augLoc, dirEntry, parcel, author, article, book, event}
	for _, meta := range []*orm.ModelMeta{loc, city, augLoc, dirEntry, parcel, author, article, book, event} {
		mm := meta
		mm.New = func() orm.Model { return orm.NewDynamicModel(mm) }
		reg.Register(mm)
	}
	tc := ormtest.NewTestCase(t, reg)
	if loadFixtures {
		_, err := orm.LoadData(context.Background(), tc.DB(), orm.LoadDataOptions{
			Registry:      reg,
			FixtureLabels: []string{testutil.FixturePath("relatedapp_initial.json")},
			Verbosity:     0,
			VerbositySet:  true,
		})
		testutil.AssertNoError(t, err)
	}
	return tc, m
}

func TestRelatedGeoModel(t *testing.T) {
	tc, m := setupRelatedApp(t, true)
	ctx := context.Background()
	db := tc.DB()
	locs := orm.Objects[*orm.DynamicModel](db, m.Location)
	cities := orm.Objects[*orm.DynamicModel](db, m.City)
	dirEntries := orm.Objects[*orm.DynamicModel](db, m.DirectoryEntry)
	parcels := orm.Objects[*orm.DynamicModel](db, m.Parcel)
	authors := orm.Objects[*orm.DynamicModel](db, m.Author)
	articles := orm.Objects[*orm.DynamicModel](db, m.Article)
	books := orm.Objects[*orm.DynamicModel](db, m.Book)
	events := orm.Objects[*orm.DynamicModel](db, m.Event)

	t.Run("RelatedGeoModelTest/test02_select_related", func(t *testing.T) {
		qs1 := cities.OrderBy("id")
		qs2 := cities.OrderBy("id").SelectRelated()
		qs3 := cities.OrderBy("id").SelectRelated("location")

		expected := []struct {
			name, state string
			lon, lat    float64
		}{
			{"Aurora", "TX", -97.516111, 33.058333},
			{"Roswell", "NM", -104.528056, 33.387222},
			{"Kecksburg", "PA", -79.460734, 40.18476},
		}
		for _, qs := range []*orm.QuerySet[*orm.DynamicModel]{qs1, qs2, qs3} {
			rows, err := qs.FetchModels(ctx)
			testutil.AssertNoError(t, err)
			for i, ref := range expected {
				c := rows[i]
				nm, _ := c.GetFieldValue("name")
				st, _ := c.GetFieldValue("state")
				if nm != ref.name || st != ref.state {
					t.Fatalf("got (%v, %v), want (%s, %s)", nm, st, ref.name, ref.state)
				}
				locObj, _ := c.GetFieldValue("location")
				var pt *gis.GEOSGeometry
				switch lv := locObj.(type) {
				case orm.Model:
					pv, _ := lv.GetFieldValue("point")
					pt = pv.(*gis.GEOSGeometry)
				default:
					lRow, err := locs.Filter(orm.KV{"id": lv}).Get(ctx)
					testutil.AssertNoError(t, err)
					pv, _ := lRow.GetFieldValue("point")
					pt = pv.(*gis.GEOSGeometry)
				}
				x, _ := pt.X()
				y, _ := pt.Y()
				testutil.AssertAlmostEqual(t, x, ref.lon, 6)
				testutil.AssertAlmostEqual(t, y, ref.lat, 6)
			}
		}
	})

	t.Run("RelatedGeoModelTest/test_related_extent_aggregate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		aggs, err := cities.Aggregate(ctx, map[string]orm.Expression{"location__point__extent": gis.Extent("location__point")})
		testutil.AssertNoError(t, err)
		e2Map, err := cities.Exclude(orm.KV{"state": "NM"}).Aggregate(ctx, map[string]orm.Expression{"location__point__extent": gis.Extent("location__point")})
		testutil.AssertNoError(t, err)

		allExtent := []float64{-104.528056, 29.763374, -79.460734, 40.18476}
		txpaExtent := []float64{-97.516111, 29.763374, -79.460734, 40.18476}
		e1 := aggs["location__point__extent"].([]float64)
		e2 := e2Map["location__point__extent"].([]float64)
		for i, want := range allExtent {
			testutil.AssertAlmostEqual(t, e1[i], want, 4)
		}
		for i, want := range txpaExtent {
			testutil.AssertAlmostEqual(t, e2[i], want, 4)
		}
	})

	t.Run("RelatedGeoModelTest/test_related_extent_annotate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := cities.Annotate(map[string]orm.Expression{"points_extent": gis.Extent("location__point")}).OrderBy("name").FetchModels(ctx)
		testutil.AssertNoError(t, err)
		v, _ := rows[0].State().GetAnnotation("points_extent")
		ext := v.([]float64)
		want := []float64{-97.516111, 33.058333, -97.516111, 33.058333}
		for i, w := range want {
			testutil.AssertAlmostEqual(t, ext[i], w, 4)
		}
	})

	t.Run("RelatedGeoModelTest/test_related_union_aggregate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		aggs, err := cities.Aggregate(ctx, map[string]orm.Expression{"u": gis.UnionAgg("location__point")})
		testutil.AssertNoError(t, err)
		u1 := aggs["u"].(*gis.GEOSGeometry)
		if u1.GeomType() != "MultiPoint" {
			t.Fatalf("got %s, want MultiPoint", u1.GeomType())
		}
		aggs2, err := cities.Exclude(orm.KV{"name__in": []string{"Roswell", "Houston", "Dallas", "Fort Worth"}}).Aggregate(ctx, map[string]orm.Expression{"u": gis.UnionAgg("location__point")})
		testutil.AssertNoError(t, err)
		u2 := aggs2["u"].(*gis.GEOSGeometry)
		if u2.NumGeometries() != 2 {
			t.Fatalf("got %d points in u2, want 2", u2.NumGeometries())
		}
	})

	t.Run("RelatedGeoModelTest/test05_select_related_fk_to_subclass", func(t *testing.T) {
		rows, err := dirEntries.SelectRelated().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(rows) != 0 {
			t.Fatalf("expected 0 directory entries, got %d", len(rows))
		}
	})

	t.Run("RelatedGeoModelTest/test06_f_expressions", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		tc2, m2 := setupRelatedApp(t, true)
		db2 := tc2.DB()
		cities2 := orm.Objects[*orm.DynamicModel](db2, m2.City)
		locs2 := orm.Objects[*orm.DynamicModel](db2, m2.Location)
		parcels2 := orm.Objects[*orm.DynamicModel](db2, m2.Parcel)

		b1 := testutil.MustGEOS(t, "POLYGON((-97.501205 33.052520,-97.501205 33.052576,-97.501150 33.052576,-97.501150 33.052520,-97.501205 33.052520))", gis.WithGEOSSRID(4326))
		pcity, err := cities2.Filter(orm.KV{"name": "Aurora"}).Get(ctx)
		testutil.AssertNoError(t, err)
		locID, _ := pcity.GetFieldValue("location")
		locRow, err := locs2.Filter(orm.KV{"id": locID}).Get(ctx)
		testutil.AssertNoError(t, err)
		pv, _ := locRow.GetFieldValue("point")
		c1 := pv.(*gis.GEOSGeometry)
		c2, err := c1.Transform(2276, true)
		testutil.AssertNoError(t, err)
		b2 := c2.Buffer(100)
		_, err = parcels2.Create(ctx, orm.KV{"name": "P1", "city": pcity.PK(), "center1": c1, "center2": c2, "border1": b1, "border2": b2})
		testutil.AssertNoError(t, err)

		c1b := b1.Centroid()
		c2b, err := c1b.Transform(2276, true)
		testutil.AssertNoError(t, err)
		_, err = parcels2.Create(ctx, orm.KV{"name": "P2", "city": pcity.PK(), "center1": c1b, "center2": c2b, "border1": b1, "border2": b1})
		testutil.AssertNoError(t, err)

		qs, err := parcels2.Filter(orm.KV{"center1__within": orm.F("border1")}).FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(qs) != 1 || func() any { v, _ := qs[0].GetFieldValue("name"); return v }() != "P2" {
			t.Fatalf("unexpected center1__within result: len=%d", len(qs))
		}

		p2, err := parcels2.Filter(orm.KV{"center2__within": orm.F("border1")}).Get(ctx)
		testutil.AssertNoError(t, err)
		if v, _ := p2.GetFieldValue("name"); v != "P2" {
			t.Fatalf("got %v, want P2", v)
		}

		eqRows, err := parcels2.Filter(orm.KV{"center1": orm.F("city__location__point")}).FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(eqRows) != 1 || func() any { v, _ := eqRows[0].GetFieldValue("name"); return v }() != "P1" {
			t.Fatalf("unexpected F(city__location__point) result: len=%d", len(eqRows))
		}

		p1, err := parcels2.Filter(orm.KV{"border2__contains": orm.F("city__location__point")}).Get(ctx)
		testutil.AssertNoError(t, err)
		if v, _ := p1.GetFieldValue("name"); v != "P1" {
			t.Fatalf("got %v, want P1", v)
		}
	})

	t.Run("RelatedGeoModelTest/test07_values", func(t *testing.T) {
		gqs, err := locs.All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		gvqs, err := locs.Values(ctx)
		testutil.AssertNoError(t, err)
		gvlqs, err := locs.ValuesList(ctx)
		testutil.AssertNoError(t, err)
		for i := range gqs {
			mp, _ := gqs[i].GetFieldValue("point")
			gp := mp.(*gis.GEOSGeometry)
			dp, ok := gvqs[i]["point"].(*gis.GEOSGeometry)
			if !ok {
				t.Fatalf("expected *GEOSGeometry in values(), got %T", gvqs[i]["point"])
			}
			tp, ok := gvlqs[i][1].(*gis.GEOSGeometry)
			if !ok {
				t.Fatalf("expected *GEOSGeometry in values_list(), got %T", gvlqs[i][1])
			}
			if !gp.Equals(dp) || !gp.Equals(tp) {
				t.Fatalf("mismatch at %d", i)
			}
		}
	})

	t.Run("RelatedGeoModelTest/test_07b_values", func(t *testing.T) {
		ev, err := events.Create(ctx, orm.KV{"name": "foo", "when": time.Now().UTC()})
		testutil.AssertNoError(t, err)
		defer events.Filter(orm.KV{"id": ev.PK()}).Delete(ctx)
		vals, err := events.ValuesList(ctx, "when")
		testutil.AssertNoError(t, err)
		if len(vals) == 0 {
			t.Fatal("expected event values")
		}
	})

	t.Run("RelatedGeoModelTest/test08_defer_only", func(t *testing.T) {
		qs, err := locs.OrderBy("id").FetchModels(ctx)
		testutil.AssertNoError(t, err)
		defQS, err := locs.Defer("point").OrderBy("id").FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(qs) != len(defQS) {
			t.Fatalf("len mismatch: %d vs %d", len(qs), len(defQS))
		}
		for i := range qs {
			p1, _ := qs[i].GetFieldValue("point")
			p2, err := orm.GetDeferredField(ctx, db, defQS[i], "point")
			testutil.AssertNoError(t, err)
			if !p1.(*gis.GEOSGeometry).Equals(p2.(*gis.GEOSGeometry)) {
				t.Fatalf("defer point mismatch at %d", i)
			}
		}
	})

	t.Run("RelatedGeoModelTest/test09_pk_relations", func(t *testing.T) {
		cityIDs := []int64{1, 2, 3, 4, 5}
		locIDs := []int64{1, 2, 3, 5, 4}
		rows, err := cities.OrderBy("id").Values(ctx, "id", "location__id")
		testutil.AssertNoError(t, err)
		for i := range cityIDs {
			if rows[i]["id"].(int64) != cityIDs[i] || rows[i]["location__id"].(int64) != locIDs[i] {
				t.Fatalf("row %d: got (%v, %v), want (%d, %d)", i, rows[i]["id"], rows[i]["location__id"], cityIDs[i], locIDs[i])
			}
		}
	})

	t.Run("RelatedGeoModelTest/test10_combine", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		auroraLoc, err := locs.Filter(orm.KV{"id": 1}).Get(ctx)
		testutil.AssertNoError(t, err)
		kecksLoc, err := locs.Filter(orm.KV{"id": 3}).Get(ctx)
		testutil.AssertNoError(t, err)
		ap, _ := auroraLoc.GetFieldValue("point")
		kp, _ := kecksLoc.GetFieldValue("point")
		buf1 := ap.(*gis.GEOSGeometry).Buffer(0.1)
		buf2 := kp.(*gis.GEOSGeometry).Buffer(0.1)
		qs1 := cities.Filter(orm.KV{"location__point__within": buf1})
		qs2 := cities.Filter(orm.KV{"location__point__within": buf2})
		rows, err := qs1.Union(qs2).FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(rows) != 2 {
			t.Fatalf("got %d rows, want 2", len(rows))
		}
	})

	t.Run("RelatedGeoModelTest/test12a_count", func(t *testing.T) {
		dallas, err := cities.Filter(orm.KV{"name": "Dallas"}).Get(ctx)
		testutil.AssertNoError(t, err)
		dLocID, _ := dallas.GetFieldValue("location")
		locRow, err := locs.Annotate(map[string]orm.Expression{"num_cities": orm.Count("city")}).Filter(orm.KV{"id": dLocID}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := locRow.State().GetAnnotation("num_cities")
		if v.(int64) != 2 {
			t.Fatalf("got %v, want 2", v)
		}
	})

	t.Run("RelatedGeoModelTest/test12b_count", func(t *testing.T) {
		qs, err := authors.Annotate(map[string]orm.Expression{"num_books": orm.Count("books")}).Filter(orm.KV{"num_books__gt": 1}).FetchModels(ctx)
		testutil.AssertNoError(t, err)
		vqs, err := authors.Annotate(map[string]orm.Expression{"num_books": orm.Count("books")}).Filter(orm.KV{"num_books__gt": 1}).Values(ctx, "name", "num_books")
		testutil.AssertNoError(t, err)
		if len(qs) != 1 || len(vqs) != 1 {
			t.Fatalf("got lens %d/%d", len(qs), len(vqs))
		}
		nb, _ := qs[0].State().GetAnnotation("num_books")
		if nb.(int64) != 3 || vqs[0]["num_books"].(int64) != 3 {
			t.Fatalf("got %v / %v, want 3", nb, vqs[0]["num_books"])
		}
	})

	t.Run("RelatedGeoModelTest/test13c_count", func(t *testing.T) {
		rows, err := locs.Filter(orm.KV{"id": 5}).Annotate(map[string]orm.Expression{"num_cities": orm.Count("city")}).Values(ctx, "id", "point", "num_cities")
		testutil.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["num_cities"].(int64) != 2 {
			t.Fatalf("got %v", rows)
		}
		if _, ok := rows[0]["point"].(*gis.GEOSGeometry); !ok {
			t.Fatalf("expected *GEOSGeometry, got %T", rows[0]["point"])
		}
	})

	t.Run("RelatedGeoModelTest/test13_select_related_null_fk", func(t *testing.T) {
		b, err := books.Create(ctx, orm.KV{"title": "Without Author", "author": nil})
		testutil.AssertNoError(t, err)
		defer books.Filter(orm.KV{"id": b.PK()}).Delete(ctx)
		got, err := books.SelectRelated("author").Filter(orm.KV{"title": "Without Author"}).Get(ctx)
		testutil.AssertNoError(t, err)
		av, _ := got.GetFieldValue("author")
		if av != nil {
			t.Fatalf("expected nil author, got %v", av)
		}
	})

	t.Run("RelatedGeoModelTest/test_collect", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		ref := testutil.MustGEOS(t, "MULTIPOINT(-97.516111 33.058333,-96.801611 32.782057,-95.363151 29.763374,-96.801611 32.782057)")
		res, err := cities.Filter(orm.KV{"state": "TX"}).Aggregate(ctx, map[string]orm.Expression{"c": gis.Collect("location__point")})
		testutil.AssertNoError(t, err)
		coll := res["c"].(*gis.GEOSGeometry)
		if coll.NumGeometries() != 4 || !ref.Equals(coll) {
			t.Fatalf("got %s (n=%d)", coll.WKT(), coll.NumGeometries())
		}
	})

	t.Run("RelatedGeoModelTest/test_collect_filter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cityRow, err := cities.Annotate(map[string]orm.Expression{
			"parcel_center":             gis.Collect("parcel__center1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "ignore"}).Not())),
			"parcel_center_nonexistent": gis.Collect("parcel__center1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "nonexistent"}))),
			"parcel_center_single":      gis.Collect("parcel__center1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__contains": "Alpha"}))),
		}).Filter(orm.KV{"name": "Aurora"}).Get(ctx)
		testutil.AssertNoError(t, err)
		pc, _ := cityRow.State().GetAnnotation("parcel_center")
		wantMulti := testutil.MustGEOS(t, "MULTIPOINT (1.7128 -2.006, 4.7128 5.006)")
		if !pc.(*gis.GEOSGeometry).Equals(wantMulti) {
			t.Fatalf("parcel_center = %s", pc.(*gis.GEOSGeometry).WKT())
		}
		pcNone, _ := cityRow.State().GetAnnotation("parcel_center_nonexistent")
		if pcNone != nil {
			t.Fatalf("expected nil parcel_center_nonexistent, got %v", pcNone)
		}
		pcSingle, _ := cityRow.State().GetAnnotation("parcel_center_single")
		wantSingle := testutil.MustGEOS(t, "POINT (1.7128 -2.006)")
		if !pcSingle.(*gis.GEOSGeometry).Equals(wantSingle) {
			t.Fatalf("parcel_center_single = %s", pcSingle.(*gis.GEOSGeometry).WKT())
		}
	})

	t.Run("RelatedGeoModelTest/test_centroid_collect_filter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cityRow, err := cities.Annotate(map[string]orm.Expression{
			"parcel_centroid": gis.Centroid(gis.Collect("parcel__center1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "ignore"}).Not()))),
		}).Filter(orm.KV{"name": "Aurora"}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := cityRow.State().GetAnnotation("parcel_centroid")
		pt := v.(*gis.GEOSGeometry)
		x, _ := pt.X()
		y, _ := pt.Y()
		testutil.AssertAlmostEqual(t, x, 3.2128, 4)
		testutil.AssertAlmostEqual(t, y, 1.5, 4)
	})

	t.Run("RelatedGeoModelTest/test_make_line_filter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cityRow, err := cities.Annotate(map[string]orm.Expression{
			"parcel_line":             gis.MakeLine("parcel__center1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "ignore"}).Not())),
			"parcel_line_nonexistent": gis.MakeLine("parcel__center1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "nonexistent"}))),
		}).Filter(orm.KV{"name": "Aurora"}).Get(ctx)
		testutil.AssertNoError(t, err)
		pl, _ := cityRow.State().GetAnnotation("parcel_line")
		g := pl.(*gis.GEOSGeometry)
		if g.GeomType() != "LineString" || g.NumCoords() != 2 {
			t.Fatalf("got %s", g.WKT())
		}
		plNone, _ := cityRow.State().GetAnnotation("parcel_line_nonexistent")
		if plNone != nil {
			t.Fatalf("expected nil, got %v", plNone)
		}
	})

	t.Run("RelatedGeoModelTest/test_extent_filter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cityRow, err := cities.Annotate(map[string]orm.Expression{
			"parcel_border":             gis.Extent("parcel__border1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "ignore"}).Not())),
			"parcel_border_nonexistent": gis.Extent("parcel__border1", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "nonexistent"}))),
			"parcel_border_no_filter":   gis.Extent("parcel__border1"),
		}).Filter(orm.KV{"name": "Aurora"}).Get(ctx)
		testutil.AssertNoError(t, err)
		pb, _ := cityRow.State().GetAnnotation("parcel_border")
		pbExt := pb.([]float64)
		want1 := []float64{0, 0, 22, 22}
		for i := range want1 {
			testutil.AssertAlmostEqual(t, pbExt[i], want1[i], 6)
		}
		if pbNone, _ := cityRow.State().GetAnnotation("parcel_border_nonexistent"); pbNone != nil {
			t.Fatalf("expected nil, got %v", pbNone)
		}
		pbAll, _ := cityRow.State().GetAnnotation("parcel_border_no_filter")
		pbAllExt := pbAll.([]float64)
		want2 := []float64{0, 0, 32, 32}
		for i := range want2 {
			testutil.AssertAlmostEqual(t, pbAllExt[i], want2[i], 6)
		}
	})

	t.Run("RelatedGeoModelTest/test_union_filter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cityRow, err := cities.Annotate(map[string]orm.Expression{
			"parcel_point_union":        gis.UnionAgg("parcel__center2", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "ignore"}).Not())),
			"parcel_point_nonexistent":  gis.UnionAgg("parcel__center2", orm.WithFilter(orm.Q(orm.KV{"parcel__name__icontains": "nonexistent"}))),
			"parcel_point_union_single": gis.UnionAgg("parcel__center2", orm.WithFilter(orm.Q(orm.KV{"parcel__name__contains": "Alpha"}))),
		}).Filter(orm.KV{"name": "Aurora"}).Get(ctx)
		testutil.AssertNoError(t, err)
		u, _ := cityRow.State().GetAnnotation("parcel_point_union")
		wantMulti := testutil.MustGEOS(t, "MULTIPOINT (12.75 10.05, 3.7128 -5.006)")
		if !u.(*gis.GEOSGeometry).Equals(wantMulti) {
			t.Fatalf("parcel_point_union = %s", u.(*gis.GEOSGeometry).WKT())
		}
		if uNone, _ := cityRow.State().GetAnnotation("parcel_point_nonexistent"); uNone != nil {
			t.Fatalf("expected nil, got %v", uNone)
		}
		uSingle, _ := cityRow.State().GetAnnotation("parcel_point_union_single")
		wantSingle := testutil.MustGEOS(t, "POINT (3.7128 -5.006)")
		if !uSingle.(*gis.GEOSGeometry).Equals(wantSingle) {
			t.Fatalf("parcel_point_union_single = %s", uSingle.(*gis.GEOSGeometry).WKT())
		}
	})

	t.Run("RelatedGeoModelTest/test15_invalid_select_related", func(t *testing.T) {
		qs := articles.SelectRelated("author__article")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "relatedapp_article") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
	})

	t.Run("RelatedGeoModelTest/test16_annotated_date_queryset", func(t *testing.T) {
		dates, err := authors.Annotate(map[string]orm.Expression{"num_books": orm.Count("books")}).Dates(ctx, "dob", "year", "ASC")
		testutil.AssertNoError(t, err)
		var years []int
		for _, d := range dates {
			years = append(years, d.Year)
		}
		if len(years) != 2 || years[0] != 1950 || years[1] != 1974 {
			t.Fatalf("got years %v, want [1950 1974]", years)
		}
	})
	_ = parcels
	_ = types.Date{}
}
