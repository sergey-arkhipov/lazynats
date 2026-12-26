package format

import "testing"

func TestHumanizeBytes(t *testing.T) {
	tests := []struct {
		name string
		in   uint64
		want string
	}{
		{"zero", 0, "0 B"},
		{"one byte", 1, "1 B"},
		{"under 1KiB", 1023, "1023 B"},
		{"exactly 1KiB", 1024, "1.0 KB"},
		{"1.5KiB", 1536, "1.5 KB"},
		{"under 1MiB", 1024*1024 - 1, "1024.0 KB"},
		{"exactly 1MiB", 1024 * 1024, "1.0 MB"},
		{"1.5MiB", 1024*1024 + 512*1024, "1.5 MB"},
		{"exactly 1GiB", 1024 * 1024 * 1024, "1.0 GB"},
		{"exactly 1TiB", 1024 * 1024 * 1024 * 1024, "1.0 TB"},
		{"exactly 1PiB", 1024 * 1024 * 1024 * 1024 * 1024, "1.0 PB"},
		{"exactly 1EiB", 1024 * 1024 * 1024 * 1024 * 1024 * 1024, "1.0 EB"},
		{"max uint64", ^uint64(0), "16.0 EB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Bytes(tt.in); got != tt.want {
				t.Errorf("humanizeBytes(%d) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestBytesSigned(t *testing.T) {
	tests := []struct {
		name string
		in   int64
		want string
	}{
		{"negative one (unlimited)", -1, "unlimited"},
		{"negative large (unlimited)", -1024, "unlimited"},
		{"zero", 0, "0 B"},
		{"one byte", 1, "1 B"},
		{"under 1KiB", 1023, "1023 B"},
		{"exactly 1KiB", 1024, "1.0 KB"},
		{"1.5MiB", 1024*1024 + 512*1024, "1.5 MB"},
		{"max int64", 1<<63 - 1, "8.0 EB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BytesSigned(tt.in); got != tt.want {
				t.Errorf("BytesSigned(%d) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
