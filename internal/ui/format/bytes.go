// Package format provides human-readable formatting helpers shared
// across UI views (byte sizes, durations, counts, ...).
package format

import "fmt"

// Bytes humanizes a byte count: 2048 → "2.0 KB".
func Bytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

// BytesSigned treats negative values as "unlimited" (NATS convention
// for StreamConfig limits).
func BytesSigned(b int64) string {
	if b < 0 {
		return "unlimited"
	}
	return Bytes(uint64(b))
}
