package main

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gurch101/goweb/internal/platform/sse"
)

func (app *application) eventsStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	controller := http.NewResponseController(w)
	userID := ""
	if user := contextGetAuthenticatedUser(r); user != nil {
		userID = strconv.FormatInt(user.ID, 10)
	}

	client, ok := app.events.Subscribe(r.Context(), userID)
	if !ok {
		app.clientError(w, http.StatusServiceUnavailable)
		return
	}
	defer app.events.Unsubscribe(client)

	if _, err := fmt.Fprint(w, string(sse.Heartbeat())); err != nil {
		return
	}
	if err := controller.Flush(); err != nil {
		return
	}

	heartbeat := time.NewTicker(app.heartbeatInterval())
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case message, open := <-client.Messages:
			if !open {
				return
			}
			if _, err := w.Write(message); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, string(sse.Heartbeat())); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}

func (app *application) heartbeatInterval() time.Duration {
	if app.sseHeartbeat > 0 {
		return app.sseHeartbeat
	}

	return 20 * time.Second
}
