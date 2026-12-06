package xor_lookups

import "strconv"

// String implements fmt.Stringer matching Django's Number.__str__.
func (m *Number) String() string {
	return strconv.FormatInt(m.Num, 10)
}
