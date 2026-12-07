package gis

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"encoding/json"
)

// GDAL data type constants matching GDAL / Django GDT values.
const (
	GDTUnknown  = 0
	GDTByte     = 1
	GDTUInt16   = 2
	GDTInt16    = 3
	GDTUInt32   = 4
	GDTInt32    = 5
	GDTFloat32  = 6
	GDTFloat64  = 7
	GDTCInt16   = 8
	GDTCInt32   = 9
	GDTCFloat32 = 10
	GDTCFloat64 = 11
	GDTInt8     = 14
)

var gdalTypeNames = map[int]string{
	GDTUnknown:  "Unknown",
	GDTByte:     "Byte",
	GDTUInt16:   "UInt16",
	GDTInt16:    "Int16",
	GDTUInt32:   "UInt32",
	GDTInt32:    "Int32",
	GDTFloat32:  "Float32",
	GDTFloat64:  "Float64",
	GDTCInt16:   "CInt16",
	GDTCInt32:   "CInt32",
	GDTCFloat32: "CFloat32",
	GDTCFloat64: "CFloat64",
	GDTInt8:     "Int8",
}

// Color interpretation names matching GDAL.
var colorInterpNames = map[int]string{
	0:  "Undefined",
	1:  "Gray",
	2:  "Palette",
	3:  "Red",
	4:  "Green",
	5:  "Blue",
	6:  "Alpha",
	7:  "Hue",
	8:  "Saturation",
	9:  "Lightness",
	10: "Cyan",
	11: "Magenta",
	12: "Yellow",
	13: "Black",
	14: "YCbCr_Y",
	15: "YCbCr_Cb",
	16: "YCbCr_Cr",
}

// In-memory VSI filesystem (/vsimem/...).
var (
	vsimemMu    sync.RWMutex
	vsimemFiles = map[string][]byte{}
)

// VSIWrite stores bytes in /vsimem/ virtual filesystem.
func VSIWrite(name string, data []byte) {
	vsimemMu.Lock()
	defer vsimemMu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	vsimemFiles[name] = cp
}

// VSIRead reads bytes from /vsimem/ virtual filesystem.
func VSIRead(name string) ([]byte, bool) {
	vsimemMu.RLock()
	defer vsimemMu.RUnlock()
	data, ok := vsimemFiles[name]
	if !ok {
		return nil, false
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, true
}

// VSIUnlink deletes a file from /vsimem/.
func VSIUnlink(name string) {
	vsimemMu.Lock()
	defer vsimemMu.Unlock()
	delete(vsimemFiles, name)
}

// VSIClear removes all /vsimem/ entries.
func VSIClear() {
	vsimemMu.Lock()
	defer vsimemMu.Unlock()
	vsimemFiles = map[string][]byte{}
}

// GDALRaster represents a geospatial raster dataset (pure-Go GeoTIFF / MEM / VSI / WKB Raster).
type GDALRaster struct {
	CPointerBase
	mu sync.RWMutex

	name         string
	driver       *Driver
	write        bool
	isVSI        bool
	width        int
	height       int
	geotransform [6]float64 // [originX, scaleX, skewX, originY, skewY, scaleY]
	srs          *SpatialReference
	bands        []*GDALBand
	metadata     map[string]map[string]string
	papszOptions map[string]string
	blockSize    [2]int // blockX, blockY
}

// GDALBand represents a single raster band inside a GDALRaster.
type GDALBand struct {
	CPointerBase
	raster      *GDALRaster
	number      int // 1-based
	datatype    int
	colorInterp int
	description string
	hasNodata   bool
	nodata      float64
	data        []float64 // row-major, len == width*height
	metadata    map[string]map[string]string

	hasStats bool
	minVal   float64
	maxVal   float64
	meanVal  float64
	stdVal   float64
}

// BandDataOptions configures band Data() / SetData() window and resampling.
type BandDataOptions struct {
	Offset []int
	Size   []int
	Shape  []int
}

// BandConfig defines a band when creating a raster from configuration.
type BandConfig struct {
	Data        any
	Datatype    int
	NodataValue any
	Offset      []int
	Size        []int
	ColorInterp int
	Description string
	Metadata    map[string]map[string]string
}

// NewGDALRaster constructs or opens a GDALRaster from:
// - file path (GeoTIFF, /vsimem/..., /vsizip/...)
// - JSON string starting with '{'
// - []byte (GeoTIFF, WKB Raster, JSON)
// - map[string]any (dictionary raster definition matching Django)
// - *GDALRaster (returns same or cloned)
func NewGDALRaster(input any, write ...bool) (*GDALRaster, error) {
	canWrite := false
	if len(write) > 0 {
		canWrite = write[0]
	}
	if input == nil {
		return nil, fmt.Errorf("%w: raster input cannot be nil", ErrGDAL)
	}

	switch v := input.(type) {
	case *GDALRaster:
		if v == nil {
			return nil, fmt.Errorf("%w: raster input cannot be nil", ErrGDAL)
		}
		return v, nil
	case []byte:
		return rasterFromBytes(v, "/vsimem/buffer.tif", canWrite)
	case string:
		trimmed := strings.TrimSpace(v)
		if strings.HasPrefix(trimmed, "{") {
			var cfg map[string]any
			if err := json.Unmarshal([]byte(trimmed), &cfg); err != nil {
				return nil, fmt.Errorf("%w: invalid raster JSON: %v", ErrGDAL, err)
			}
			return rasterFromConfig(cfg, true)
		}
		// Check hex WKB raster
		if isHexWKBRaster(trimmed) {
			raw, err := hex.DecodeString(trimmed)
			if err == nil {
				if r, err := parseWKBRaster(raw); err == nil {
					return r, nil
				}
			}
		}
		return openRasterPath(v, canWrite)
	case map[string]any:
		return rasterFromConfig(v, canWrite)
	default:
		return nil, fmt.Errorf("%w: unsupported GDALRaster input type %T", ErrGDAL, input)
	}
}

func openRasterPath(path string, canWrite bool) (*GDALRaster, error) {
	var raw []byte
	isVSI := false
	if strings.HasPrefix(path, "/vsimem/") {
		isVSI = true
		var ok bool
		raw, ok = VSIRead(path)
		if !ok {
			return nil, fmt.Errorf("%w: Unable to open %s", ErrGDAL, path)
		}
	} else if strings.HasPrefix(path, "/vsizip/") {
		var err error
		raw, err = readVSIZipFile(path)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrGDAL, err)
		}
	} else {
		var err error
		raw, err = os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("%w: Unable to read raster source input %q: %v", ErrGDAL, path, err)
		}
	}

	r, err := rasterFromBytes(raw, path, canWrite)
	if err != nil {
		return nil, err
	}
	r.name = path
	r.isVSI = isVSI
	// Load PAM .aux.xml if present on disk
	if !isVSI && !strings.HasPrefix(path, "/vsizip/") {
		r.loadAuxXML()
	}
	return r, nil
}

func readVSIZipFile(vsiPath string) ([]byte, error) {
	rest := strings.TrimPrefix(vsiPath, "/vsizip/")
	// Format: /path/to/archive.zip/internal/file.tif
	idx := strings.Index(strings.ToLower(rest), ".zip/")
	if idx < 0 {
		return nil, fmt.Errorf("invalid vsizip path: %s", vsiPath)
	}
	zipPath := rest[:idx+4]
	inner := strings.TrimPrefix(rest[idx+5:], "/")
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.TrimPrefix(f.Name, "/") == inner {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("file %s not found in %s", inner, zipPath)
}

func rasterFromBytes(raw []byte, name string, canWrite bool) (*GDALRaster, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var cfg map[string]any
		if err := json.Unmarshal(trimmed, &cfg); err == nil {
			return rasterFromConfig(cfg, canWrite)
		}
	}
	// Check PostGIS WKB Raster (endian 0 or 1, version 0)
	if len(raw) >= 61 && (raw[0] == 0 || raw[0] == 1) {
		var bo binary.ByteOrder = binary.LittleEndian
		if raw[0] == 0 {
			bo = binary.BigEndian
		}
		if bo.Uint16(raw[1:3]) == 0 {
			if r, err := parseWKBRaster(raw); err == nil {
				r.name = name
				r.write = canWrite
				return r, nil
			}
		}
	}
	// Check TIFF magic
	if len(raw) >= 8 && ((raw[0] == 'I' && raw[1] == 'I' && raw[2] == 42 && raw[3] == 0) ||
		(raw[0] == 'M' && raw[1] == 'M' && raw[2] == 0 && raw[3] == 42)) {
		r, err := parseGeoTIFF(raw, name)
		if err != nil {
			return nil, err
		}
		r.write = canWrite
		return r, nil
	}
	return nil, fmt.Errorf("%w: unrecognized raster format (%d bytes)", ErrGDAL, len(raw))
}

func isHexWKBRaster(s string) bool {
	if len(s) < 122 || len(s)%2 != 0 {
		return false
	}
	return strings.HasPrefix(s, "010000") || strings.HasPrefix(s, "000000")
}

