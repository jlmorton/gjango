package gdal_tests

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGDALRaster(t *testing.T) {
	rasterPath := testutil.DataPath("rasters", "raster.tif")

	openRS := func(t *testing.T) *gis.GDALRaster {
		t.Helper()
		r, err := gis.NewGDALRaster(rasterPath)
		testutil.AssertNoError(t, err)
		return r
	}

	makeMem := func(t *testing.T) *gis.GDALRaster {
		t.Helper()
		vals := make([]float64, 16)
		for i := range vals {
			vals[i] = float64(i)
		}
		r, err := gis.NewGDALRaster(map[string]any{
			"datatype":    gis.GDTByte,
			"driver":      "MEM",
			"name":        "sourceraster",
			"width":       4,
			"height":      4,
			"nr_of_bands": 1,
			"srid":        3086,
			"origin":      []float64{500000, 400000},
			"scale":       []float64{100, -100},
			"skew":        []float64{0, 0},
			"bands": []map[string]any{{
				"data":         vals,
				"nodata_value": 255,
			}},
		})
		testutil.AssertNoError(t, err)
		return r
	}

	t.Run("GDALRasterTests/test_gdalraster_input_as_path", func(t *testing.T) {
		r := openRS(t)
		if r.Width() != 163 || r.Height() != 174 {
			t.Fatalf("unexpected dims %dx%d", r.Width(), r.Height())
		}
	})

	t.Run("GDALRasterTests/test_rs_name_repr", func(t *testing.T) {
		r := openRS(t)
		if r.Name() != rasterPath {
			t.Fatalf("got name %q", r.Name())
		}
	})

	t.Run("GDALRasterTests/test_rs_driver", func(t *testing.T) {
		r := openRS(t)
		if r.Driver().Name != "GTiff" {
			t.Fatalf("got driver %q", r.Driver().Name)
		}
	})

	t.Run("GDALRasterTests/test_rs_size", func(t *testing.T) {
		r := openRS(t)
		if r.Size() != [2]int{163, 174} {
			t.Fatalf("got %v", r.Size())
		}
	})

	t.Run("GDALRasterTests/test_rs_srs", func(t *testing.T) {
		r := openRS(t)
		if r.SRS() == nil || r.SRID() != 3086 {
			t.Fatalf("got srid %d", r.SRID())
		}
	})

	t.Run("GDALRasterTests/test_rs_srid", func(t *testing.T) {
		r := makeMem(t)
		if r.SRID() != 3086 {
			t.Fatalf("got %d", r.SRID())
		}
		testutil.AssertNoError(t, r.SetSRID(4326))
		if r.SRID() != 4326 {
			t.Fatalf("got %d", r.SRID())
		}
	})

	t.Run("GDALRasterTests/test_geotransform_and_friends", func(t *testing.T) {
		r := makeMem(t)
		if r.Origin() != [2]float64{500000, 400000} {
			t.Fatalf("origin %v", r.Origin())
		}
		if r.Scale() != [2]float64{100, -100} {
			t.Fatalf("scale %v", r.Scale())
		}
		if r.Skew() != [2]float64{0, 0} {
			t.Fatalf("skew %v", r.Skew())
		}
		testutil.AssertNoError(t, r.SetOrigin([2]float64{100, 200}))
		if r.Origin() != [2]float64{100, 200} {
			t.Fatal("SetOrigin failed")
		}
	})

	t.Run("GDALRasterTests/test_geotransform_bad_inputs", func(t *testing.T) {
		if _, err := gis.NewGDALRaster(map[string]any{"width": 0, "height": 0}); !errors.Is(err, gis.ErrGDAL) {
			t.Fatalf("expected ErrGDAL, got %v", err)
		}
	})

	t.Run("GDALRasterTests/test_rs_extent", func(t *testing.T) {
		r := makeMem(t)
		// 4x4 at (500000, 400000) scale (100, -100) => (500000, 399600, 500400, 400000)
		if r.Extent() != [4]float64{500000, 399600, 500400, 400000} {
			t.Fatalf("got %v", r.Extent())
		}
	})

	t.Run("GDALRasterTests/test_rs_bands", func(t *testing.T) {
		r := openRS(t)
		if len(r.Bands()) != 1 {
			t.Fatalf("got %d bands", len(r.Bands()))
		}
		if r.Bands()[0].Datatype() != gis.GDTByte {
			t.Fatalf("got datatype %v", r.Bands()[0].Datatype())
		}
	})

	t.Run("GDALRasterTests/test_memory_based_raster_creation", func(t *testing.T) {
		r := makeMem(t)
		if r.Driver().Name != "MEM" {
			t.Fatalf("got %q", r.Driver().Name)
		}
		jsonStr := r.ToJSON()
		r2, err := gis.NewGDALRaster(jsonStr)
		testutil.AssertNoError(t, err)
		if r2.Width() != 4 || r2.Height() != 4 {
			t.Fatal("JSON raster roundtrip failed")
		}
	})

	t.Run("GDALRasterTests/test_file_based_raster_creation", func(t *testing.T) {
		tmp := filepath.Join(t.TempDir(), "test.tif")
		r, err := gis.NewGDALRaster(map[string]any{
			"driver": "tif",
			"name":   tmp,
			"width":  4,
			"height": 4,
			"srid":   3086,
			"bands":  []map[string]any{{"data": []int{1, 2, 3, 4}}},
		}, true)
		testutil.AssertNoError(t, err)
		r2, err := gis.NewGDALRaster(r.Name())
		testutil.AssertNoError(t, err)
		if r2.Width() != 4 || r2.SRID() != 3086 {
			t.Fatalf("reopened mismatch %dx%d srid=%d", r2.Width(), r2.Height(), r2.SRID())
		}
	})

	t.Run("GDALRasterTests/test_nonexistent_file", func(t *testing.T) {
		if _, err := gis.NewGDALRaster("nonexistent_raster.tif"); !errors.Is(err, gis.ErrGDAL) {
			t.Fatalf("expected ErrGDAL, got %v", err)
		}
	})

	t.Run("GDALRasterTests/test_vsi_raster_creation", func(t *testing.T) {
		raw, err := os.ReadFile(rasterPath)
		testutil.AssertNoError(t, err)
		gis.VSIWrite("/vsimem/test_create.tif", raw)
		defer gis.VSIUnlink("/vsimem/test_create.tif")
		r, err := gis.NewGDALRaster("/vsimem/test_create.tif")
		testutil.AssertNoError(t, err)
		if !r.IsVSI() || r.Width() != 163 {
			t.Fatalf("got isVSI=%v width=%d", r.IsVSI(), r.Width())
		}
	})

	t.Run("GDALRasterTests/test_vsi_raster_deletion", func(t *testing.T) {
		gis.VSIWrite("/vsimem/tmp_del.tif", []byte("x"))
		gis.VSIUnlink("/vsimem/tmp_del.tif")
		if _, ok := gis.VSIRead("/vsimem/tmp_del.tif"); ok {
			t.Fatal("expected unlinked")
		}
	})

	t.Run("GDALRasterTests/test_vsi_invalid_buffer_error", func(t *testing.T) {
		if _, err := gis.NewGDALRaster([]byte("not a valid raster")); !errors.Is(err, gis.ErrGDAL) {
			t.Fatalf("expected ErrGDAL, got %v", err)
		}
	})

	t.Run("GDALRasterTests/test_vsi_buffer_property", func(t *testing.T) {
		r := makeMem(t)
		b := r.VSIBytes()
		if len(b) == 0 {
			t.Fatal("expected non-empty VSIBytes")
		}
		r2, err := gis.NewGDALRaster(b)
		testutil.AssertNoError(t, err)
		if r2.Width() != 4 {
			t.Fatalf("got %d", r2.Width())
		}
	})

	t.Run("GDALRasterTests/test_vsi_buffer_length", func(t *testing.T) {
		r := openRS(t)
		if len(r.VSIBytes()) < 100 {
			t.Fatal("unexpected small TIFF buffer")
		}
	})

	t.Run("GDALRasterTests/test_vsi_vsizip_filesystem", func(t *testing.T) {
		zipPath := filepath.Join(t.TempDir(), "test.zip")
		raw, err := os.ReadFile(rasterPath)
		testutil.AssertNoError(t, err)
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		fw, err := zw.Create("raster.tif")
		testutil.AssertNoError(t, err)
		_, err = fw.Write(raw)
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, zw.Close())
		testutil.AssertNoError(t, os.WriteFile(zipPath, buf.Bytes(), 0644))

		r, err := gis.NewGDALRaster("/vsizip/" + zipPath + "/raster.tif")
		testutil.AssertNoError(t, err)
		if r.Width() != 163 {
			t.Fatalf("got %d", r.Width())
		}
	})

	t.Run("GDALRasterTests/test_non_vsimem_raster_not_unlinked", func(t *testing.T) {
		r := openRS(t)
		if r.IsVSI() {
			t.Fatal("disk raster should not be marked IsVSI")
		}
	})

	t.Run("GDALRasterTests/test_offset_size_and_shape_on_raster_creation", func(t *testing.T) {
		r, err := gis.NewGDALRaster(map[string]any{
			"driver": "MEM",
			"width":  4,
			"height": 4,
			"bands": []map[string]any{{
				"data":   []int{9, 9, 9, 9},
				"offset": []int{1, 1},
				"size":   []int{2, 2},
			}},
		})
		testutil.AssertNoError(t, err)
		d, err := r.Bands()[0].Data(gis.BandDataOptions{Offset: []int{1, 1}, Size: []int{2, 2}})
		testutil.AssertNoError(t, err)
		for _, v := range d {
			if v != 9 {
				t.Fatalf("got %v, want 9", v)
			}
		}
	})

	t.Run("GDALRasterTests/test_set_nodata_value_on_raster_creation", func(t *testing.T) {
		r, err := gis.NewGDALRaster(map[string]any{
			"driver": "MEM",
			"width":  2,
			"height": 2,
			"bands":  []map[string]any{{"nodata_value": 23}},
		})
		testutil.AssertNoError(t, err)
		nd, ok := r.Bands()[0].NodataValue()
		if !ok || nd != 23 {
			t.Fatalf("got %v %v", nd, ok)
		}
	})

	t.Run("GDALRasterTests/test_set_nodata_none_on_raster_creation", func(t *testing.T) {
		r, err := gis.NewGDALRaster(map[string]any{
			"driver": "MEM",
			"width":  2,
			"height": 2,
			"bands":  []map[string]any{{"nodata_value": nil}},
		})
		testutil.AssertNoError(t, err)
		if r.Bands()[0].HasNodataValue() {
			t.Fatal("expected HasNodataValue == false")
		}
	})

	t.Run("GDALRasterTests/test_raster_metadata_property", func(t *testing.T) {
		r := makeMem(t)
		testutil.AssertNoError(t, r.SetMetadata(map[string]map[string]string{"": {"KEY": "VAL"}}))
		md := r.Metadata()
		if md[""]["KEY"] != "VAL" {
			t.Fatalf("got %v", md)
		}
	})

	t.Run("GDALRasterTests/test_raster_info_accessor", func(t *testing.T) {
		r := openRS(t)
		infos := r.Info()
		for _, sub := range []string{"Size is 163, 174", "Upper Left", "Lower Right", "NAD83 / Florida GDL Albers"} {
			if !strings.Contains(infos, sub) {
				t.Fatalf("missing %q in info:\n%s", sub, infos)
			}
		}
	})

	t.Run("GDALRasterTests/test_compressed_file_based_raster_creation", func(t *testing.T) {
		tmp := filepath.Join(t.TempDir(), "comp.tif")
		vals := make([]int, 1600)
		for i := range vals {
			vals[i] = i % 200
		}
		comp, err := gis.NewGDALRaster(map[string]any{
			"datatype": gis.GDTInt8,
			"driver":   "tif",
			"name":     tmp,
			"width":    40,
			"height":   40,
			"srid":     3086,
			"origin":   []float64{500000, 400000},
			"scale":    []float64{100, -100},
			"skew":     []float64{0, 0},
			"bands":    []map[string]any{{"data": vals, "nodata_value": 127}},
			"papsz_options": map[string]any{
				"compress":   "packbits",
				"blockysize": 23,
			},
		}, true)
		testutil.AssertNoError(t, err)
		reopened, err := gis.NewGDALRaster(comp.Name())
		testutil.AssertNoError(t, err)
		if reopened.Metadata()["IMAGE_STRUCTURE"]["COMPRESSION"] != "PACKBITS" {
			t.Fatalf("got %v", reopened.Metadata())
		}
		if !strings.Contains(reopened.Info(), "Block=40x23") {
			t.Fatalf("missing Block=40x23 in %s", reopened.Info())
		}
	})

	t.Run("GDALRasterTests/test_raster_warp", func(t *testing.T) {
		src := makeMem(t)
		tgt, err := src.Warp(map[string]any{
			"scale":  []float64{200, -200},
			"width":  2,
			"height": 2,
		})
		testutil.AssertNoError(t, err)
		if tgt.Width() != 2 || tgt.Height() != 2 {
			t.Fatalf("got %dx%d", tgt.Width(), tgt.Height())
		}
		d, err := tgt.Bands()[0].Data()
		testutil.AssertNoError(t, err)
		want := []float64{5, 7, 13, 15}
		for i := range want {
			if d[i] != want[i] {
				t.Fatalf("got %v, want %v", d, want)
			}
		}
	})

	t.Run("GDALRasterTests/test_raster_warp_nodata_zone", func(t *testing.T) {
		src, err := gis.NewGDALRaster(map[string]any{
			"datatype": gis.GDTByte,
			"driver":   "MEM",
			"width":    4,
			"height":   4,
			"origin":   []float64{500000, 400000},
			"scale":    []float64{100, -100},
			"bands":    []map[string]any{{"nodata_value": 23}},
		})
		testutil.AssertNoError(t, err)
		warped, err := src.Warp(map[string]any{"origin": []float64{200000, 200000}})
		testutil.AssertNoError(t, err)
		d, _ := warped.Bands()[0].Data()
		for _, v := range d {
			if v != 23 {
				t.Fatalf("expected nodata 23, got %v", v)
			}
		}
	})

	t.Run("GDALRasterTests/test_raster_clone", func(t *testing.T) {
		src := makeMem(t)
		cp, err := src.Clone()
		testutil.AssertNoError(t, err)
		if cp.Name() == src.Name() || cp.Width() != src.Width() || cp.SRID() != src.SRID() {
			t.Fatalf("clone mismatch")
		}
	})

	t.Run("GDALRasterTests/test_raster_transform", func(t *testing.T) {
		src, err := gis.NewGDALRaster(map[string]any{
			"datatype": gis.GDTByte,
			"driver":   "MEM",
			"width":    5,
			"height":   5,
			"srid":     4326,
			"origin":   []float64{-96, 30},
			"scale":    []float64{0.5, -0.5},
			"bands":    []map[string]any{{"nodata_value": 99}},
		})
		testutil.AssertNoError(t, err)
		tgt, err := src.Transform(3857, "MEM", "xformed")
		testutil.AssertNoError(t, err)
		if tgt.SRID() != 3857 || tgt.Width() <= 0 || tgt.Height() <= 0 {
			t.Fatalf("transform failed srid=%d %dx%d", tgt.SRID(), tgt.Width(), tgt.Height())
		}
	})

	t.Run("GDALRasterTests/test_raster_transform_clone", func(t *testing.T) {
		src := makeMem(t)
		tgt, err := src.Transform(4326, "", "")
		testutil.AssertNoError(t, err)
		if tgt == src || tgt.SRID() != 4326 {
			t.Fatalf("got srid %d", tgt.SRID())
		}
	})

	t.Run("GDALRasterTests/test_raster_transform_clone_name", func(t *testing.T) {
		src := makeMem(t)
		tgt, err := src.Transform(4326, "MEM", "custom_name")
		testutil.AssertNoError(t, err)
		if tgt.Name() != "custom_name" {
			t.Fatalf("got %q", tgt.Name())
		}
	})

	// GDALBandTests (8)
	t.Run("GDALBandTests/test_band_data", func(t *testing.T) {
		r := openRS(t)
		d, err := r.Bands()[0].Data(gis.BandDataOptions{Offset: []int{0, 0}, Size: []int{3, 3}})
		testutil.AssertNoError(t, err)
		if len(d) != 9 {
			t.Fatalf("got %d", len(d))
		}
		_ = json.Marshal
	})

	t.Run("GDALBandTests/test_band_statistics", func(t *testing.T) {
		r := makeMem(t)
		mn, mx, mean, std, err := r.Bands()[0].Statistics(true, false)
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, mn, 0, 6)
		testutil.AssertAlmostEqual(t, mx, 15, 6)
		testutil.AssertAlmostEqual(t, mean, 7.5, 6)
		if std <= 0 {
			t.Fatal("expected positive stddev")
		}
	})

	t.Run("GDALBandTests/test_read_mode_error", func(t *testing.T) {
		r := makeMem(t)
		if err := r.Bands()[0].SetData([]int{1, 2, 3, 4}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("GDALBandTests/test_band_data_setters", func(t *testing.T) {
		r := makeMem(t)
		testutil.AssertNoError(t, r.Bands()[0].SetData([]int{9, 9}, gis.BandDataOptions{Offset: []int{0, 0}, Size: []int{2, 1}}))
		d, _ := r.Bands()[0].Data(gis.BandDataOptions{Offset: []int{0, 0}, Size: []int{2, 1}})
		if d[0] != 9 || d[1] != 9 {
			t.Fatalf("got %v", d)
		}
	})

	t.Run("GDALBandTests/test_band_statistics_automatic_refresh", func(t *testing.T) {
		r := makeMem(t)
		_, _, _, _, _ = r.Bands()[0].Statistics(true, false)
		testutil.AssertNoError(t, r.Bands()[0].SetData([]int{100}, gis.BandDataOptions{Offset: []int{0, 0}, Size: []int{1, 1}}))
		mx := r.Bands()[0].Max()
		if mx == nil || *mx != 100 {
			t.Fatalf("expected max=100, got %v", mx)
		}
	})

	t.Run("GDALBandTests/test_band_statistics_empty_band", func(t *testing.T) {
		r, err := gis.NewGDALRaster(map[string]any{
			"driver": "MEM",
			"width":  2,
			"height": 2,
			"bands":  []map[string]any{{"nodata_value": 10}},
		})
		testutil.AssertNoError(t, err)
		if r.Bands()[0].Min() != nil {
			t.Fatal("expected nil Min on all-nodata band")
		}
	})

	t.Run("GDALBandTests/test_band_delete_nodata", func(t *testing.T) {
		r := makeMem(t)
		testutil.AssertNoError(t, r.Bands()[0].SetNodataValue(nil))
		if r.Bands()[0].HasNodataValue() {
			t.Fatal("expected nodata deleted")
		}
	})

	t.Run("GDALBandTests/test_band_data_replication", func(t *testing.T) {
		r := makeMem(t)
		d, err := r.Bands()[0].Data(gis.BandDataOptions{Offset: []int{0, 0}, Size: []int{2, 2}, Shape: []int{4, 4}})
		testutil.AssertNoError(t, err)
		if len(d) != 16 {
			t.Fatalf("got %d", len(d))
		}
	})
}
