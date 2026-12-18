package detection

import (
	"math"
	"slices"
	"strconv"
)

// Round converts a binary float to the nearest decimal, rounding ties to even.
func Round(x float64, digits int) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	return v
}

func median(v []float64) float64 {
	slices.Sort(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

func std(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	var mean, m2 float64
	for i, x := range v {
		delta := x - mean
		mean += delta / float64(i+1)
		m2 += delta * (x - mean)
	}
	return math.Sqrt(max(m2, 0) / float64(len(v)))
}

func RobustZ(x float64, history []float64) float64 {
	const eps = 1e-8
	if len(history) == 0 {
		return 0
	}
	scratch := slices.Clone(history)
	med := median(scratch)
	for i, y := range scratch {
		scratch[i] = math.Abs(y - med)
	}
	scale := 1.4826 * median(scratch)
	if scale <= eps {
		scale = std(history)
	}
	if scale <= eps {
		if math.Abs(x-med) <= eps {
			return 0
		}
		return math.Copysign(12, x-med)
	}
	z := (x - med) / scale
	if math.IsInf(z, 0) || math.IsNaN(z) {
		return 0
	}
	return min(20, max(-20, z))
}

func Score(raw float64) float64 {
	if math.IsInf(raw, 0) || math.IsNaN(raw) {
		return 0
	}
	return Round(100*(1-math.Exp(-max(raw, 0)/18)), 4)
}

func Severity(score float64) string {
	switch {
	case score >= 85:
		return "critical"
	case score >= 65:
		return "high"
	case score >= 40:
		return "medium"
	default:
		return "low"
	}
}

func Threshold(x float64, version int) float64 {
	if version < 2 && x <= 20 {
		return Score(x)
	}
	return Round(max(0, min(100, x)), 4)
}
