package background_test

import (
	"bytes"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/background"
)

func TestBackgroundRunsAndWaitsForTasks(t *testing.T) {
	t.Parallel()

	background := background.NewBackground(nil)
	var ran atomic.Bool

	background.Go(func() {
		time.Sleep(10 * time.Millisecond)
		ran.Store(true)
	})
	background.Wait()

	assert.True(t, ran.Load())
}

func TestBackgroundRecoversPanics(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	background := background.NewBackground(slog.New(slog.NewTextHandler(&logs, nil)))

	background.Go(func() {
		panic("boom")
	})
	background.Wait()

	assert.MatchesRegexp(t, logs.String(), `background task panic`)
	assert.MatchesRegexp(t, logs.String(), `boom`)
}
