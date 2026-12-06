package types

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TypecastDate parses a YYYY-MM-DD date string into *Date, returning nil for empty/nil input,
// matching django.db.backends.utils.typecast_date.
func TypecastDate(s any) (*Date, error) {
	if s == nil {
		return nil, nil
	}
	str, ok := s.(string)
	if !ok {
		return nil, fmt.Errorf("types.TypecastDate: expected string, got %T", s)
	}
	if str == "" {
		return nil, nil
	}
	parts := strings.Split(str, "-")
	if len(parts) != 3 {
		return nil, fmt.Errorf("types.TypecastDate: invalid date %q", str)
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, err
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, err
	}
	d, err := strconv.Atoi(parts[2])
	if err != nil {
		return nil, err
	}
	res := NewDate(y, time.Month(m), d)
	return &res, nil
}

// TypecastTime parses an HH:MM:SS[.ffffff...] time string into *Time, returning nil for empty/nil input,
// matching django.db.backends.utils.typecast_time.
func TypecastTime(s any) (*Time, error) {
	if s == nil {
		return nil, nil
	}
	str, ok := s.(string)
	if !ok {
		return nil, fmt.Errorf("types.TypecastTime: expected string, got %T", s)
	}
	if str == "" {
		return nil, nil
	}
	parts := strings.Split(str, ":")
	if len(parts) != 3 {
		return nil, fmt.Errorf("types.TypecastTime: invalid time %q", str)
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, err
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, err
	}
	secPart := parts[2]
	usStr := "0"
	if dot := strings.IndexByte(secPart, '.'); dot >= 0 {
		usStr = secPart[dot+1:]
		secPart = secPart[:dot]
	}
	sec, err := strconv.Atoi(secPart)
	if err != nil {
		return nil, err
	}
	usStr = (usStr + "000000")[:6]
	us, err := strconv.Atoi(usStr)
	if err != nil {
		return nil, err
	}
	res := NewTime(h, min, sec, us)
	return &res, nil
}

// TypecastTimestamp parses a database timestamp string into a naive UTC *time.Time
// (stripping timezone offset and truncating sub-microsecond digits), matching
// django.db.backends.utils.typecast_timestamp.
func TypecastTimestamp(s any) (*time.Time, error) {
	if s == nil {
		return nil, nil
	}
	str, ok := s.(string)
	if !ok {
		return nil, fmt.Errorf("types.TypecastTimestamp: expected string, got %T", s)
	}
	if str == "" {
		return nil, nil
	}
	spaceIdx := strings.IndexByte(str, ' ')
	if spaceIdx < 0 {
		d, err := TypecastDate(str)
		if err != nil || d == nil {
			return nil, err
		}
		t := d.Time()
		return &t, nil
	}
	dPart := strings.TrimSpace(str[:spaceIdx])
	tPart := strings.TrimSpace(str[spaceIdx+1:])
	if idx := strings.IndexByte(tPart, '-'); idx >= 0 {
		tPart = tPart[:idx]
	} else if idx := strings.IndexByte(tPart, '+'); idx >= 0 {
		tPart = tPart[:idx]
	}
	dates := strings.Split(dPart, "-")
	times := strings.Split(tPart, ":")
	if len(dates) != 3 || len(times) != 3 {
		return nil, fmt.Errorf("types.TypecastTimestamp: invalid timestamp %q", str)
	}
	y, err := strconv.Atoi(dates[0])
	if err != nil {
		return nil, err
	}
	mon, err := strconv.Atoi(dates[1])
	if err != nil {
		return nil, err
	}
	day, err := strconv.Atoi(dates[2])
	if err != nil {
		return nil, err
	}
	hr, err := strconv.Atoi(times[0])
	if err != nil {
		return nil, err
	}
	min, err := strconv.Atoi(times[1])
	if err != nil {
		return nil, err
	}
	secPart := times[2]
	usStr := "0"
	if dot := strings.IndexByte(secPart, '.'); dot >= 0 {
		usStr = secPart[dot+1:]
		secPart = secPart[:dot]
	}
	sec, err := strconv.Atoi(secPart)
	if err != nil {
		return nil, err
	}
	usStr = (usStr + "000000")[:6]
	us, err := strconv.Atoi(usStr)
	if err != nil {
		return nil, err
	}
	t := time.Date(y, time.Month(mon), day, hr, min, sec, us*1000, time.UTC)
	return &t, nil
}
