package headers

import (
	"math"
	"testing"
)

func TestRangeOverflow(t *testing.T) {
	if got := FormatRange(math.MaxInt64-1, 4); got != "bytes=9223372036854775806-" {
		t.Fatalf("wrapped end: %s", got)
	}
	if got := FormatRange(2, 2); got != "bytes=2-3" {
		t.Fatalf("unexpected range: %s", got)
	}
}
