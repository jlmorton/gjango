package geos_tests

import (
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGEOSCoordSeq(t *testing.T) {
	t.Run("GEOSCoordSeqTest/test_getitem", func(t *testing.T) {
		g := testutil.MustGEOS(t, "LINESTRING(1 2, 3 4, 5 6, 7 8)")
		cs := g.CoordSeq()
		if cs.Len() != 4 {
			t.Fatalf("expected length 4, got %d", cs.Len())
		}
		if v, err := cs.Get(0); err != nil || v.X != 1 || v.Y != 2 {
			t.Fatalf("cs[0] = %v, %v", v, err)
		}
		if v, err := cs.Get(-1); err != nil || v.X != 7 || v.Y != 8 {
			t.Fatalf("cs[-1] = %v, %v", v, err)
		}
		if _, err := cs.Get(10); err == nil {
			t.Fatal("expected index out of range error")
		}
		if _, err := cs.Get(-10); err == nil {
			t.Fatal("expected negative index out of range error")
		}
		cs3d := testutil.MustGEOS(t, "POINT Z (1 2 3)").CoordSeq()
		if !cs3d.HasZ() || cs3d.Dims() != 3 {
			t.Fatalf("expected 3D coordseq")
		}
		if z, err := cs3d.GetZ(0); err != nil || z != 3 {
			t.Fatalf("expected Z=3, got %v %v", z, err)
		}
		// Slice checks via SliceIndices
		idxs, err := gis.SliceIndices(cs.Len(), nil, nil, -1)
		testutil.AssertNoError(t, err)
		if len(idxs) != 4 || idxs[0] != 3 || idxs[3] != 0 {
			t.Fatalf("unexpected reversed indices: %v", idxs)
		}
	})
}
