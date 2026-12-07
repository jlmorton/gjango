package geoapp

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

type geoAppModels struct {
	Reg              *orm.Registry
	Country          *orm.ModelMeta
	City             *orm.ModelMeta
	PennsylvaniaCity *orm.ModelMeta
	State            *orm.ModelMeta
	Track            *orm.ModelMeta
	Feature          *orm.ModelMeta
	MinusOneSRID     *orm.ModelMeta
	NonConcreteModel *orm.ModelMeta
	ManyPointModel   *orm.ModelMeta
	PolygonModel     *orm.ModelMeta
	CollectionModel  *orm.ModelMeta
}

func setupGeoApp(t *testing.T, loadFixtures bool) (*ormtest.TestCase, *geoAppModels) {
	t.Helper()
	reg := orm.NewRegistry()

	country := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "country",
		ObjectName: "Country",
		DBTable:    "geoapp_country",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			gis.MultiPolygonField("mpoly"),
		},
	}
	city := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "city",
		ObjectName: "City",
		DBTable:    "geoapp_city",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			gis.PointField("point"),
		},
	}
	paCity := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "pennsylvaniacity",
		ObjectName: "PennsylvaniaCity",
		DBTable:    "geoapp_pennsylvaniacity",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			gis.PointField("point", gis.WithSRID(3361)),
			orm.NewCharField("county", orm.WithMaxLength(30)),
			orm.NewFloatField("founded", orm.WithNull()),
		},
	}
	state := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "state",
		ObjectName: "State",
		DBTable:    "geoapp_state",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			gis.PolygonField("poly", orm.WithNull()),
		},
	}
	track := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "track",
		ObjectName: "Track",
		DBTable:    "geoapp_track",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			gis.LineStringField("line"),
		},
	}
	feature := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "feature",
		ObjectName: "Feature",
		DBTable:    "geoapp_feature",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(20)),
			gis.GeometryField("geom"),
		},
	}
	minusOne := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "minusonesrid",
		ObjectName: "MinusOneSRID",
		DBTable:    "geoapp_minusonesrid",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.PointField("pnt", gis.WithSRID(-1)),
		},
	}
	nonConcrete := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "nonconcretemodel",
		ObjectName: "NonConcreteModel",
		DBTable:    "geoapp_nonconcretemodel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewDateTimeField("non_concrete", orm.WithNull()),
			gis.PointField("point", orm.WithNull()),
		},
	}
	manyPoint := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "manypointmodel",
		ObjectName: "ManyPointModel",
		DBTable:    "geoapp_manypointmodel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.PointField("point1"),
			gis.PointField("point2"),
			gis.PointField("point3", gis.WithSRID(3857)),
		},
	}
	polyModel := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "polygonmodel",
		ObjectName: "PolygonModel",
		DBTable:    "geoapp_polygonmodel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.PolygonField("poly"),
		},
	}
	collModel := &orm.ModelMeta{
		AppLabel:   "geoapp",
		ModelName:  "collectionmodel",
		ObjectName: "CollectionModel",
		DBTable:    "geoapp_collectionmodel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.GeometryCollectionField("geom", gis.WithFieldMaxGeomCollections(2)),
			gis.GeometryCollectionField("geom_default"),
		},
	}

	for _, m := range []*orm.ModelMeta{country, city, paCity, state, track, feature, minusOne, nonConcrete, manyPoint, polyModel, collModel} {
		mm := m
		mm.New = func() orm.Model { return orm.NewDynamicModel(mm) }
		reg.Register(mm)
	}

	tc := ormtest.NewTestCase(t, reg)
	if loadFixtures {
		_, err := orm.LoadData(context.Background(), tc.DB(), orm.LoadDataOptions{
			Registry:      reg,
			FixtureLabels: []string{testutil.FixturePath("geoapp_initial.json.gz")},
			Verbosity:     0,
			VerbositySet:  true,
		})
		testutil.AssertNoError(t, err)
	}

	return tc, &geoAppModels{
		Reg:              reg,
		Country:          country,
		City:             city,
		PennsylvaniaCity: paCity,
		State:            state,
		Track:            track,
		Feature:          feature,
		MinusOneSRID:     minusOne,
		NonConcreteModel: nonConcrete,
		ManyPointModel:   manyPoint,
		PolygonModel:     polyModel,
		CollectionModel:  collModel,
	}
}

func cityNames(t *testing.T, db *conn.DB, qs *orm.QuerySet[*orm.DynamicModel]) []string {
	t.Helper()
	rows, err := qs.All().ValuesListFlat(context.Background(), "name")
	testutil.AssertNoError(t, err)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i], _ = r.(string)
	}
	return out
}
