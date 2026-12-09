// Package util has a generic name and no Module; arch/no-generic-package-names reports it.
package util

// Clamp limits v to [lo, hi].
func Clamp(v, lo, hi int) int { return min(max(v, lo), hi) }
