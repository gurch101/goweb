package main

import (
	"sync/atomic"
	"testing"

	"github.com/gurch101/goweb/internal/assert"
)

func TestApplicationBackgroundDelegatesToKernelRunner(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	var ran atomic.Bool

	app.Background(func() {
		ran.Store(true)
	})
	app.background.Wait()

	assert.True(t, ran.Load())
}