func rasterFromConfig(cfg map[string]any, canWrite bool) (*GDALRaster, error) {
	width := intFromAny(cfg["width"], 0)
	height := intFromAny(cfg["height"], 0)
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("%w: raster width and height must be positive", ErrGDAL)
	}

	drvName := "MEM"
	if d, ok := cfg["driver"]; ok && d != nil {
		if ds, ok := d.(string); ok && ds != "" {
			drv, err := NewDriver(ds)
			if err != nil {
				return nil, err
			}
			drvName = drv.Name
		}
	}
	name, _ := cfg["name"].(string)
	if name == "" && drvName == "MEM" {
		name = ""
	}
	isVSI := strings.HasPrefix(name, "/vsimem/")
	if isVSI && drvName == "MEM" {
		// /vsimem/ path with no explicit driver still stores TIFF if requested or MEM
	}

	datatype := intFromAny(cfg["datatype"], GDTByte)
	if datatype == 0 {
		datatype = GDTByte
	}

	origin := [2]float64{0, 0}
	if o, ok := floatSliceFromAny(cfg["origin"]); ok && len(o) >= 2 {
		origin[0], origin[1] = o[0], o[1]
	}
	scale := [2]float64{1, -1}
	if s, ok := floatSliceFromAny(cfg["scale"]); ok && len(s) >= 2 {
		scale[0], scale[1] = s[0], s[1]
	}
	skew := [2]float64{0, 0}
	if sk, ok := floatSliceFromAny(cfg["skew"]); ok && len(sk) >= 2 {
		skew[0], skew[1] = sk[0], sk[1]
	}

	var srs *SpatialReference
	if sVal, ok := cfg["srs"]; ok && sVal != nil {
		var err error
		srs, err = NewSpatialReference(sVal)
		if err != nil {
			return nil, err
		}
	} else if srid := intFromAny(cfg["srid"], 0); srid != 0 {
		var err error
		srs, err = NewSpatialReference(srid)
		if err != nil {
			return nil, err
		}
	}

	drv, err := NewDriver(drvName)
	if err != nil {
		return nil, err
	}

	papsz := map[string]string{}
	if po, ok := cfg["papsz_options"].(map[string]any); ok {
		for k, v := range po {
			papsz[strings.ToUpper(k)] = fmt.Sprintf("%v", v)
		}
	} else if po, ok := cfg["papsz_options"].(map[string]string); ok {
		for k, v := range po {
			papsz[strings.ToUpper(k)] = v
		}
	}

	blockX := width
	blockY := intFromAny(papsz["BLOCKYSIZE"], height)
	if bx := intFromAny(papsz["BLOCKXSIZE"], 0); bx > 0 && strings.EqualFold(papsz["TILED"], "YES") {
		blockX = bx
	}
	if blockY <= 0 || blockY > height {
		blockY = height
	}

	r := &GDALRaster{
		name:         name,
		driver:       drv,
		write:        canWrite,
		isVSI:        isVSI,
		width:        width,
		height:       height,
		geotransform: [6]float64{origin[0], scale[0], skew[0], origin[1], skew[1], scale[1]},
		srs:          srs,
		metadata:     map[string]map[string]string{},
		papszOptions: papsz,
		blockSize:    [2]int{blockX, blockY},
	}

	if md, ok := cfg["metadata"].(map[string]any); ok {
		for dom, kv := range md {
			if sub, ok := kv.(map[string]any); ok {
				if r.metadata[dom] == nil {
					r.metadata[dom] = map[string]string{}
				}
				for k, v := range sub {
					r.metadata[dom][k] = fmt.Sprintf("%v", v)
				}
			}
		}
	}
	if comp, ok := papsz["COMPRESS"]; ok && comp != "" && !strings.EqualFold(comp, "NONE") {
		if r.metadata["IMAGE_STRUCTURE"] == nil {
			r.metadata["IMAGE_STRUCTURE"] = map[string]string{}
		}
		r.metadata["IMAGE_STRUCTURE"]["COMPRESSION"] = strings.ToUpper(comp)
	}

	nrBands := intFromAny(cfg["nr_of_bands"], 0)
	var rawBands []any
	if bs, ok := cfg["bands"].([]any); ok {
		rawBands = bs
	} else if bms, ok := cfg["bands"].([]map[string]any); ok {
		for _, bm := range bms {
			rawBands = append(rawBands, bm)
		}
	}
	if nrBands == 0 {
		nrBands = len(rawBands)
	}
	if nrBands == 0 {
		nrBands = 1
	}

	for i := 0; i < nrBands; i++ {
		bandDT := datatype
		band := &GDALBand{
			raster:      r,
			number:      i + 1,
			datatype:    bandDT,
			colorInterp: 1,
			data:        make([]float64, width*height),
			metadata:    map[string]map[string]string{},
		}
		if strings.EqualFold(papsz["PIXELTYPE"], "SIGNEDBYTE") && bandDT == GDTByte {
			band.metadata["IMAGE_STRUCTURE"] = map[string]string{"PIXELTYPE": "SIGNEDBYTE"}
		}
		if i < len(rawBands) {
			if bm, ok := rawBands[i].(map[string]any); ok {
				if dt := intFromAny(bm["datatype"], 0); dt != 0 {
					band.datatype = dt
				}
				if nv, ok := bm["nodata_value"]; ok && nv != nil {
					if fv, ok := floatFromAny(nv); ok {
						band.hasNodata = true
						band.nodata = fv
						for k := range band.data {
							band.data[k] = fv
						}
					}
				}
				if d, ok := bm["data"]; ok && d != nil {
					var offset, size []int
					if o, ok := intSliceFromAny(bm["offset"]); ok {
						offset = o
					}
					if s, ok := intSliceFromAny(bm["size"]); ok {
						size = s
					}
					if err := band.setDataInternal(d, offset, size); err != nil {
						return nil, err
					}
				}
			}
		}
		r.bands = append(r.bands, band)
	}

	// If file-based or /vsimem/ GTiff, persist immediately
	if r.driver.Name == "GTiff" && r.name != "" {
		if err := r.flush(); err != nil {
			return nil, err
		}
	} else if r.isVSI && r.name != "" {
		if err := r.flush(); err != nil {
			return nil, err
		}
	}

	return r, nil
}

func (r *GDALRaster) Name() string          { r.mu.RLock(); defer r.mu.RUnlock(); return r.name }
func (r *GDALRaster) Driver() *Driver       { return r.driver }
func (r *GDALRaster) Width() int            { return r.width }
func (r *GDALRaster) Height() int           { return r.height }
func (r *GDALRaster) Size() [2]int          { return [2]int{r.width, r.height} }
func (r *GDALRaster) IsVSI() bool           { return r.isVSI }
func (r *GDALRaster) SRS() *SpatialReference { r.mu.RLock(); defer r.mu.RUnlock(); return r.srs }
func (r *GDALRaster) SetSRS(srsInput any) error {
	var s *SpatialReference
	if srsInput != nil {
		var err error
		s, err = NewSpatialReference(srsInput)
		if err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.srs = s
	r.mu.Unlock()
	return r.flushIfWrite()
}
func (r *GDALRaster) SRID() int {
	if r.srs == nil {
		return 0
	}
	srid, _ := r.srs.SRID()
	return srid
}
func (r *GDALRaster) SetSRID(srid int) error {
	return r.SetSRS(srid)
}
func (r *GDALRaster) Geotransform() [6]float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.geotransform
}
func (r *GDALRaster) SetGeotransform(gt [6]float64) error {
	r.mu.Lock()
	r.geotransform = gt
	r.mu.Unlock()
	return r.flushIfWrite()
}
func (r *GDALRaster) Origin() [2]float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return [2]float64{r.geotransform[0], r.geotransform[3]}
}
func (r *GDALRaster) SetOrigin(o [2]float64) error {
	r.mu.Lock()
	r.geotransform[0] = o[0]
	r.geotransform[3] = o[1]
	r.mu.Unlock()
	return r.flushIfWrite()
}
func (r *GDALRaster) Scale() [2]float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return [2]float64{r.geotransform[1], r.geotransform[5]}
}
func (r *GDALRaster) SetScale(s [2]float64) error {
	r.mu.Lock()
	r.geotransform[1] = s[0]
	r.geotransform[5] = s[1]
	r.mu.Unlock()
	return r.flushIfWrite()
}
func (r *GDALRaster) Skew() [2]float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return [2]float64{r.geotransform[2], r.geotransform[4]}
}
func (r *GDALRaster) SetSkew(sk [2]float64) error {
	r.mu.Lock()
	r.geotransform[2] = sk[0]
	r.geotransform[4] = sk[1]
	r.mu.Unlock()
	return r.flushIfWrite()
}
func (r *GDALRaster) Extent() [4]float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	gt := r.geotransform
	cornersX := []float64{
		gt[0],
		gt[0] + float64(r.width)*gt[1],
		gt[0] + float64(r.height)*gt[2],
		gt[0] + float64(r.width)*gt[1] + float64(r.height)*gt[2],
	}
	cornersY := []float64{
		gt[3],
		gt[3] + float64(r.width)*gt[4],
		gt[3] + float64(r.height)*gt[5],
		gt[3] + float64(r.width)*gt[4] + float64(r.height)*gt[5],
	}
	minX, maxX := cornersX[0], cornersX[0]
	minY, maxY := cornersY[0], cornersY[0]
	for i := 1; i < 4; i++ {
		if cornersX[i] < minX {
			minX = cornersX[i]
		}
		if cornersX[i] > maxX {
			maxX = cornersX[i]
		}
		if cornersY[i] < minY {
			minY = cornersY[i]
		}
		if cornersY[i] > maxY {
			maxY = cornersY[i]
		}
	}
	return [4]float64{minX, minY, maxX, maxY}
}
func (r *GDALRaster) Bands() []*GDALBand { return r.bands }

func (r *GDALRaster) Metadata() map[string]map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := map[string]map[string]string{}
	for dom, kv := range r.metadata {
		cp := map[string]string{}
		for k, v := range kv {
			cp[k] = v
		}
		out[dom] = cp
	}
	return out
}

