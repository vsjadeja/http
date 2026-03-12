package context

import (
	"context"
	"time"
)

type detachedCtx struct {
	ctx context.Context
}

func (detachedCtx) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

func (detachedCtx) Done() <-chan struct{} {
	return nil
}

func (detachedCtx) Err() error {
	return nil
}

func (d detachedCtx) Value(key interface{}) interface{} {
	return d.ctx.Value(key)
}

func DetachContext(ctx context.Context) context.Context {
	return detachedCtx{ctx: ctx}
}
