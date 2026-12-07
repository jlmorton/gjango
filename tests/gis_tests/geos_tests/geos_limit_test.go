package geos_tests

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGEOSLimit(t *testing.T) {
	t.Run("GEOSLimitTest/test_geometry_collection_limit_exceeded", func(t *testing.T) {
		depth := gis.MaxGeomCollections + 5
		wkt := strings.Repeat("GEOMETRYCOLLECTION(", depth) + "POINT(0 0)" + strings.Repeat(")", depth)
		if _, err := gis.NewGEOSGeometry(wkt); err == nil {
			t.Fatal("expected recursion limit error for WKT")
		}
	})

	t.Run("GEOSLimitTest/test_invalid_wkb_byte_order", func(t *testing.T) {
		badWKB := []byte{2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		if _, err := gis.NewGEOSGeometry(badWKB); err == nil {
			t.Fatal("expected invalid byte order error")
		}
	})

	t.Run("GEOSLimitTest/test_wkb_header_bytes_in_coordinates", func(t *testing.T) {
		// Point coordinates containing 0x0107000000 bytes shouldn't be misidentified as GeometryCollection headers
		pt, _ := gis.NewPoint(1.23e-300, 4.56e-300)
		wkb := pt.WKB()
		parsed, err := gis.NewGEOSGeometry(wkb)
		testutil.AssertNoError(t, err)
		if parsed.GeomType() != "Point" {
			t.Fatalf("got %q", parsed.GeomType())
		}
	})

	t.Run("GEOSLimitTest/test_wkb_geometry_collection_breadth", func(t *testing.T) {
		pts := make([]*gis.GEOSGeometry, 20)
		for i := range pts {
			pts[i] = gis.MustPoint(float64(i), float64(i))
		}
		gc, err := gis.NewGeometryCollection(pts...)
		testutil.AssertNoError(t, err)
		parsed, err := gis.NewGEOSGeometry(gc.WKB())
		testutil.AssertNoError(t, err)
		if parsed.NumGeometries() != 20 {
			t.Fatalf("got %d", parsed.NumGeometries())
		}
	})

	t.Run("GEOSLimitTest/test_wkb_impossible_child_count_is_rejected", func(t *testing.T) {
		var buf bytes.Buffer
		buf.WriteByte(1)
		binary.Write(&buf, binary.LittleEndian, uint32(7))         // GeometryCollection
		binary.Write(&buf, binary.LittleEndian, uint32(100000000)) // huge count
		if _, err := gis.NewGEOSGeometry(buf.Bytes()); err == nil {
			t.Fatal("expected impossible child count rejected")
		}
	})

	t.Run("GEOSLimitTest/test_wkb_missing_child_header_is_rejected", func(t *testing.T) {
		var buf bytes.Buffer
		buf.WriteByte(1)
		binary.Write(&buf, binary.LittleEndian, uint32(7))
		binary.Write(&buf, binary.LittleEndian, uint32(1))
		if _, err := gis.NewGEOSGeometry(buf.Bytes()); err == nil {
			t.Fatal("expected truncated child rejected")
		}
	})

	t.Run("GEOSLimitTest/test_wkt_geometry_collection_flat", func(t *testing.T) {
		// Flat wide collection (many siblings, depth=1) should NOT exceed limit
		items := make([]string, 250)
		for i := range items {
			items[i] = fmt.Sprintf("POINT(%d %d)", i, i)
		}
		wkt := "GEOMETRYCOLLECTION(" + strings.Join(items, ",") + ")"
		g, err := gis.NewGEOSGeometry(wkt)
		testutil.AssertNoError(t, err)
		if g.NumGeometries() != 250 {
			t.Fatalf("got %d", g.NumGeometries())
		}
	})

	t.Run("GEOSLimitTest/test_wkt_mixed_case_and_inner_whitespace_is_limited", func(t *testing.T) {
		d := gis.MaxGeomCollections + 2
		wkt := strings.Repeat("GeOmEtRyCoLlEcTiOn ( ", d) + "POINT(0 0)" + strings.Repeat(")", d)
		if _, err := gis.NewGEOSGeometry(wkt); err == nil {
			t.Fatal("expected limit exceeded error")
		}
	})

	t.Run("GEOSLimitTest/test_from_ewkt_leading_whitespace_is_limited", func(t *testing.T) {
		d := gis.MaxGeomCollections + 2
		wkt := "   SRID=4326;" + strings.Repeat("GEOMETRYCOLLECTION(", d) + "POINT(0 0)" + strings.Repeat(")", d)
		if _, err := gis.FromEWKT(wkt); err == nil {
			t.Fatal("expected limit exceeded error")
		}
	})

	t.Run("GEOSLimitTest/test_wkt_dimension_marker_whitespace_is_limited", func(t *testing.T) {
		d := gis.MaxGeomCollections + 2
		wkt := strings.Repeat("GEOMETRYCOLLECTION Z (", d) + "POINT Z (0 0 1)" + strings.Repeat(")", d)
		if _, err := gis.NewGEOSGeometry(wkt); err == nil {
			t.Fatal("expected limit exceeded error")
		}
	})

	t.Run("GEOSLimitTest/test_wkt_reader_whitespace_is_limited", func(t *testing.T) {
		r := gis.NewWKTReader()
		r.MaxGeomCollections = 3
		wkt := "   \n GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(POINT(1 2)))))"
		if _, err := r.Read(wkt); err == nil {
			t.Fatal("expected limit exceeded error from WKTReader")
		}
	})

	t.Run("GEOSLimitTest/test_non_collection_wkt_root_fast_path", func(t *testing.T) {
		g, err := gis.NewGEOSGeometry("POINT(1 2)", gis.WithMaxGeomCollections(1))
		testutil.AssertNoError(t, err)
		if g.GeomType() != "Point" {
			t.Fatalf("got %q", g.GeomType())
		}
	})

	t.Run("GEOSLimitTest/test_malformed_multi_wkb_child_is_rejected", func(t *testing.T) {
		// MultiPoint with child declared as LineString type (2)
		var buf bytes.Buffer
		buf.WriteByte(1)
		binary.Write(&buf, binary.LittleEndian, uint32(4)) // MultiPoint
		binary.Write(&buf, binary.LittleEndian, uint32(1)) // 1 child
		buf.WriteByte(1)
		binary.Write(&buf, binary.LittleEndian, uint32(2)) // invalid child type LineString
		if _, err := gis.NewGEOSGeometry(buf.Bytes()); err == nil {
			t.Fatal("expected malformed multi WKB child rejection")
		}
	})

	t.Run("GEOSLimitTest/test_malformed_recursive_multi_wkb_is_rejected", func(t *testing.T) {
		// Nested GeometryCollection exceeding limit via WKB hex
		hexNested := func(depth int) []byte {
			var b []byte
			for i := 0; i < depth; i++ {
				var hdr bytes.Buffer
				hdr.WriteByte(1)
				binary.Write(&hdr, binary.LittleEndian, uint32(7))
				binary.Write(&hdr, binary.LittleEndian, uint32(1))
				b = append(b, hdr.Bytes()...)
			}
			pt, _ := gis.NewPoint(0, 0)
			b = append(b, pt.WKB()...)
			return b
		}
		bad := hex.EncodeToString(hexNested(gis.MaxGeomCollections + 3))
		if _, err := gis.NewGEOSGeometry(bad); err == nil {
			t.Fatal("expected deep recursive WKB rejection")
		}
	})
}
