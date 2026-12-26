package backendinventory

import (
	"errors"
	"math"
	"testing"
)

func meterShowing(available int64, known bool) SpaceMeter {
	return func(string) (int64, bool, error) { return available, known, nil }
}

func TestTenPercentStayFree(t *testing.T) {
	if writable, err := meterShowing(1100, true).Require("disk", 1000); err != nil || writable != 1100 {
		t.Fatalf("exactly enough space: %d, %v", writable, err)
	}
	var full *NotEnoughSpaceError
	if _, err := meterShowing(1099, true).Require("disk", 1000); !errors.As(err, &full) || full.Required != 1100 {
		t.Fatalf("one byte short: %v", err)
	}
	if _, err := meterShowing(math.MaxInt64-1, true).Require("disk", math.MaxInt64); err == nil {
		t.Fatal("a size that overflows was accepted")
	}
	if _, err := meterShowing(0, false).Require("disk", 1000); err != nil {
		t.Fatalf("a platform without a measurement was refused: %v", err)
	}
}

func TestTheRealDiskIsMeasured(t *testing.T) {
	if available, err := DiskSpace.Require(t.TempDir(), 1); err != nil || available <= 0 {
		t.Fatalf("available = %d, %v", available, err)
	}
}