func (r *GDALRaster) SetMetadata(md map[string]map[string]string) error {
	r.mu.Lock()
	for dom, kv := range md {
		if kv == nil {
			delete(r.metadata, dom)
			continue
		}
		if r.metadata[dom] == nil {
			r.metadata[dom] = map[string]string{}
		}
		for k, v := range kv {
			if v == "" {
				delete(r.metadata[dom], k)
			} else {
				r.metadata[dom][k] = v
			}
		}
	}
	r.mu.Unlock()
	return r.flushIfWrite()
}

// VSIBytes returns the raw bytes for a /vsimem/ raster or serialized GeoTIFF.
func (r *GDALRaster) VSIBytes() []byte {
	if r.isVSI && r.name != "" {
		if b, ok := VSIRead(r.name); ok {
			return b
		}
	}
	b, _ := r.encodeGeoTIFF()
	return b
}

// Info formats a GDALInfo-style summary string for this raster.
func (r *GDALRaster) Info() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var sb strings.Builder
	drvLong := "In Memory Raster"
	if r.driver != nil && r.driver.Name == "GTiff" {
		drvLong = "GeoTIFF"
	}
	fmt.Fprintf(&sb, "Driver: %s/%s\n", r.driver.Name, drvLong)
	fmt.Fprintf(&sb, "Files: %s\n", r.name)
	fmt.Fprintf(&sb, "Size is %d, %d\n", r.width, r.height)
	if r.srs != nil {
		sb.WriteString("Coordinate System is:\n")
		sb.WriteString(r.srs.WKT())
		sb.WriteByte('\n')
	}
	gt := r.geotransform
	fmt.Fprintf(&sb, "Origin = (%.15f,%.15f)\n", gt[0], gt[3])
	fmt.Fprintf(&sb, "Pixel Size = (%.15f,%.15f)\n", gt[1], gt[5])

	if len(r.metadata) > 0 {
		if def, ok := r.metadata[""]; ok && len(def) > 0 {
			sb.WriteString("Metadata:\n")
			keys := sortedMapKeys(def)
			for _, k := range keys {
				fmt.Fprintf(&sb, "  %s=%s\n", k, def[k])
			}
		}
		if img, ok := r.metadata["IMAGE_STRUCTURE"]; ok && len(img) > 0 {
			sb.WriteString("Image Structure Metadata:\n")
			keys := sortedMapKeys(img)
			for _, k := range keys {
				fmt.Fprintf(&sb, "  %s=%s\n", k, img[k])
			}
		}
	}

	// Corner coordinates
	ulx, uly := gt[0], gt[3]
	llx := gt[0] + float64(r.height)*gt[2]
	lly := gt[3] + float64(r.height)*gt[5]
	urx := gt[0] + float64(r.width)*gt[1]
	ury := gt[3] + float64(r.width)*gt[4]
	lrx := gt[0] + float64(r.width)*gt[1] + float64(r.height)*gt[2]
	lry := gt[3] + float64(r.width)*gt[4] + float64(r.height)*gt[5]
	cx := (ulx + lrx) / 2
	cy := (uly + lry) / 2

	sb.WriteString("Corner Coordinates:\n")
	sb.WriteString(r.formatCorner("Upper Left ", ulx, uly))
	sb.WriteString(r.formatCorner("Lower Left ", llx, lly))
	sb.WriteString(r.formatCorner("Upper Right", urx, ury))
	sb.WriteString(r.formatCorner("Lower Right", lrx, lry))
	sb.WriteString(r.formatCorner("Center     ", cx, cy))

	bx, by := r.blockSize[0], r.blockSize[1]
	if bx == 0 {
		bx = r.width
	}
	if by == 0 {
		by = r.height
	}
	for _, b := range r.bands {
		dtName := gdalTypeNames[b.datatype]
		if dtName == "" {
			dtName = "Byte"
		}
		ci := colorInterpNames[b.colorInterp]
		if ci == "" {
			ci = "Gray"
		}
		fmt.Fprintf(&sb, "Band %d Block=%dx%d Type=%s, ColorInterp=%s\n", b.number, bx, by, dtName, ci)
		if b.hasStats {
			fmt.Fprintf(&sb, "  Min=%.3f Max=%.3f\n", b.minVal, b.maxVal)
			fmt.Fprintf(&sb, "  Minimum=%.3f, Maximum=%.3f, Mean=%.3f, StdDev=%.3f\n", b.minVal, b.maxVal, b.meanVal, b.stdVal)
		}
		if b.hasNodata {
			fmt.Fprintf(&sb, "  NoData Value=%v\n", b.nodata)
		}
	}
	return sb.String()
}

func (r *GDALRaster) formatCorner(label string, x, y float64) string {
	lon, lat := x, y
	hasLonLat := false
	if r.srs != nil {
		if srs4326, err := NewSpatialReference(4326); err == nil {
			if ct, err := NewCoordTransform(r.srs, srs4326); err == nil {
				if tx, ty, _, err := ct.TransformPoint(x, y, 0); err == nil {
					lon, lat = tx, ty
					hasLonLat = true
				}
			}
		}
	}
	if hasLonLat {
		return fmt.Sprintf("%s ( %11.3f, %11.3f) (%s, %s)\n",
			label, x, y, formatDMS(lon, "E", "W"), formatDMS(lat, "N", "S"))
	}
	return fmt.Sprintf("%s ( %11.3f, %11.3f)\n", label, x, y)
}

func formatDMS(deg float64, posHem, negHem string) string {
	hem := posHem
	if deg < 0 {
		hem = negHem
		deg = -deg
	}
	d := int(math.Floor(deg))
	rem := (deg - float64(d)) * 60.0
	m := int(math.Floor(rem))
	s := (rem - float64(m)) * 60.0
	if s >= 59.995 {
		s = 0
		m++
	}
	if m >= 60 {
		m = 0
		d++
	}
	return fmt.Sprintf("%3dd%2d'%5.2f\"%s", d, m, s, hem)
}

func (r *GDALRaster) flushIfWrite() error {
	if r.write {
		return r.flush()
	}
	return nil
}

func (r *GDALRaster) flush() error {
	if r.name == "" {
		return nil
	}
	data, err := r.encodeGeoTIFF()
	if err != nil {
		return err
	}
	if r.isVSI || strings.HasPrefix(r.name, "/vsimem/") {
		VSIWrite(r.name, data)
		return nil
	}
	if r.driver != nil && r.driver.Name == "MEM" {
		return nil
	}
	return os.WriteFile(r.name, data, 0644)
}

// Clone creates an independent copy of the raster.
func (r *GDALRaster) Clone(name ...string) (*GDALRaster, error) {
	cloneName := ""
	if len(name) > 0 && name[0] != "" {
		cloneName = name[0]
	} else if r.name != "" {
		ext := filepath.Ext(r.name)
		base := strings.TrimSuffix(r.name, ext)
		if ext == "" {
			ext = "." + r.driver.Name
		}
		if r.driver.Name == "MEM" {
			cloneName = base + "_copy.MEM"
		} else {
			f, err := os.CreateTemp("", "gjango_clone_*"+ext)
			if err != nil {
				return nil, err
			}
			cloneName = f.Name()
			f.Close()
		}
	} else {
		cloneName = "_copy.MEM"
	}

	bandCfgs := make([]map[string]any, len(r.bands))
	for i, b := range r.bands {
		cp := make([]float64, len(b.data))
		copy(cp, b.data)
		bm := map[string]any{
			"datatype": b.datatype,
			"data":     cp,
		}
		if b.hasNodata {
			bm["nodata_value"] = b.nodata
		}
		bandCfgs[i] = bm
	}
	cfg := map[string]any{
		"name":          cloneName,
		"driver":        r.driver.Name,
		"width":         r.width,
		"height":        r.height,
		"origin":        []float64{r.geotransform[0], r.geotransform[3]},
		"scale":         []float64{r.geotransform[1], r.geotransform[5]},
		"skew":          []float64{r.geotransform[2], r.geotransform[4]},
		"datatype":      r.bands[0].datatype,
		"bands":         bandCfgs,
		"papsz_options": r.papszOptions,
	}
	if r.srs != nil {
		cfg["srs"] = r.srs
	}
	return rasterFromConfig(cfg, r.write)
}

