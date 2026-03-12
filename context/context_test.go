package context

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUserAgent(t *testing.T) {
	ctx := context.Background()
	ctx = context.WithValue(ctx, `test`, `test`)
	ctx, cancel := context.WithCancel(ctx)
	detachedCtx := DetachContext(ctx)
	cancel()
	assert.Equal(t, `test`, detachedCtx.Value(`test`))
	
	assert.Equal(t, (<-chan struct{})(nil), detachedCtx.Done())
	assert.Equal(t, nil, detachedCtx.Err())

	tm, ok := detachedCtx.Deadline()
	assert.Equal(t, false, ok)
	assert.Equal(t, time.Time{}, tm)

	detachedCtxWithValue := context.WithValue(detachedCtx, `test_with_value`, `test_with_value`)
	assert.Equal(t, `test_with_value`, detachedCtxWithValue.Value(`test_with_value`))
}
