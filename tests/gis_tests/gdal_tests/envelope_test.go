package gdal_tests

import (
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestEnvelope(t *testing.T) {
	t.Run("EnvelopeTest/test01_init", func(t *testing.T) {
		e1, err := gis.NewEnvelope(0, 0, 5, 5)
		testutil.AssertNoError(t, err)
		if e1.Tuple() != [4]float64{0, 0, 5, 5} {
			t.Fatalf("got %v", e1.Tuple())
		}
		e2, err := gis.NewEnvelope([4]float64{0, 0, 5, 5})
		testutil.AssertNoError(t, err)
		if !e1.Equal(e2) {
			t.Fatal("tuple init mismatch")
		}
		if _, err := gis.NewEnvelope(1, 2); err == nil {
			t.Fatal("expected error for wrong arg count")
		}
		if _, err := gis.NewEnvelope(5, 5, 0, 0); err == nil {
			t.Fatal("expected error when min > max")
		}
	})

	t.Run("EnvelopeTest/test02_properties", func(t *testing.T) {
		e, err := gis.NewEnvelope(0, 1, 5, 10)
		testutil.AssertNoError(t, err)
		if e.MinX != 0 || e.MinY != 1 || e.MaxX != 5 || e.MaxY != 10 {
			t.Fatalf("unexpected bounds %+v", e)
		}
		if e.LL() != [2]float64{0, 1} || e.UR() != [2]float64{5, 10} {
			t.Fatalf("LL/UR mismatch %v %v", e.LL(), e.UR())
		}
		if e.WKT() == "" || e.String() == "" {
			t.Fatal("empty WKT/String")
		}
	})

	t.Run("EnvelopeTest/test03_equivalence", func(t *testing.T) {
		e1, _ := gis.NewEnvelope(0, 0, 5, 5)
		e2, _ := gis.NewEnvelope(0, 0, 5, 5)
		e3, _ := gis.NewEnvelope(0, 0, 6, 6)
		if !e1.Equal(e2) || e1.Equal(e3) || !e1.Equal([4]float64{0, 0, 5, 5}) {
			t.Fatal("Envelope Equal mismatch")
		}
	})

	t.Run("EnvelopeTest/test04_expand_to_include_pt_2_params", func(t *testing.T) {
		e, _ := gis.NewEnvelope(0, 0, 5, 5)
		testutil.AssertNoError(t, e.ExpandToInclude(10, -2))
		if e.Tuple() != [4]float64{0, -2, 10, 5} {
			t.Fatalf("got %v", e.Tuple())
		}
	})

	t.Run("EnvelopeTest/test05_expand_to_include_pt_2_tuple", func(t *testing.T) {
		e, _ := gis.NewEnvelope(0, 0, 5, 5)
		testutil.AssertNoError(t, e.ExpandToInclude([2]float64{-1, 8}))
		if e.Tuple() != [4]float64{-1, 0, 5, 8} {
			t.Fatalf("got %v", e.Tuple())
		}
	})

	t.Run("EnvelopeTest/test06_expand_to_include_extent_4_params", func(t *testing.T) {
		e, _ := gis.NewEnvelope(0, 0, 5, 5)
		testutil.AssertNoError(t, e.ExpandToInclude(-2, -3, 7, 8))
		if e.Tuple() != [4]float64{-2, -3, 7, 8} {
			t.Fatalf("got %v", e.Tuple())
		}
	})

	t.Run("EnvelopeTest/test06_expand_to_include_extent_4_tuple", func(t *testing.T) {
		e, _ := gis.NewEnvelope(0, 0, 5, 5)
		testutil.AssertNoError(t, e.ExpandToInclude([4]float64{-1, -1, 10, 10}))
		if e.Tuple() != [4]float64{-1, -1, 10, 10} {
			t.Fatalf("got %v", e.Tuple())
		}
	})

	t.Run("EnvelopeTest/test07_expand_to_include_envelope", func(t *testing.T) {
		e1, _ := gis.NewEnvelope(0, 0, 5, 5)
		e2, _ := gis.NewEnvelope(-5, 1, 2, 9)
		testutil.AssertNoError(t, e1.ExpandToInclude(e2))
		if e1.Tuple() != [4]float64{-5, 0, 5, 9} {
			t.Fatalf("got %v", e1.Tuple())
		}
	})

	t.Run("EnvelopeTest/test08_expand_to_include_point", func(t *testing.T) {
		e, _ := gis.NewEnvelope(0, 0, 5, 5)
		pt := gis.MustPoint(-3, 7)
		testutil.AssertNoError(t, e.ExpandToInclude(pt))
		if e.Tuple() != [4]float64{-3, 0, 5, 7} {
			t.Fatalf("got %v", e.Tuple())
		}
	})
}
