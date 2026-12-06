package db_typecasts

import (
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/types"
)

func datePtr(y int, m time.Month, d int) *types.Date {
	v := types.NewDate(y, m, d)
	return &v
}

func timePtr(h, m, s, us int) *types.Time {
	v := types.NewTime(h, m, s, us)
	return &v
}

func tsPtr(y int, m time.Month, d, h, min, s, us int) *time.Time {
	v := time.Date(y, m, d, h, min, s, us*1000, time.UTC)
	return &v
}

func TestDBTypeCasts(t *testing.T) {
	t.Run("DBTypeCasts/test_typeCasts", func(t *testing.T) {
		dateCases := []struct {
			in   any
			want *types.Date
		}{
			{"", nil},
			{nil, nil},
			{"2005-08-11", datePtr(2005, 8, 11)},
			{"1990-01-01", datePtr(1990, 1, 1)},
		}
		for _, tc := range dateCases {
			got, err := types.TypecastDate(tc.in)
			if err != nil {
				t.Fatalf("TypecastDate(%#v) unexpected err: %v", tc.in, err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("TypecastDate(%#v) = %v, want %v", tc.in, got, tc.want)
			}
		}

		timeCases := []struct {
			in   any
			want *types.Time
		}{
			{"", nil},
			{nil, nil},
			{"0:00:00", timePtr(0, 0, 0, 0)},
			{"0:30:00", timePtr(0, 30, 0, 0)},
			{"8:50:00", timePtr(8, 50, 0, 0)},
			{"08:50:00", timePtr(8, 50, 0, 0)},
			{"12:00:00", timePtr(12, 0, 0, 0)},
			{"12:30:00", timePtr(12, 30, 0, 0)},
			{"13:00:00", timePtr(13, 0, 0, 0)},
			{"23:59:00", timePtr(23, 59, 0, 0)},
			{"00:00:12", timePtr(0, 0, 12, 0)},
			{"00:00:12.5", timePtr(0, 0, 12, 500000)},
			{"7:22:13.312", timePtr(7, 22, 13, 312000)},
			{"12:45:30.126631", timePtr(12, 45, 30, 126631)},
			{"12:45:30.126630", timePtr(12, 45, 30, 126630)},
			{"12:45:30.123456789", timePtr(12, 45, 30, 123456)},
		}
		for _, tc := range timeCases {
			got, err := types.TypecastTime(tc.in)
			if err != nil {
				t.Fatalf("TypecastTime(%#v) unexpected err: %v", tc.in, err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("TypecastTime(%#v) = %v, want %v", tc.in, got, tc.want)
			}
		}

		tsCases := []struct {
			in   any
			want *time.Time
		}{
			{"", nil},
			{nil, nil},
			{"2005-08-11 0:00:00", tsPtr(2005, 8, 11, 0, 0, 0, 0)},
			{"2005-08-11 0:30:00", tsPtr(2005, 8, 11, 0, 30, 0, 0)},
			{"2005-08-11 8:50:30", tsPtr(2005, 8, 11, 8, 50, 30, 0)},
			{"2005-08-11 8:50:30.123", tsPtr(2005, 8, 11, 8, 50, 30, 123000)},
			{"2005-08-11 8:50:30.9", tsPtr(2005, 8, 11, 8, 50, 30, 900000)},
			{"2005-08-11 8:50:30.312-05", tsPtr(2005, 8, 11, 8, 50, 30, 312000)},
			{"2005-08-11 8:50:30.312+02", tsPtr(2005, 8, 11, 8, 50, 30, 312000)},
			{"2010-10-12 15:29:22.063202", tsPtr(2010, 10, 12, 15, 29, 22, 63202)},
			{"2010-10-12 15:29:22.063202-03", tsPtr(2010, 10, 12, 15, 29, 22, 63202)},
			{"2010-10-12 15:29:22.063202+04", tsPtr(2010, 10, 12, 15, 29, 22, 63202)},
			{"2010-10-12 15:29:22.0632021", tsPtr(2010, 10, 12, 15, 29, 22, 63202)},
			{"2010-10-12 15:29:22.0632029", tsPtr(2010, 10, 12, 15, 29, 22, 63202)},
		}
		for _, tc := range tsCases {
			got, err := types.TypecastTimestamp(tc.in)
			if err != nil {
				t.Fatalf("TypecastTimestamp(%#v) unexpected err: %v", tc.in, err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
				t.Fatalf("TypecastTimestamp(%#v) = %v, want %v", tc.in, got, tc.want)
			}
		}
	})
}