// Warp creates a warped copy with altered geometry/driver/options.
func (r *GDALRaster) Warp(data map[string]any) (*GDALRaster, error) {
	targetWidth := intFromAny(data["width"], r.width)
	targetHeight := intFromAny(data["height"], r.height)
	origin := r.Origin()
	if o, ok := floatSliceFromAny(data["origin"]); ok && len(o) >= 2 {
		origin = [2]float64{o[0], o[1]}
	}
	scale := r.Scale()
	if s, ok := floatSliceFromAny(data["scale"]); ok && len(s) >= 2 {
		scale = [2]float64{s[0], s[1]}
	}
	skew := r.Skew()
	if sk, ok := floatSliceFromAny(data["skew"]); ok && len(sk) >= 2 {
		skew = [2]float64{sk[0], sk[1]}
	}
	drvName := r.driver.Name
	if d, ok := data["driver"].(string); ok && d != "" {
		drv, err := NewDriver(d)
		if err != nil {
			return nil, err
		}
		drvName = drv.Name
	}
	targetName := r.name + "_copy.MEM"
	if r.name != "" {
		ext := filepath.Ext(r.name)
		base := strings.TrimSuffix(r.name, ext)
		if ext == "" {
			targetName = base + "_copy." + drvName
		} else {
			targetName = base + "_copy" + ext
		}
	}
	if n, ok := data["name"].(string); ok && n != "" {
		targetName = n
	} else if drvName == "GTiff" {
		f, err := os.CreateTemp("", "gjango_warp_*.tif")
		if err == nil {
			targetName = f.Name()
			f.Close()
		}
	}
	datatype := intFromAny(data["datatype"], r.bands[0].datatype)

	targetBandCfgs := make([]map[string]any, len(r.bands))
	// Affine inverse of source geotransform
	sgt := r.geotransform
	det := sgt[1]*sgt[5] - sgt[2]*sgt[4]
	for bi, b := range r.bands {
		out := make([]float64, targetWidth*targetHeight)
		nodata := 0.0
		if b.hasNodata {
			nodata = b.nodata
		}
		for ty := 0; ty < targetHeight; ty++ {
			for tx := 0; tx < targetWidth; tx++ {
				// Center of target pixel
				gx := origin[0] + (float64(tx)+0.5)*scale[0] + (float64(ty)+0.5)*skew[0]
				gy := origin[1] + (float64(tx)+0.5)*skew[1] + (float64(ty)+0.5)*scale[1]
				// Map to source pixel coordinates
				dx := gx - sgt[0]
				dy := gy - sgt[3]
				if det == 0 {
					out[ty*targetWidth+tx] = nodata
					continue
				}
				sx := (sgt[5]*dx - sgt[2]*dy) / det
				sy := (-sgt[4]*dx + sgt[1]*dy) / det
				ix := int(math.Floor(sx))
				iy := int(math.Floor(sy))
				if ix < 0 || ix >= r.width || iy < 0 || iy >= r.height {
					out[ty*targetWidth+tx] = nodata
				} else {
					out[ty*targetWidth+tx] = b.data[iy*r.width+ix]
				}
			}
		}
		bm := map[string]any{
			"datatype": datatype,
			"data":     out,
		}
		if b.hasNodata {
			bm["nodata_value"] = b.nodata
		}
		targetBandCfgs[bi] = bm
	}

	cfg := map[string]any{
		"name":          targetName,
		"driver":        drvName,
		"width":         targetWidth,
		"height":        targetHeight,
		"origin":        []float64{origin[0], origin[1]},
		"scale":         []float64{scale[0], scale[1]},
		"skew":          []float64{skew[0], skew[1]},
		"datatype":      datatype,
		"bands":         targetBandCfgs,
		"papsz_options": data["papsz_options"],
	}
	if r.srs != nil {
		cfg["srs"] = r.srs
	}
	return rasterFromConfig(cfg, true)
}

// Transform reprojects this raster to a target spatial reference system.
func (r *GDALRaster) Transform(srsInput any, driver string, name string) (*GDALRaster, error) {
	if r.srs == nil {
		return nil, fmt.Errorf("%w: Cannot transform raster without SRS", ErrGDAL)
	}
	dstSRS, err := NewSpatialReference(srsInput)
	if err != nil {
		return nil, err
	}
	fwd, err := NewCoordTransform(r.srs, dstSRS)
	if err != nil {
		return nil, err
	}
	inv, err := NewCoordTransform(dstSRS, r.srs)
	if err != nil {
		return nil, err
	}

	// Sample 21x21 grid across source raster perimeter + interior to compute GDAL-style suggested output grid.
	sgt := r.geotransform
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	gridN := 20
	for iy := 0; iy <= gridN; iy++ {
		for ix := 0; ix <= gridN; ix++ {
			px := float64(r.width) * float64(ix) / float64(gridN)
			py := float64(r.height) * float64(iy) / float64(gridN)
			sx := sgt[0] + px*sgt[1] + py*sgt[2]
			sy := sgt[3] + px*sgt[4] + py*sgt[5]
			dx, dy, _, err := fwd.TransformPoint(sx, sy, 0)
			if err != nil || math.IsNaN(dx) || math.IsNaN(dy) {
				continue
			}
			if dx < minX {
				minX = dx
			}
			if dx > maxX {
				maxX = dx
			}
			if dy < minY {
				minY = dy
			}
			if dy > maxY {
				maxY = dy
			}
		}
	}
	if math.IsInf(minX, 1) {
		return nil, fmt.Errorf("%w: failed to project raster extent", ErrGDAL)
	}
	// GDAL GDALSuggestedWarpOutput2 diagonal scale calculation
	dX1, dY1, _, _ := fwd.TransformPoint(sgt[0], sgt[3], 0)
	dX2, dY2, _, _ := fwd.TransformPoint(sgt[0]+float64(r.width)*sgt[1], sgt[3]+float64(r.height)*sgt[5], 0)
	diagDist := math.Hypot(dX2-dX1, dY2-dY1)
	pixDiag := math.Hypot(float64(r.width), float64(r.height))
	pixSize := diagDist / pixDiag
	outW := int(math.Ceil((maxX - minX) / pixSize))
	outH := int(math.Ceil((maxY - minY) / pixSize))
	if outW < 1 {
		outW = 1
	}
	if outH < 1 {
		outH = 1
	}

	if driver == "" {
		driver = r.driver.Name
	}
	if name == "" {
		if driver == "GTiff" {
			f, err := os.CreateTemp("", "gjango_xform_*.tif")
			if err != nil {
				return nil, err
			}
			name = f.Name()
			f.Close()
		} else {
			name = r.name + "_transformed.MEM"
		}
	}

	det := sgt[1]*sgt[5] - sgt[2]*sgt[4]
	bandCfgs := make([]map[string]any, len(r.bands))
	for bi, b := range r.bands {
		out := make([]float64, outW*outH)
		nodata := 0.0
		if b.hasNodata {
			nodata = b.nodata
		}
		for ty := 0; ty < outH; ty++ {
			for tx := 0; tx < outW; tx++ {
				gx := minX + (float64(tx)+0.5)*pixSize
				gy := maxY - (float64(ty)+0.5)*pixSize
				sxGeo, syGeo, _, err := inv.TransformPoint(gx, gy, 0)
				if err != nil || math.IsNaN(sxGeo) || math.IsNaN(syGeo) || det == 0 {
					out[ty*outW+tx] = nodata
					continue
				}
				dx := sxGeo - sgt[0]
				dy := syGeo - sgt[3]
				px := (sgt[5]*dx - sgt[2]*dy) / det
				py := (-sgt[4]*dx + sgt[1]*dy) / det
				ix := int(math.Floor(px))
				iy := int(math.Floor(py))
				if ix < 0 || ix >= r.width || iy < 0 || iy >= r.height {
					out[ty*outW+tx] = nodata
				} else {
					out[ty*outW+tx] = b.data[iy*r.width+ix]
				}
			}
		}
		bm := map[string]any{
			"datatype": b.datatype,
			"data":     out,
		}
		if b.hasNodata {
			bm["nodata_value"] = b.nodata
		}
		bandCfgs[bi] = bm
	}

	return rasterFromConfig(map[string]any{
		"name":     name,
		"driver":   driver,
		"width":    outW,
		"height":   outH,
		"srs":      dstSRS,
		"origin":   []float64{minX, maxY},
		"scale":    []float64{pixSize, -pixSize},
		"skew":     []float64{0, 0},
		"datatype": r.bands[0].datatype,
		"bands":    bandCfgs,
	}, true)
}

// --- GDALBand methods ---

func (b *GDALBand) Datatype(asString ...bool) any {
	if len(asString) > 0 && asString[0] {
		if s, ok := gdalTypeNames[b.datatype]; ok {
			return s
		}
		return "Unknown"
	}
	return b.datatype
}
func (b *GDALBand) DatatypeCode() int   { return b.datatype }
func (b *GDALBand) Width() int          { return b.raster.width }
func (b *GDALBand) Height() int         { return b.raster.height }
func (b *GDALBand) Size() [2]int        { return [2]int{b.raster.width, b.raster.height} }
func (b *GDALBand) Description() string { return b.description }
func (b *GDALBand) ColorInterp(asIndex ...bool) any {
	if len(asIndex) > 0 && asIndex[0] {
		return b.colorInterp
	}
	if s, ok := colorInterpNames[b.colorInterp]; ok {
		return s
	}
	return "Undefined"
}
func (b *GDALBand) HasNodataValue() bool { return b.hasNodata }
func (b *GDALBand) NodataValue() (float64, bool) {
	return b.nodata, b.hasNodata
}
func (b *GDALBand) SetNodataValue(val *float64) error {
	if val == nil {
		b.hasNodata = false
		b.nodata = 0
	} else {
		b.hasNodata = true
		b.nodata = *val
	}
	b.hasStats = false
	return b.raster.flushIfWrite()
}
func (b *GDALBand) Metadata() map[string]map[string]string {
	out := map[string]map[string]string{}
	for dom, kv := range b.metadata {
		cp := map[string]string{}
		for k, v := range kv {
			cp[k] = v
		}
		out[dom] = cp
	}
	return out
}
func (b *GDALBand) SetMetadata(md map[string]map[string]string) error {
	for dom, kv := range md {
		if kv == nil {
			delete(b.metadata, dom)
			continue
		}
		if b.metadata[dom] == nil {
			b.metadata[dom] = map[string]string{}
		}
		for k, v := range kv {
			if v == "" {
				delete(b.metadata[dom], k)
			} else {
				b.metadata[dom][k] = v
			}
		}
	}
	return b.raster.flushIfWrite()
}

