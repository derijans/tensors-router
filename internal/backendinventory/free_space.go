package backendinventory

import (
	"fmt"
	"math"

	"tensors-router/internal/diskspace"
)

type SpaceMeter func(directory string) (available int64, known bool, err error)

var DiskSpace SpaceMeter = diskspace.Available

type NotEnoughSpaceError struct {
	Directory string
	Available int64
	Required  int64
}

func (err *NotEnoughSpaceError) Error() string {
	return fmt.Sprintf("not enough free space in %s: %d MiB are free, %d MiB are needed", err.Directory, err.Available>>20, (err.Required+(1<<20)-1)>>20)
}

func (measure SpaceMeter) Require(directory string, bytes int64) (writable int64, err error) {
	available, known, err := measure(directory)
	if err != nil {
		return 0, fmt.Errorf("measure the free space of %s: %w", directory, err)
	}
	if !known {
		return math.MaxInt64, nil
	}
	if required := withReserve(bytes); available < required {
		return 0, &NotEnoughSpaceError{Directory: directory, Available: available, Required: required}
	}
	return available, nil
}

func withReserve(bytes int64) int64 {
	if bytes > math.MaxInt64/11*10 {
		return math.MaxInt64
	}
	return bytes + bytes/10
}
