package background

import (
	"fmt"
	"log/slog"
	"sync"
)

type Background struct {
	logger *slog.Logger
	sem    chan struct{}
	wg     sync.WaitGroup
}

func NewBackground(logger *slog.Logger) *Background {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	return NewBackgroundWithLimit(logger, 64)
}

func NewBackgroundWithLimit(logger *slog.Logger, limit int) *Background {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if limit <= 0 {
		limit = 64
	}

	return &Background{logger: logger, sem: make(chan struct{}, limit)}
}

func (b *Background) Go(fn func()) {
	b.sem <- struct{}{}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			<-b.sem
		}()
		defer func() {
			if err := recover(); err != nil {
				b.logger.Error("background task panic", "error", fmt.Errorf("%v", err))
			}
		}()

		fn()
	}()
}

func (b *Background) Wait() {
	b.wg.Wait()
}