func (b *GDALBand) Data(opts ...BandDataOptions) ([]float64, error) {
	w, h := b.raster.width, b.raster.height
	offX, offY := 0, 0
	sizeW, sizeH := w, h
	shapeW, shapeH := 0, 0
	if len(opts) > 0 {
		o := opts[0]
		if len(o.Offset) >= 2 {
			offX, offY = o.Offset[0], o.Offset[1]
		}
		if len(o.Size) >= 2 {
			sizeW, sizeH = o.Size[0], o.Size[1]
		}
		if len(o.Shape) >= 2 {
			shapeW, shapeH = o.Shape[0], o.Shape[1]
		}
	}
	if shapeW == 0 {
		shapeW = sizeW
	}
	if shapeH == 0 {
		shapeH = sizeH
	}
	if offX < 0 || offY < 0 || offX+sizeW > w || offY+sizeH > h || sizeW <= 0 || sizeH <= 0 {
		return nil, fmt.Errorf("%w: offset/size out of raster bounds", ErrGDAL)
	}
	out := make([]float64, shapeW*shapeH)
	for sy := 0; sy < shapeH; sy++ {
		srcY := offY + (sy*sizeH)/shapeH
		for sx := 0; sx < shapeW; sx++ {
			srcX := offX + (sx*sizeW)/shapeW
			out[sy*shapeW+sx] = b.data[srcY*w+srcX]
		}
	}
	return out, nil
}

func (b *GDALBand) SetData(data any, opts ...BandDataOptions) error {
	var offset, size []int
	if len(opts) > 0 {
		offset = opts[0].Offset
		size = opts[0].Size
	}
	if err := b.setDataInternal(data, offset, size); err != nil {
		return err
	}
	b.hasStats = false
	return b.raster.flushIfWrite()
}

func (b *GDALBand) setDataInternal(data any, offset, size []int) error {
	w, h := b.raster.width, b.raster.height
	offX, offY := 0, 0
	sizeW, sizeH := w, h
	if len(offset) >= 2 {
		offX, offY = offset[0], offset[1]
	}
	if len(size) >= 2 {
		sizeW, sizeH = size[0], size[1]
	}
	if offX < 0 || offY < 0 || offX+sizeW > w || offY+sizeH > h {
		return fmt.Errorf("%w: offset/size out of bounds", ErrGDAL)
	}
	vals, ok := floatSliceFromAny(data)
	if !ok {
		return fmt.Errorf("%w: unsupported band data type %T", ErrGDAL, data)
	}
	for y := 0; y < sizeH; y++ {
		for x := 0; x < sizeW; x++ {
			idx := y*sizeW + x
			if idx < len(vals) {
				b.data[(offY+y)*w+(offX+x)] = castToBandType(vals[idx], b.datatype)
			}
		}
	}
	return nil
}

