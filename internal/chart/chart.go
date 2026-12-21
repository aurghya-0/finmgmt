// Package chart renders tiny terminal charts.
package chart

import "strings"

var blocks = []rune("▁▂▃▄▅▆▇█")

// Sparkline renders values as ▁▂▃▄▅▆▇█ scaled between the minimum and maximum.
func Sparkline(values []int64) string {
	if len(values) == 0 {
		return ""
	}
	minV, maxV := values[0], values[0]
	for _, v := range values {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if maxV == minV {
		return strings.Repeat(string(blocks[0]), len(values))
	}
	var b strings.Builder
	for _, v := range values {
		idx := int(float64(v-minV) / float64(maxV-minV) * float64(len(blocks)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(blocks) {
			idx = len(blocks) - 1
		}
		b.WriteRune(blocks[idx])
	}
	return b.String()
}
