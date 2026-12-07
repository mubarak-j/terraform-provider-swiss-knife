// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"math"
	"slices"
	"testing"
)

func TestSliceIndexes(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	all := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	reversed := []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}

	// Python 3 produced each want value with list(range(length))[start:end:step].
	cases := []struct {
		length     int
		start, end *int64
		step       int64
		want       []int
	}{
		{10, nil, nil, 1, all},
		{10, p(0), p(-1), 1, []int{0, 1, 2, 3, 4, 5, 6, 7, 8}},
		{10, p(-3), nil, 1, []int{7, 8, 9}},
		{10, nil, nil, 2, []int{0, 2, 4, 6, 8}},
		{10, nil, nil, -1, reversed},
		{10, p(1), p(7), 3, []int{1, 4}},
		{10, p(8), p(2), -2, []int{8, 6, 4}},
		{10, p(-1), p(-1), -1, nil},
		{10, nil, p(-1), -1, nil},
		{10, p(0), p(100), 1, all},
		{10, p(-100), p(3), 1, []int{0, 1, 2}},
		{10, p(100), nil, -1, reversed},
		{10, nil, p(-100), -1, reversed},
		{10, p(5), p(2), 1, nil},
		{10, p(2), p(5), -1, nil},
		{0, nil, nil, 1, nil},
		{0, nil, nil, -1, nil},
		{2, p(-3), nil, 1, []int{0, 1}},
		{3, p(math.MinInt64), p(math.MaxInt64), 1, []int{0, 1, 2}},
		{3, p(math.MaxInt64), p(math.MinInt64), -1, []int{2, 1, 0}},
		{3, nil, nil, math.MaxInt64, []int{0}},
		{3, nil, nil, math.MinInt64, []int{2}},
	}

	str := func(v *int64) any {
		if v == nil {
			return "nil"
		}
		return *v
	}
	for _, tc := range cases {
		got := sliceIndexes(tc.length, tc.start, tc.end, tc.step)
		if !slices.Equal(got, tc.want) {
			t.Errorf("sliceIndexes(%d, %v, %v, %d) = %v, want %v", tc.length, str(tc.start), str(tc.end), tc.step, got, tc.want)
		}
	}
}