func (b *GDALBand) Statistics(refresh bool, approximate bool) (min, max, mean, std float64, err error) {
	if b.hasStats && !refresh {
		return b.minVal, b.maxVal, b.meanVal, b.stdVal, nil
	}
	var sum, sumSq float64
	count := 0
	minV := math.Inf(1)
	maxV := math.Inf(-1)
	for _, v := range b.data {
		if math.IsNaN(v) || (b.hasNodata && v == b.nodata) {
			continue
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		sum += v
		sumSq += v * v
		count++
	}
	if count == 0 {
		b.hasStats = false
		return 0, 0, 0, 0, nil
	}
	meanV := sum / float64(count)
	varV := sumSq/float64(count) - meanV*meanV
	if varV < 0 {
		varV = 0
	}
	stdV := math.Sqrt(varV)
	b.hasStats = true
	b.minVal, b.maxVal, b.meanVal, b.stdVal = minV, maxV, meanV, stdV
	if b.raster.name != "" && !b.raster.isVSI && !strings.HasPrefix(b.raster.name, "/vsizip/") && b.raster.driver.Name != "MEM" {
		b.raster.saveAuxXML()
	}
	return minV, maxV, meanV, stdV, nil
}

func (b *GDALBand) Min() *float64 {
	mn, _, _, _, _ := b.Statistics(false, false)
	if !b.hasStats {
		return nil
	}
	return &mn
}
func (b *GDALBand) Max() *float64 {
	_, mx, _, _, _ := b.Statistics(false, false)
	if !b.hasStats {
		return nil
	}
	return &mx
}
func (b *GDALBand) Mean() *float64 {
	_, _, mean, _, _ := b.Statistics(false, false)
	if !b.hasStats {
		return nil
	}
	return &mean
}
func (b *GDALBand) Std() *float64 {
	_, _, _, std, _ := b.Statistics(false, false)
	if !b.hasStats {
		return nil
	}
	return &std
}

func castToBandType(v float64, dt int) float64 {
	switch dt {
	case GDTByte:
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return float64(uint8(v))
	case GDTInt8:
		return float64(int8(v))
	case GDTUInt16:
		return float64(uint16(v))
	case GDTInt16:
		return float64(int16(v))
	case GDTUInt32:
		return float64(uint32(v))
	case GDTInt32:
		return float64(int32(v))
	case GDTFloat32:
		return float64(float32(v))
	default:
		return v
	}
}

func bytesPerSample(dt int) int {
	switch dt {
	case GDTByte, GDTInt8:
		return 1
	case GDTUInt16, GDTInt16:
		return 2
	case GDTUInt32, GDTInt32, GDTFloat32:
		return 4
	case GDTFloat64:
		return 8
	default:
		return 1
	}
}

func decodeSample(buf []byte, bo binary.ByteOrder, dt int) float64 {
	switch dt {
	case GDTByte:
		return float64(buf[0])
	case GDTInt8:
		return float64(int8(buf[0]))
	case GDTUInt16:
		return float64(bo.Uint16(buf))
	case GDTInt16:
		return float64(int16(bo.Uint16(buf)))
	case GDTUInt32:
		return float64(bo.Uint32(buf))
	case GDTInt32:
		return float64(int32(bo.Uint32(buf)))
	case GDTFloat32:
		return float64(math.Float32frombits(bo.Uint32(buf)))
	case GDTFloat64:
		return math.Float64frombits(bo.Uint64(buf))
	default:
		return float64(buf[0])
	}
}

func encodeSample(buf []byte, bo binary.ByteOrder, dt int, v float64) {
	switch dt {
	case GDTByte:
		buf[0] = uint8(v)
	case GDTInt8:
		buf[0] = byte(int8(v))
	case GDTUInt16:
		bo.PutUint16(buf, uint16(v))
	case GDTInt16:
		bo.PutUint16(buf, uint16(int16(v)))
	case GDTUInt32:
		bo.PutUint32(buf, uint32(v))
	case GDTInt32:
		bo.PutUint32(buf, uint32(int32(v)))
	case GDTFloat32:
		bo.PutUint32(buf, math.Float32bits(float32(v)))
	case GDTFloat64:
		bo.PutUint64(buf, math.Float64bits(v))
	default:
		buf[0] = uint8(v)
	}
}

// --- Pure-Go GeoTIFF Reader / Writer ---

func parseGeoTIFF(raw []byte, name string) (*GDALRaster, error) {
	if len(raw) < 8 {
		return nil, fmt.Errorf("%w: truncated TIFF", ErrGDAL)
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if raw[0] == 'M' && raw[1] == 'M' {
		bo = binary.BigEndian
	}
	ifdOffset := int(bo.Uint32(raw[4:8]))
	if ifdOffset+2 > len(raw) {
		return nil, fmt.Errorf("%w: invalid IFD offset", ErrGDAL)
	}
	numEntries := int(bo.Uint16(raw[ifdOffset : ifdOffset+2]))

	type tiffTag struct {
		tag     uint16
		typ     uint16
		count   uint32
		valOff  uint32
		rawData []byte
	}
	tags := map[uint16]tiffTag{}
	typeSizes := map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8}

	readInts := func(t tiffTag) []int {
		out := make([]int, t.count)
		for i := 0; i < int(t.count); i++ {
			switch t.typ {
			case 1, 6, 7:
				out[i] = int(t.rawData[i])
			case 3:
				out[i] = int(bo.Uint16(t.rawData[i*2:]))
			case 8:
				out[i] = int(int16(bo.Uint16(t.rawData[i*2:])))
			case 4:
				out[i] = int(bo.Uint32(t.rawData[i*4:]))
			case 9:
				out[i] = int(int32(bo.Uint32(t.rawData[i*4:])))
			}
		}
		return out
	}
	readDoubles := func(t tiffTag) []float64 {
		out := make([]float64, t.count)
		for i := 0; i < int(t.count); i++ {
			if t.typ == 12 && (i+1)*8 <= len(t.rawData) {
				out[i] = math.Float64frombits(bo.Uint64(t.rawData[i*8:]))
			}
		}
		return out
	}

	pos := ifdOffset + 2
	for i := 0; i < numEntries && pos+12 <= len(raw); i++ {
		tag := bo.Uint16(raw[pos:])
		typ := bo.Uint16(raw[pos+2:])
		count := bo.Uint32(raw[pos+4:])
		valOff := bo.Uint32(raw[pos+8:])
		sz := typeSizes[typ]
		if sz == 0 {
			sz = 1
		}
		total := int(count) * sz
		var data []byte
		if total <= 4 {
			data = raw[pos+8 : pos+12]
		} else if int(valOff)+total <= len(raw) {
			data = raw[int(valOff) : int(valOff)+total]
		}
		tags[tag] = tiffTag{tag: tag, typ: typ, count: count, valOff: valOff, rawData: data}
		pos += 12
	}

	width := 0
	if t, ok := tags[256]; ok {
		width = readInts(t)[0]
	}
	height := 0
	if t, ok := tags[257]; ok {
		height = readInts(t)[0]
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("%w: invalid TIFF dimensions", ErrGDAL)
	}

	bps := []int{8}
	if t, ok := tags[258]; ok {
		bps = readInts(t)
	}
	compression := 1
	if t, ok := tags[259]; ok {
		compression = readInts(t)[0]
	}
	spp := 1
	if t, ok := tags[277]; ok {
		spp = readInts(t)[0]
	}
	sampleFmt := 1
	if t, ok := tags[339]; ok {
		sampleFmt = readInts(t)[0]
	}
	planarCfg := 1
	if t, ok := tags[284]; ok {
		planarCfg = readInts(t)[0]
	}
	rowsPerStrip := height
	if t, ok := tags[278]; ok {
		rowsPerStrip = readInts(t)[0]
	}

	datatype := GDTByte
	switch {
	case bps[0] == 8 && sampleFmt == 2:
		datatype = GDTByte // with SIGNEDBYTE metadata for GDAL<3.7 or Int8
		if GDALVersion[0] > 3 || (GDALVersion[0] == 3 && GDALVersion[1] >= 7) {
			datatype = GDTInt8
		}
	case bps[0] == 8:
		datatype = GDTByte
	case bps[0] == 16 && sampleFmt == 2:
		datatype = GDTInt16
	case bps[0] == 16:
		datatype = GDTUInt16
	case bps[0] == 32 && sampleFmt == 3:
		datatype = GDTFloat32
	case bps[0] == 32 && sampleFmt == 2:
		datatype = GDTInt32
	case bps[0] == 32:
		datatype = GDTUInt32
	case bps[0] == 64 && sampleFmt == 3:
		datatype = GDTFloat64
	}

	gt := [6]float64{0, 1, 0, 0, 0, -1}
	if t, ok := tags[34264]; ok {
		m := readDoubles(t)
		if len(m) >= 12 {
			gt = [6]float64{m[3], m[0], m[1], m[7], m[4], m[5]}
		}
	} else {
		if t, ok := tags[33550]; ok {
			sc := readDoubles(t)
			if len(sc) >= 2 {
				gt[1] = sc[0]
				gt[5] = -sc[1]
			}
		}
		if t, ok := tags[33922]; ok {
			tp := readDoubles(t)
			if len(tp) >= 6 {
				gt[0] = tp[3] - tp[0]*gt[1]
				gt[3] = tp[4] - tp[1]*gt[5]
			}
		}
	}

	var srs *SpatialReference
	if t, ok := tags[34735]; ok {
		gk := readInts(t)
		if len(gk) >= 4 {
			numKeys := gk[3]
			for k := 0; k < numKeys && (4+(k+1)*4) <= len(gk); k++ {
				keyID := gk[4+k*4]
				loc := gk[4+k*4+1]
				val := gk[4+k*4+3]
				if (keyID == 3072 || keyID == 2048) && loc == 0 && val > 0 && val != 32767 {
					if s, err := NewSpatialReference(val); err == nil {
						srs = s
						break
					}
				}
			}
		}
	}

	hasNodata := false
	nodata := 0.0
	if t, ok := tags[42113]; ok && len(t.rawData) > 0 {
		s := strings.TrimRight(string(t.rawData), "\x00 \t\r\n")
		if fv, err := strconv.ParseFloat(s, 64); err == nil {
			hasNodata = true
			nodata = fv
		}
	}

	r := &GDALRaster{
		name:         name,
		driver:       &Driver{Name: "GTiff"},
		width:        width,
		height:       height,
		geotransform: gt,
		srs:          srs,
		metadata:     map[string]map[string]string{},
		papszOptions: map[string]string{},
		blockSize:    [2]int{width, rowsPerStrip},
	}

	if compression == 32773 {
		r.metadata["IMAGE_STRUCTURE"] = map[string]string{"COMPRESSION": "PACKBITS"}
	} else if compression == 8 || compression == 32946 {
		r.metadata["IMAGE_STRUCTURE"] = map[string]string{"COMPRESSION": "DEFLATE"}
	} else if compression == 5 {
		r.metadata["IMAGE_STRUCTURE"] = map[string]string{"COMPRESSION": "LZW"}
	}

	// Metadata XML tag 42112
	if t, ok := tags[42112]; ok && len(t.rawData) > 0 {
		parseGDALMetadataXML(strings.TrimRight(string(t.rawData), "\x00"), r)
	}

	for b := 0; b < spp; b++ {
		band := &GDALBand{
			raster:      r,
			number:      b + 1,
			datatype:    datatype,
			colorInterp: 1,
			hasNodata:   hasNodata,
			nodata:      nodata,
			data:        make([]float64, width*height),
			metadata:    map[string]map[string]string{},
		}
		if sampleFmt == 2 && bps[0] == 8 {
			band.metadata["IMAGE_STRUCTURE"] = map[string]string{"PIXELTYPE": "SIGNEDBYTE"}
		}
		r.bands = append(r.bands, band)
	}

	// Read strips or tiles
	bSize := bytesPerSample(datatype)
	if tileWTag, ok := tags[322]; ok {
		tw := readInts(tileWTag)[0]
		th := readInts(tags[323])[0]
		r.blockSize = [2]int{tw, th}
		offsets := readInts(tags[324])
		counts := readInts(tags[325])
		tilesAcross := (width + tw - 1) / tw
		for ti, off := range offsets {
			if ti >= len(counts) || off+counts[ti] > len(raw) {
				continue
			}
			chunk, err := decompressTIFFChunk(raw[off:off+counts[ti]], compression, tw*th*spp*bSize)
			if err != nil {
				return nil, err
			}
			tx := (ti % tilesAcross) * tw
			ty := (ti / tilesAcross) * th
			for ly := 0; ly < th && ty+ly < height; ly++ {
				for lx := 0; lx < tw && tx+lx < width; lx++ {
					for b := 0; b < spp; b++ {
						idx := ((ly*tw + lx)*spp + b) * bSize
						if idx+bSize <= len(chunk) {
							r.bands[b].data[(ty+ly)*width+(tx+lx)] = decodeSample(chunk[idx:], bo, datatype)
						}
					}
				}
			}
		}
	} else if offTag, ok := tags[273]; ok {
		offsets := readInts(offTag)
		counts := readInts(tags[279])
		if rowsPerStrip <= 0 || rowsPerStrip > height {
			rowsPerStrip = height
		}
		stripsPerBand := (height + rowsPerStrip - 1) / rowsPerStrip
		for si, off := range offsets {
			if si >= len(counts) || off+counts[si] > len(raw) {
				continue
			}
			bandIdx := 0
			stripRowIdx := si
			if planarCfg == 2 && stripsPerBand > 0 {
				bandIdx = si / stripsPerBand
				stripRowIdx = si % stripsPerBand
			}
			startRow := stripRowIdx * rowsPerStrip
			nRows := rowsPerStrip
			if startRow+nRows > height {
				nRows = height - startRow
			}
			expectedLen := width * nRows * bSize
			if planarCfg == 1 {
				expectedLen *= spp
			}
			chunk, err := decompressTIFFChunk(raw[off:off+counts[si]], compression, expectedLen)
			if err != nil {
				return nil, err
			}
			for ly := 0; ly < nRows; ly++ {
				for lx := 0; lx < width; lx++ {
					if planarCfg == 2 {
						idx := (ly*width + lx) * bSize
						if idx+bSize <= len(chunk) && bandIdx < spp {
							r.bands[bandIdx].data[(startRow+ly)*width+lx] = decodeSample(chunk[idx:], bo, datatype)
						}
					} else {
						for b := 0; b < spp; b++ {
							idx := ((ly*width + lx)*spp + b) * bSize
							if idx+bSize <= len(chunk) {
								r.bands[b].data[(startRow+ly)*width+lx] = decodeSample(chunk[idx:], bo, datatype)
							}
						}
					}
				}
			}
		}
	}

	return r, nil
}

func (r *GDALRaster) encodeGeoTIFF() ([]byte, error) {
	bo := binary.LittleEndian
	w, h := r.width, r.height
	spp := len(r.bands)
	if spp == 0 {
		spp = 1
	}
	dt := r.bands[0].datatype
	bSize := bytesPerSample(dt)
	bits := bSize * 8
	sampleFmt := uint16(1)
	switch dt {
	case GDTInt8, GDTInt16, GDTInt32:
		sampleFmt = 2
	case GDTFloat32, GDTFloat64:
		sampleFmt = 3
	}
	if b0md := r.bands[0].metadata["IMAGE_STRUCTURE"]; b0md != nil && b0md["PIXELTYPE"] == "SIGNEDBYTE" {
		sampleFmt = 2
	}

	comp := uint16(1)
	if c := strings.ToUpper(r.papszOptions["COMPRESS"]); c == "PACKBITS" || (r.metadata["IMAGE_STRUCTURE"] != nil && r.metadata["IMAGE_STRUCTURE"]["COMPRESSION"] == "PACKBITS") {
		comp = 32773
	} else if c == "DEFLATE" || (r.metadata["IMAGE_STRUCTURE"] != nil && r.metadata["IMAGE_STRUCTURE"]["COMPRESSION"] == "DEFLATE") {
		comp = 8
	}

	rowsPerStrip := r.blockSize[1]
	if rowsPerStrip <= 0 || rowsPerStrip > h {
		rowsPerStrip = h
	}

	var strips [][]byte
	for startY := 0; startY < h; startY += rowsPerStrip {
		endY := startY + rowsPerStrip
		if endY > h {
			endY = h
		}
		rawStrip := make([]byte, w*(endY-startY)*spp*bSize)
		for y := startY; y < endY; y++ {
			for x := 0; x < w; x++ {
				for b := 0; b < spp; b++ {
					off := (((y-startY)*w+x)*spp + b) * bSize
					encodeSample(rawStrip[off:], bo, dt, r.bands[b].data[y*w+x])
				}
			}
		}
		strips = append(strips, compressTIFFChunk(rawStrip, int(comp)))
	}

	var buf bytes.Buffer
	buf.Write([]byte{'I', 'I', 42, 0})
	binary.Write(&buf, bo, uint32(8))

	type ifdEntry struct {
		tag   uint16
		typ   uint16
		count uint32
		data  []byte
	}
	var entries []ifdEntry
	u16 := func(v uint16) []byte { b := make([]byte, 2); bo.PutUint16(b, v); return b }
	u32 := func(v uint32) []byte { b := make([]byte, 4); bo.PutUint32(b, v); return b }
	f64s := func(vals ...float64) []byte {
		b := make([]byte, 8*len(vals))
		for i, v := range vals {
			bo.PutUint64(b[i*8:], math.Float64bits(v))
		}
		return b
	}

	entries = append(entries, ifdEntry{256, 4, 1, u32(uint32(w))})
	entries = append(entries, ifdEntry{257, 4, 1, u32(uint32(h))})
	if spp == 1 {
		entries = append(entries, ifdEntry{258, 3, 1, u16(uint16(bits))})
	} else {
		b := make([]byte, 2*spp)
		for i := 0; i < spp; i++ {
			bo.PutUint16(b[i*2:], uint16(bits))
		}
		entries = append(entries, ifdEntry{258, 3, uint32(spp), b})
	}
	entries = append(entries, ifdEntry{259, 3, 1, u16(comp)})
	entries = append(entries, ifdEntry{262, 3, 1, u16(1)})
	// 273 StripOffsets placeholder
	stripOffsetsIdx := len(entries)
	entries = append(entries, ifdEntry{273, 4, uint32(len(strips)), make([]byte, 4*len(strips))})
	entries = append(entries, ifdEntry{277, 3, 1, u16(uint16(spp))})
	entries = append(entries, ifdEntry{278, 4, 1, u32(uint32(rowsPerStrip))})
	sbc := make([]byte, 4*len(strips))
	for i, s := range strips {
		bo.PutUint32(sbc[i*4:], uint32(len(s)))
	}
	entries = append(entries, ifdEntry{279, 4, uint32(len(strips)), sbc})
	entries = append(entries, ifdEntry{284, 3, 1, u16(1)})
	if spp == 1 {
		entries = append(entries, ifdEntry{339, 3, 1, u16(sampleFmt)})
	} else {
		b := make([]byte, 2*spp)
		for i := 0; i < spp; i++ {
			bo.PutUint16(b[i*2:], sampleFmt)
		}
		entries = append(entries, ifdEntry{339, 3, uint32(spp), b})
	}

	gt := r.geotransform
	entries = append(entries, ifdEntry{33550, 12, 3, f64s(math.Abs(gt[1]), math.Abs(gt[5]), 0)})
	entries = append(entries, ifdEntry{33922, 12, 6, f64s(0, 0, 0, gt[0], gt[3], 0)})
	if rSRID := r.SRID(); r.srs != nil && rSRID != 0 {
		srid := uint16(rSRID)
		modelType := uint16(1)
		keyID := uint16(3072)
		if r.srs.Geographic() {
			modelType = 2
			keyID = 2048
		}
		gkd := make([]byte, 12*2)
		bo.PutUint16(gkd[0:], 1)
		bo.PutUint16(gkd[2:], 1)
		bo.PutUint16(gkd[4:], 0)
		bo.PutUint16(gkd[6:], 2)
		bo.PutUint16(gkd[8:], 1024)
		bo.PutUint16(gkd[10:], 0)
		bo.PutUint16(gkd[12:], 1)
		bo.PutUint16(gkd[14:], modelType)
		bo.PutUint16(gkd[16:], keyID)
		bo.PutUint16(gkd[18:], 0)
		bo.PutUint16(gkd[20:], 1)
		bo.PutUint16(gkd[22:], srid)
		entries = append(entries, ifdEntry{34735, 3, 12, gkd})
	}
	if xmlStr := encodeGDALMetadataXML(r); xmlStr != "" {
		entries = append(entries, ifdEntry{42112, 2, uint32(len(xmlStr) + 1), append([]byte(xmlStr), 0)})
	}
	if r.bands[0].hasNodata {
		nd := strconv.FormatFloat(r.bands[0].nodata, 'g', -1, 64) + "\x00"
		entries = append(entries, ifdEntry{42113, 2, uint32(len(nd)), []byte(nd)})
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].tag < entries[j].tag })
	for i, e := range entries {
		if e.tag == 273 {
			stripOffsetsIdx = i
		}
	}

	ifdStart := 8
	ifdSize := 2 + len(entries)*12 + 4
	dataStart := ifdStart + ifdSize
	stripDataOff := dataStart
	for _, e := range entries {
		if len(e.data) > 4 {
			stripDataOff += len(e.data)
		}
	}
	curStripOff := stripDataOff
	soBytes := make([]byte, 4*len(strips))
	for i, s := range strips {
		bo.PutUint32(soBytes[i*4:], uint32(curStripOff))
		curStripOff += len(s)
	}
	entries[stripOffsetsIdx].data = soBytes

	// Write IFD
	binary.Write(&buf, bo, uint16(len(entries)))
	curExtraOff := dataStart
	var extraBuf bytes.Buffer
	for _, e := range entries {
		binary.Write(&buf, bo, e.tag)
		binary.Write(&buf, bo, e.typ)
		binary.Write(&buf, bo, e.count)
		if len(e.data) <= 4 {
			var padded [4]byte
			copy(padded[:], e.data)
			buf.Write(padded[:])
		} else {
			binary.Write(&buf, bo, uint32(curExtraOff))
			extraBuf.Write(e.data)
			curExtraOff += len(e.data)
		}
	}
	binary.Write(&buf, bo, uint32(0)) // next IFD
	buf.Write(extraBuf.Bytes())
	for _, s := range strips {
		buf.Write(s)
	}
	return buf.Bytes(), nil
}

