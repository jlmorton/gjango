package gis

import (
	"fmt"
	"math"
)

// Coord represents a 2D, 3D (Z/M), or 4D (ZM) coordinate.
type Coord struct {
	X    float64
	Y    float64
	Z    float64
	M    float64
	HasZ bool
	HasM bool
}

// Tuple returns []float64{X, Y} or []float64{X, Y, Z}.
func (c Coord) Tuple() []float64 {
	if c.HasZ {
		return []float64{c.X, c.Y, c.Z}
	}
	return []float64{c.X, c.Y}
}

// Equal reports whether c and o have identical coordinates.
func (c Coord) Equal(o Coord) bool {
	if c.HasZ != o.HasZ || c.HasM != o.HasM {
		return false
	}
	if c.X != o.X || c.Y != o.Y {
		return false
	}
	if c.HasZ && c.Z != o.Z {
		return false
	}
	if c.HasM && c.M != o.M {
		return false
	}
	return true
}

// EqualIdentical reports whether c and o have identical coordinates, treating NaN == NaN.
func (c Coord) EqualIdentical(o Coord) bool {
	if c.HasZ != o.HasZ || c.HasM != o.HasM {
		return false
	}
	if !floatIdentical(c.X, o.X) || !floatIdentical(c.Y, o.Y) {
		return false
	}
	if c.HasZ && !floatIdentical(c.Z, o.Z) {
		return false
	}
	if c.HasM && !floatIdentical(c.M, o.M) {
		return false
	}
	return true
}

func floatIdentical(a, b float64) bool {
	if math.IsNaN(a) && math.IsNaN(b) {
		return true
	}
	return a == b
}

// CoordSeq represents a mutable sequence of coordinates, mirroring GEOSCoordSeq.
type CoordSeq struct {
	coords []Coord
	hasZ   bool
	hasM   bool
}

// NewCoordSeq builds a CoordSeq from coordinates.
func NewCoordSeq(coords []Coord, hasZ bool) *CoordSeq {
	hasM := false
	for _, c := range coords {
		if c.HasM {
			hasM = true
			break
		}
	}
	cp := make([]Coord, len(coords))
	for i, c := range coords {
		c.HasZ = hasZ
		if hasM {
			c.HasM = true
		}
		cp[i] = c
	}
	return &CoordSeq{coords: cp, hasZ: hasZ, hasM: hasM}
}

func (cs *CoordSeq) Len() int {
	if cs == nil {
		return 0
	}
	return len(cs.coords)
}

func (cs *CoordSeq) HasZ() bool {
	return cs != nil && cs.hasZ
}

func (cs *CoordSeq) HasM() bool {
	return cs != nil && cs.hasM
}

func (cs *CoordSeq) Dims() int {
	if cs != nil && cs.hasZ {
		return 3
	}
	return 2
}

func (cs *CoordSeq) checkIndex(i int) (int, error) {
	n := cs.Len()
	if i < 0 {
		idx := n + i
		if idx < 0 || idx >= n {
			return 0, newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
		}
		return idx, nil
	}
	if i >= n {
		return 0, newGEOSIndexError(fmt.Sprintf("invalid GEOS Geometry index: %d", i))
	}
	return i, nil
}

// Get returns the coordinate at index i (supports negative indexing).
func (cs *CoordSeq) Get(i int) (Coord, error) {
	idx, err := cs.checkIndex(i)
	if err != nil {
		return Coord{}, err
	}
	return cs.coords[idx], nil
}

// Set updates the coordinate at index i.
func (cs *CoordSeq) Set(i int, vals ...float64) error {
	idx, err := cs.checkIndex(i)
	if err != nil {
		return err
	}
	expected := 2
	if cs.hasZ {
		expected = 3
	}
	if len(vals) != expected {
		return fmt.Errorf("TypeError: coordinate sequence requires %d values, got %d", expected, len(vals))
	}
	c := Coord{X: vals[0], Y: vals[1], HasZ: cs.hasZ}
	if cs.hasZ {
		c.Z = vals[2]
	}
	cs.coords[idx] = c
	return nil
}

func (cs *CoordSeq) GetX(i int) (float64, error) {
	c, err := cs.Get(i)
	return c.X, err
}

func (cs *CoordSeq) GetY(i int) (float64, error) {
	c, err := cs.Get(i)
	return c.Y, err
}

func (cs *CoordSeq) GetZ(i int) (float64, error) {
	c, err := cs.Get(i)
	return c.Z, err
}

func (cs *CoordSeq) SetX(i int, v float64) error {
	idx, err := cs.checkIndex(i)
	if err != nil {
		return err
	}
	cs.coords[idx].X = v
	return nil
}

func (cs *CoordSeq) SetY(i int, v float64) error {
	idx, err := cs.checkIndex(i)
	if err != nil {
		return err
	}
	cs.coords[idx].Y = v
	return nil
}

func (cs *CoordSeq) SetZ(i int, v float64) error {
	idx, err := cs.checkIndex(i)
	if err != nil {
		return err
	}
	cs.coords[idx].Z = v
	cs.coords[idx].HasZ = true
	cs.hasZ = true
	return nil
}

// Tuple returns all coordinates as [][]float64.
func (cs *CoordSeq) Tuple() [][]float64 {
	if cs == nil {
		return nil
	}
	out := make([][]float64, len(cs.coords))
	for i, c := range cs.coords {
		out[i] = c.Tuple()
	}
	return out
}

// Clone returns a deep copy of cs.
func (cs *CoordSeq) Clone() *CoordSeq {
	if cs == nil {
		return nil
	}
	return NewCoordSeq(cs.coords, cs.hasZ)
}

// Coords returns a copy of the underlying Coord slice.
func (cs *CoordSeq) Coords() []Coord {
	if cs == nil {
		return nil
	}
	out := make([]Coord, len(cs.coords))
	copy(out, cs.coords)
	return out
}

// IsCounterClockwise reports whether the ring coordinates are counter-clockwise (shoelace area > 0).
func (cs *CoordSeq) IsCounterClockwise() (bool, error) {
	if cs == nil || len(cs.coords) < 4 {
		return false, newGEOSException("Cannot determine orientation of non-ring or empty coordinate sequence")
	}
	area2 := 0.0
	for i := 0; i < len(cs.coords)-1; i++ {
		p1, p2 := cs.coords[i], cs.coords[i+1]
		area2 += p1.X*p2.Y - p2.X*p1.Y
	}
	return area2 > 0, nil
}
