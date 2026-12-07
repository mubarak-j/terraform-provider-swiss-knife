// SPDX-License-Identifier: MPL-2.0

package provider

// sliceIndexes returns the indexes that Python list[start:end:step] keeps, in output order.
// A nil start or end means the Python default. The caller makes sure that step is not 0.
func sliceIndexes(length int, start, end *int64, step int64) []int {
	n := int64(length)
	lower, upper := int64(0), n
	if step < 0 {
		lower, upper = -1, n-1
	}

	// The same clamp as CPython PySlice_AdjustIndices. It stays in int64, so extreme values do not overflow.
	adjust := func(v *int64, def int64) int64 {
		if v == nil {
			return def
		}
		i := *v
		if i < 0 {
			i += n
			if i < lower {
				i = lower
			}
		} else if i > upper {
			i = upper
		}
		return i
	}

	var i, stop int64
	if step > 0 {
		i, stop = adjust(start, lower), adjust(end, upper)
	} else {
		i, stop = adjust(start, upper), adjust(end, lower)
	}

	var out []int
	for (step > 0 && i < stop) || (step < 0 && i > stop) {
		out = append(out, int(i))
		// Stop before i += step can overflow: the distance to stop always fits in int64.
		if (step > 0 && step >= stop-i) || (step < 0 && step <= stop-i) {
			break
		}
		i += step
	}
	return out
}