func compressTIFFChunk(raw []byte, comp int) []byte {
	switch comp {
	case 32773:
		return packBitsEncode(raw)
	case 8, 32946:
		var b bytes.Buffer
		w := zlib.NewWriter(&b)
		w.Write(raw)
		w.Close()
		return b.Bytes()
	default:
		return raw
	}
}

func decompressTIFFChunk(data []byte, comp int, expectedLen int) ([]byte, error) {
	switch comp {
	case 1:
		return data, nil
	case 32773:
		return packBitsDecode(data, expectedLen), nil
	case 8, 32946:
		r, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	default:
		return data, nil
	}
}

func packBitsEncode(src []byte) []byte {
	var out bytes.Buffer
	i := 0
	for i < len(src) {
		run := 1
		for i+run < len(src) && run < 128 && src[i+run] == src[i] {
			run++
		}
		if run >= 3 || (run == 2 && i+2 == len(src)) {
			out.WriteByte(byte(257 - run))
			out.WriteByte(src[i])
			i += run
			continue
		}
		litStart := i
		litLen := 0
		for i < len(src) && litLen < 128 {
			if i+2 < len(src) && src[i] == src[i+1] && src[i] == src[i+2] {
				break
			}
			i++
			litLen++
		}
		out.WriteByte(byte(litLen - 1))
		out.Write(src[litStart : litStart+litLen])
	}
	return out.Bytes()
}

func packBitsDecode(src []byte, expectedLen int) []byte {
	out := make([]byte, 0, expectedLen)
	i := 0
	for i < len(src) && len(out) < expectedLen {
		n := int(int8(src[i]))
		i++
		if n >= 0 {
			cnt := n + 1
			for k := 0; k < cnt && i < len(src); k++ {
				out = append(out, src[i])
				i++
			}
		} else if n != -128 && i < len(src) {
			cnt := 1 - n
			b := src[i]
			i++
			for k := 0; k < cnt; k++ {
				out = append(out, b)
			}
		}
	}
	return out
}

type gdalMetadataXML struct {
	Items []struct {
		Name   string `xml:"name,attr"`
		Domain string `xml:"domain,attr"`
		Value  string `xml:",chardata"`
	} `xml:"Item"`
}

func parseGDALMetadataXML(s string, r *GDALRaster) {
	var parsed gdalMetadataXML
	if err := xml.Unmarshal([]byte(s), &parsed); err != nil {
		return
	}
	for _, it := range parsed.Items {
		if r.metadata[it.Domain] == nil {
			r.metadata[it.Domain] = map[string]string{}
		}
		r.metadata[it.Domain][it.Name] = it.Value
	}
}

