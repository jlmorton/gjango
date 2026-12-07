package gis

import (
	"fmt"
	"reflect"
)

// ListMixin provides Python-like mutable sequence semantics (indexing, slicing with step,
// slice assignment, deletion, append, extend, insert, pop, remove, index, count, reverse, sort)
// mirroring django.contrib.gis.geos.mutable_list.ListMixin.
type ListMixin struct {
	items        []any
	MinLength    int
	AllowedTypes []reflect.Type
	ValidateItem func(any) (any, error)
}

// NewListMixin constructs a ListMixin initialized with items.
func NewListMixin(items []any) *ListMixin {
	cp := make([]any, len(items))
	copy(cp, items)
	return &ListMixin{items: cp}
}

func (l *ListMixin) Len() int { return len(l.items) }

func (l *ListMixin) Items() []any {
	out := make([]any, len(l.items))
	copy(out, l.items)
	return out
}

func (l *ListMixin) checkIndex(i int) (int, error) {
	n := len(l.items)
	idx := i
	if idx < 0 {
		idx += n
	}
	if idx < 0 || idx >= n {
		return 0, fmt.Errorf("IndexError: index %d out of range", i)
	}
	return idx, nil
}

func (l *ListMixin) checkItem(v any) (any, error) {
	if l.ValidateItem != nil {
		return l.ValidateItem(v)
	}
	if len(l.AllowedTypes) > 0 {
		rt := reflect.TypeOf(v)
		ok := false
		for _, at := range l.AllowedTypes {
			if rt == at {
				ok = true
				break
			}
		}
		if !ok {
			return nil, fmt.Errorf("TypeError: item type %T not allowed", v)
		}
	}
	return v, nil
}

func (l *ListMixin) Get(i int) (any, error) {
	idx, err := l.checkIndex(i)
	if err != nil {
		return nil, err
	}
	return l.items[idx], nil
}

func (l *ListMixin) Set(i int, v any) error {
	idx, err := l.checkIndex(i)
	if err != nil {
		return err
	}
	checked, err := l.checkItem(v)
	if err != nil {
		return err
	}
	l.items[idx] = checked
	return nil
}

func (l *ListMixin) Del(i int) error {
	idx, err := l.checkIndex(i)
	if err != nil {
		return err
	}
	if len(l.items)-1 < l.MinLength {
		return fmt.Errorf("ValueError: list requires at least %d items", l.MinLength)
	}
	l.items = append(l.items[:idx], l.items[idx+1:]...)
	return nil
}

// SliceIndices computes concrete indices for Python-style slice [start:stop:step].
// nil start/stop means omitted; step == 0 defaults to 1.
func SliceIndices(length int, start, stop *int, step int) ([]int, error) {
	if step == 0 {
		return nil, fmt.Errorf("ValueError: slice step cannot be zero")
	}
	var s, e int
	if step > 0 {
		if start == nil {
			s = 0
		} else {
			s = *start
			if s < 0 {
				s += length
			}
			if s < 0 {
				s = 0
			} else if s > length {
				s = length
			}
		}
		if stop == nil {
			e = length
		} else {
			e = *stop
			if e < 0 {
				e += length
			}
			if e < 0 {
				e = 0
			} else if e > length {
				e = length
			}
		}
		var idxs []int
		for i := s; i < e; i += step {
			idxs = append(idxs, i)
		}
		return idxs, nil
	}
	// step < 0
	if start == nil {
		s = length - 1
	} else {
		s = *start
		if s < 0 {
			s += length
		}
		if s < 0 {
			s = -1
		} else if s >= length {
			s = length - 1
		}
	}
	if stop == nil {
		e = -1
	} else {
		e = *stop
		if e < 0 {
			e += length
		}
		if e < -1 {
			e = -1
		} else if e >= length {
			e = length - 1
		}
	}
	var idxs []int
	for i := s; i > e; i += step {
		idxs = append(idxs, i)
	}
	return idxs, nil
}

func (l *ListMixin) GetSlice(start, stop *int, step int) ([]any, error) {
	if step == 0 {
		step = 1
	}
	idxs, err := SliceIndices(len(l.items), start, stop, step)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(idxs))
	for i, idx := range idxs {
		out[i] = l.items[idx]
	}
	return out, nil
}

