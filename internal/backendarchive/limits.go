package backendarchive

import (
	"context"
	"errors"
	"fmt"
	"io"
)

const (
	defaultMaximumEntries       = 20_000
	defaultMaximumUnpackedBytes = 16 << 30
	defaultMaximumPathLength    = 240
)

var ErrLimitExceeded = errors.New("archive limit exceeded")

type Limits struct {
	Entries       int
	UnpackedBytes int64
	PathLength    int
}

func DefaultLimits() Limits {
	return Limits{Entries: defaultMaximumEntries, UnpackedBytes: defaultMaximumUnpackedBytes, PathLength: defaultMaximumPathLength}
}

type byteBudget struct {
	ctx       context.Context
	total     int64
	remaining int64
}

func newByteBudget(ctx context.Context, total int64) *byteBudget {
	return &byteBudget{ctx: ctx, total: total, remaining: total}
}

func (budget *byteBudget) spend(count int64) error {
	if err := budget.ctx.Err(); err != nil {
		return err
	}
	if count < 0 || count > budget.remaining {
		return fmt.Errorf("%w: more than %d unpacked bytes", ErrLimitExceeded, budget.total)
	}
	budget.remaining -= count
	return nil
}

func (budget *byteBudget) meter(source io.Reader) io.Reader {
	return meteredReader{source: source, budget: budget}
}

type meteredReader struct {
	source io.Reader
	budget *byteBudget
}

func (reader meteredReader) Read(buffer []byte) (int, error) {
	count, err := reader.source.Read(buffer)
	if budgetErr := reader.budget.spend(int64(count)); budgetErr != nil {
		return 0, budgetErr
	}
	return count, err
}