func encodeGDALMetadataXML(r *GDALRaster) string {
	var items []string
	for dom, kv := range r.metadata {
		if dom == "IMAGE_STRUCTURE" {
			continue
		}
		for k, v := range kv {
			if dom == "" {
				items = append(items, fmt.Sprintf(`  <Item name="%s">%s</Item>`, html.EscapeString(k), html.EscapeString(v)))
			} else {
				items = append(items, fmt.Sprintf(`  <Item name="%s" domain="%s">%s</Item>`, html.EscapeString(k), html.EscapeString(dom), html.EscapeString(v)))
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	return "<GDALMetadata>\n" + strings.Join(items, "\n") + "\n</GDALMetadata>"
}

// AuxXMLPath returns the PAM statistics sidecar path for a raster file.
func (r *GDALRaster) AuxXMLPath() string {
	if r.name == "" {
		return ""
	}
	return r.name + ".aux.xml"
}

func (r *GDALRaster) saveAuxXML() {
	p := r.AuxXMLPath()
	if p == "" {
		return
	}
	var sb strings.Builder
	sb.WriteString("<PAMDataset>\n")
	for _, b := range r.bands {
		if !b.hasStats {
			continue
		}
		fmt.Fprintf(&sb, "  <PAMRasterBand band=\"%d\">\n    <Metadata>\n", b.number)
		fmt.Fprintf(&sb, "      <MDI key=\"STATISTICS_MAXIMUM\">%.15g</MDI>\n", b.maxVal)
		fmt.Fprintf(&sb, "      <MDI key=\"STATISTICS_MEAN\">%.15g</MDI>\n", b.meanVal)
		fmt.Fprintf(&sb, "      <MDI key=\"STATISTICS_MINIMUM\">%.15g</MDI>\n", b.minVal)
		fmt.Fprintf(&sb, "      <MDI key=\"STATISTICS_STDDEV\">%.15g</MDI>\n", b.stdVal)
		sb.WriteString("    </Metadata>\n  </PAMRasterBand>\n")
	}
	sb.WriteString("</PAMDataset>\n")
	_ = os.WriteFile(p, []byte(sb.String()), 0644)
}

func (r *GDALRaster) loadAuxXML() {
	p := r.AuxXMLPath()
	if p == "" {
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return
	}
	type mdi struct {
		Key string `xml:"key,attr"`
		Val string `xml:",chardata"`
	}
	type pam struct {
		Bands []struct {
			Band int   `xml:"band,attr"`
			MDIs []mdi `xml:"Metadata>MDI"`
		} `xml:"PAMRasterBand"`
	}
	var doc pam
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return
	}
	for _, pb := range doc.Bands {
		if pb.Band < 1 || pb.Band > len(r.bands) {
			continue
		}
		b := r.bands[pb.Band-1]
		var got int
		for _, m := range pb.MDIs {
			v, err := strconv.ParseFloat(m.Val, 64)
			if err != nil {
				continue
			}
			switch m.Key {
			case "STATISTICS_MINIMUM":
				b.minVal = v
				got++
			case "STATISTICS_MAXIMUM":
				b.maxVal = v
				got++
			case "STATISTICS_MEAN":
				b.meanVal = v
				got++
			case "STATISTICS_STDDEV":
				b.stdVal = v
				got++
			}
		}
		if got == 4 {
			b.hasStats = true
		}
	}
}

// --- PostGIS WKB Raster Codec ---

// ToWKBRaster encodes the raster into PostGIS WKB Raster binary format.
func (r *GDALRaster) ToWKBRaster() []byte {
	var buf bytes.Buffer
	bo := binary.LittleEndian
	buf.WriteByte(1) // little endian
	binary.Write(&buf, bo, uint16(0))
	binary.Write(&buf, bo, uint16(len(r.bands)))
	for _, f := range []float64{r.geotransform[1], r.geotransform[5], r.geotransform[0], r.geotransform[3], r.geotransform[2], r.geotransform[4]} {
		binary.Write(&buf, bo, f)
	}
	binary.Write(&buf, bo, int32(r.SRID()))
	binary.Write(&buf, bo, uint16(r.width))
	binary.Write(&buf, bo, uint16(r.height))

	for _, b := range r.bands {
		pt := gdalDTToWKBPixType(b.datatype)
		flags := pt & 0x0F
		if b.hasNodata {
			flags |= 0x40
		}
		buf.WriteByte(flags)
		bSize := bytesPerSample(b.datatype)
		nodataBuf := make([]byte, bSize)
		if b.hasNodata {
			encodeSample(nodataBuf, bo, b.datatype, b.nodata)
		}
		buf.Write(nodataBuf)
		pixBuf := make([]byte, len(b.data)*bSize)
		for i, v := range b.data {
			encodeSample(pixBuf[i*bSize:], bo, b.datatype, v)
		}
		buf.Write(pixBuf)
	}
	return buf.Bytes()
}

// HexWKB returns hex-encoded PostGIS WKB Raster.
func (r *GDALRaster) HexWKB() string {
	return strings.ToUpper(hex.EncodeToString(r.ToWKBRaster()))
}

func gdalDTToWKBPixType(dt int) uint8 {
	switch dt {
	case GDTByte:
		return 4 // PT_8BUI
	case GDTInt8:
		return 3 // PT_8BSI
	case GDTUInt16:
		return 6 // PT_16BUI
	case GDTInt16:
		return 5 // PT_16BSI
	case GDTUInt32:
		return 8 // PT_32BUI
	case GDTInt32:
		return 7 // PT_32BSI
	case GDTFloat32:
		return 10 // PT_32BF
	case GDTFloat64:
		return 11 // PT_64BF
	default:
		return 4
	}
}

func wkbPixTypeToGDALDT(pt uint8) int {
	switch pt {
	case 3:
		return GDTInt8
	case 4:
		return GDTByte
	case 5:
		return GDTInt16
	case 6:
		return GDTUInt16
	case 7:
		return GDTInt32
	case 8:
		return GDTUInt32
	case 10:
		return GDTFloat32
	case 11:
		return GDTFloat64
	default:
		return GDTByte
	}
}

func parseWKBRaster(raw []byte) (*GDALRaster, error) {
	if len(raw) < 61 {
		return nil, fmt.Errorf("%w: truncated WKB raster", ErrGDAL)
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if raw[0] == 0 {
		bo = binary.BigEndian
	}
	nBands := int(bo.Uint16(raw[3:5]))
	rdF := func(off int) float64 { return math.Float64frombits(bo.Uint64(raw[off : off+8])) }
	scaleX := rdF(5)
	scaleY := rdF(13)
	ipX := rdF(21)
	ipY := rdF(29)
	skewX := rdF(37)
	skewY := rdF(45)
	srid := int(int32(bo.Uint32(raw[53:57])))
	w := int(bo.Uint16(raw[57:59]))
	h := int(bo.Uint16(raw[59:61]))

	var srs *SpatialReference
	if srid > 0 {
		srs, _ = NewSpatialReference(srid)
	}
	r := &GDALRaster{
		name:         "/vsimem/wkb.tif",
		driver:       &Driver{Name: "MEM"},
		width:        w,
		height:       h,
		geotransform: [6]float64{ipX, scaleX, skewX, ipY, skewY, scaleY},
		srs:          srs,
		metadata:     map[string]map[string]string{},
		papszOptions: map[string]string{},
		blockSize:    [2]int{w, h},
	}
	pos := 61
	for b := 0; b < nBands && pos < len(raw); b++ {
		flags := raw[pos]
		pos++
		dt := wkbPixTypeToGDALDT(flags & 0x0F)
		hasND := (flags & 0x40) != 0
		bSize := bytesPerSample(dt)
		if pos+bSize > len(raw) {
			break
		}
		nd := decodeSample(raw[pos:], bo, dt)
		pos += bSize
		nPix := w * h
		data := make([]float64, nPix)
		if (flags&0x80) == 0 && pos+nPix*bSize <= len(raw) {
			for i := 0; i < nPix; i++ {
				data[i] = decodeSample(raw[pos+i*bSize:], bo, dt)
			}
			pos += nPix * bSize
		}
		r.bands = append(r.bands, &GDALBand{
			raster:      r,
			number:      b + 1,
			datatype:    dt,
			colorInterp: 1,
			hasNodata:   hasND,
			nodata:      nd,
			data:        data,
			metadata:    map[string]map[string]string{},
		})
	}
	return r, nil
}

// ToJSON serializes the raster into a JSON payload compatible with GDALRaster(json).
func (r *GDALRaster) ToJSON() string {
	bands := make([]map[string]any, len(r.bands))
	for i, b := range r.bands {
		cp := make([]float64, len(b.data))
		copy(cp, b.data)
		bm := map[string]any{
			"datatype": b.datatype,
			"data":     cp,
		}
		if b.hasNodata {
			bm["nodata_value"] = b.nodata
		}
		bands[i] = bm
	}
	payload := map[string]any{
		"width":  r.width,
		"height": r.height,
		"origin": []float64{r.geotransform[0], r.geotransform[3]},
		"scale":  []float64{r.geotransform[1], r.geotransform[5]},
		"skew":   []float64{r.geotransform[2], r.geotransform[4]},
		"bands":  bands,
	}
	if r.SRID() != 0 {
		payload["srid"] = r.SRID()
	}
	b, _ := json.Marshal(payload)
	return string(b)
}

// --- small conversion helpers ---

func intFromAny(v any, def int) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		if n, err := strconv.Atoi(x); err == nil {
			return n
		}
	}
	return def
}

func floatFromAny(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint8:
		return float64(x), true
	}
	return 0, false
}

func floatSliceFromAny(v any) ([]float64, bool) {
	switch x := v.(type) {
	case []float64:
		return x, true
	case []int:
		out := make([]float64, len(x))
		for i, n := range x {
			out[i] = float64(n)
		}
		return out, true
	case []uint8:
		out := make([]float64, len(x))
		for i, n := range x {
			out[i] = float64(n)
		}
		return out, true
	case [2]float64:
		return []float64{x[0], x[1]}, true
	case []any:
		out := make([]float64, 0, len(x))
		for _, item := range x {
			if f, ok := floatFromAny(item); ok {
				out = append(out, f)
			}
		}
		return out, true
	case string:
		raw, err := base64.StdEncoding.DecodeString(x)
		if err == nil {
			out := make([]float64, len(raw))
			for i, b := range raw {
				out[i] = float64(b)
			}
			return out, true
		}
	}
	return nil, false
}

func intSliceFromAny(v any) ([]int, bool) {
	switch x := v.(type) {
	case []int:
		return x, true
	case [2]int:
		return []int{x[0], x[1]}, true
	case []any:
		out := make([]int, 0, len(x))
		for _, item := range x {
			out = append(out, intFromAny(item, 0))
		}
		return out, true
	}
	return nil, false
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