func (l *ListMixin) SetSlice(start, stop *int, step int, values []any) error {
	if step == 0 {
		step = 1
	}
	checked := make([]any, len(values))
	for i, v := range values {
		c, err := l.checkItem(v)
		if err != nil {
			return err
		}
		checked[i] = c
	}
	if step != 1 {
		idxs, err := SliceIndices(len(l.items), start, stop, step)
		if err != nil {
			return err
		}
		if len(checked) != len(idxs) {
			return fmt.Errorf("ValueError: attempt to assign sequence of size %d to extended slice of size %d", len(checked), len(idxs))
		}
		for i, idx := range idxs {
			l.items[idx] = checked[i]
		}
		return nil
	}
	// Contiguous slice (step == 1)
	n := len(l.items)
	s := 0
	if start != nil {
		s = *start
		if s < 0 {
			s += n
		}
		if s < 0 {
			s = 0
		} else if s > n {
			s = n
		}
	}
	e := n
	if stop != nil {
		e = *stop
		if e < 0 {
			e += n
		}
		if e < 0 {
			e = 0
		} else if e > n {
			e = n
		}
	}
	if e < s {
		e = s
	}
	newLen := n - (e - s) + len(checked)
	if newLen < l.MinLength {
		return fmt.Errorf("ValueError: list requires at least %d items", l.MinLength)
	}
	next := make([]any, 0, newLen)
	next = append(next, l.items[:s]...)
	next = append(next, checked...)
	next = append(next, l.items[e:]...)
	l.items = next
	return nil
}

func (l *ListMixin) DelSlice(start, stop *int, step int) error {
	if step == 0 {
		step = 1
	}
	idxs, err := SliceIndices(len(l.items), start, stop, step)
	if err != nil {
		return err
	}
	if len(l.items)-len(idxs) < l.MinLength {
		return fmt.Errorf("ValueError: list requires at least %d items", l.MinLength)
	}
	drop := make(map[int]bool, len(idxs))
	for _, idx := range idxs {
		drop[idx] = true
	}
	next := make([]any, 0, len(l.items)-len(idxs))
	for i, it := range l.items {
		if !drop[i] {
			next = append(next, it)
		}
	}
	l.items = next
	return nil
}

func (l *ListMixin) Append(v any) error {
	c, err := l.checkItem(v)
	if err != nil {
		return err
	}
	l.items = append(l.items, c)
	return nil
}

func (l *ListMixin) Extend(vals []any) error {
	checked := make([]any, len(vals))
	for i, v := range vals {
		c, err := l.checkItem(v)
		if err != nil {
			return err
		}
		checked[i] = c
	}
	l.items = append(l.items, checked...)
	return nil
}

func (l *ListMixin) Insert(idx int, v any) error {
	c, err := l.checkItem(v)
	if err != nil {
		return err
	}
	n := len(l.items)
	if idx < 0 {
		idx += n
		if idx < 0 {
			idx = 0
		}
	}
	if idx >= n {
		l.items = append(l.items, c)
		return nil
	}
	l.items = append(l.items, nil)
	copy(l.items[idx+1:], l.items[idx:])
	l.items[idx] = c
	return nil
}

func (l *ListMixin) Pop(idxOpt ...int) (any, error) {
	if len(l.items) == 0 {
		return nil, fmt.Errorf("IndexError: pop from empty list")
	}
	if len(l.items)-1 < l.MinLength {
		return nil, fmt.Errorf("ValueError: list requires at least %d items", l.MinLength)
	}
	idx := -1
	if len(idxOpt) > 0 {
		idx = idxOpt[0]
	}
	pos, err := l.checkIndex(idx)
	if err != nil {
		return nil, err
	}
	v := l.items[pos]
	l.items = append(l.items[:pos], l.items[pos+1:]...)
	return v, nil
}

func (l *ListMixin) Index(v any) (int, error) {
	for i, it := range l.items {
		if reflect.DeepEqual(it, v) {
			return i, nil
		}
	}
	return -1, fmt.Errorf("ValueError: %v is not in list", v)
}

func (l *ListMixin) Count(v any) int {
	n := 0
	for _, it := range l.items {
		if reflect.DeepEqual(it, v) {
			n++
		}
	}
	return n
}

func (l *ListMixin) Remove(v any) error {
	idx, err := l.Index(v)
	if err != nil {
		return err
	}
	return l.Del(idx)
}

func (l *ListMixin) Reverse() {
	for i, j := 0, len(l.items)-1; i < j; i, j = i+1, j-1 {
		l.items[i], l.items[j] = l.items[j], l.items[i]
	}
}
