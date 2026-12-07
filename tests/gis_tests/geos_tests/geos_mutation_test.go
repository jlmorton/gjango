package geos_tests

import (
	"errors"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGEOSMutation(t *testing.T) {
	t.Run("GEOSMutationTest/test00_GEOSIndexException", func(t *testing.T) {
		p := gis.MustPoint(1, 2)
		for _, idx := range []int{-3, 99} {
			if _, err := p.GetItem(idx); !errors.Is(err, gis.ErrGEOSIndex) {
				t.Fatalf("expected ErrGEOSIndex for Point[%d], got %v", idx, err)
			}
			if err := p.SetItem(idx, 1.0); !errors.Is(err, gis.ErrGEOSIndex) {
				t.Fatalf("expected ErrGEOSIndex for Point SetItem(%d), got %v", idx, err)
			}
		}
		ls := testutil.MustGEOS(t, "LINESTRING(3 4, 4 4, 5 4)")
		if _, err := ls.GetItem(-10); !errors.Is(err, gis.ErrGEOSIndex) {
			t.Fatalf("expected ErrGEOSIndex, got %v", err)
		}
		poly := testutil.MustGEOS(t, "POLYGON((0 0, 5 0, 5 5, 0 5, 0 0))")
		if _, err := poly.GetItem(2); !errors.Is(err, gis.ErrGEOSIndex) {
			t.Fatalf("expected ErrGEOSIndex for Polygon[2], got %v", err)
		}
	})

	t.Run("GEOSMutationTest/test01_PointMutations", func(t *testing.T) {
		p := gis.MustPoint(1, 2, 3)
		testutil.AssertNoError(t, p.SetItem(0, 10.0))
		testutil.AssertNoError(t, p.SetItem(1, 20.0))
		testutil.AssertNoError(t, p.SetItem(2, 30.0))
		x, _ := p.X()
		y, _ := p.Y()
		z, _ := p.Z()
		if x != 10 || y != 20 || z != 30 {
			t.Fatalf("got (%v, %v, %v)", x, y, z)
		}
	})

	t.Run("GEOSMutationTest/test02_PointExceptions", func(t *testing.T) {
		p := gis.MustPoint(1, 2)
		if err := p.SetZ(3); err == nil {
			t.Fatal("expected error setting Z on 2D point")
		}
		if err := p.SetItem(2, 3.0); !errors.Is(err, gis.ErrGEOSIndex) {
			t.Fatalf("expected ErrGEOSIndex, got %v", err)
		}
	})

	t.Run("GEOSMutationTest/test03_PointApi", func(t *testing.T) {
		p := gis.MustPoint(1, 2)
		testutil.AssertNoError(t, p.SetX(5))
		testutil.AssertNoError(t, p.SetY(6))
		testutil.AssertNoError(t, p.SetPointCoords(7, 8))
		x, _ := p.X()
		y, _ := p.Y()
		if x != 7 || y != 8 {
			t.Fatalf("got (%v, %v)", x, y)
		}
	})

	t.Run("GEOSMutationTest/test04_LineStringMutations", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(1 2, 3 4, 5 6)")
		testutil.AssertNoError(t, ls.SetItem(1, gis.Coord{X: 30, Y: 40}))
		v, err := ls.GetItem(1)
		testutil.AssertNoError(t, err)
		c := v.([]float64)
		if len(c) < 2 || c[0] != 30 || c[1] != 40 {
			t.Fatalf("got %v", c)
		}
	})

	t.Run("GEOSMutationTest/test05_Polygon", func(t *testing.T) {
		poly := testutil.MustGEOS(t, "POLYGON((0 0, 5 0, 5 5, 0 5, 0 0))")
		ring, err := gis.NewLinearRing([]gis.Coord{{X: 1, Y: 1}, {X: 4, Y: 1}, {X: 4, Y: 4}, {X: 1, Y: 4}, {X: 1, Y: 1}})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, poly.SetItem(0, ring))
		got, err := poly.GetItem(0)
		testutil.AssertNoError(t, err)
		if !got.(*gis.GEOSGeometry).Equals(ring) {
			t.Fatal("ring mutation failed")
		}
	})

	t.Run("GEOSMutationTest/test06_Collection", func(t *testing.T) {
		mp := testutil.MustGEOS(t, "MULTIPOINT((1 1),(2 2),(3 3))")
		testutil.AssertNoError(t, mp.SetItem(1, gis.MustPoint(20, 20)))
		got, err := mp.GetItem(1)
		testutil.AssertNoError(t, err)
		x, _ := got.(*gis.GEOSGeometry).X()
		if x != 20 {
			t.Fatalf("got x=%v", x)
		}
	})
}
