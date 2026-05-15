package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"github.com/gurch101/goweb/internal/domain/auth"
	"github.com/gurch101/goweb/internal/domain/billing"
	"github.com/gurch101/goweb/internal/domain/team"
	"github.com/gurch101/goweb/internal/domain/user"
	"github.com/gurch101/goweb/internal/mailer"
	"github.com/gurch101/goweb/internal/platform/background"
	"github.com/gurch101/goweb/internal/platform/session"
	"github.com/gurch101/goweb/internal/platform/sse"
	"github.com/gurch101/goweb/internal/platform/web/templates"
	"github.com/gurch101/goweb/ui"
)

type application struct {
	logger              *slog.Logger
	db                  *sql.DB
	users               user.Model
	teams               team.Model
	auth                auth.Model
	billing             billing.Service
	stripeWebhookSecret string
	mailer              mailer.Sender
	emailRenderer       mailer.Renderer
	background          *background.Background
	sessions            session.Manager
	events              *sse.Broker
	sseHeartbeat        time.Duration
	rateLimiter         *ipRateLimiter
	templateCache       templates.Cache
}

type templateData struct {
	AuthenticatedUser *authenticatedUser
	ActiveTeam        *team.Team
}

func (app *application) render(w http.ResponseWriter, status int, page string, data templateData) {
	ts, ok := app.templateCache[page]
	if !ok {
		app.serverError(w, fmt.Errorf("template %q does not exist", page))
		return
	}

	var buf bytes.Buffer
	if err := ts.ExecuteTemplate(&buf, "base", data); err != nil {
		app.serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		app.logger.Error("write template response", "error", err)
	}
}

func newTemplateCache() (map[string]*template.Template, error) {
	return templates.NewCache(ui.Files)
}

func (app *application) Background(fn func()) {
	app.background.Go(fn)
}

func (app *application) SendEmail(ctx context.Context, msg mailer.Message) {
	ctx = context.WithoutCancel(ctx)
	app.Background(func() {
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := app.mailer.Send(sendCtx, msg); err != nil {
			app.logger.Error("send email", "to", msg.To, "subject", msg.Subject, "error", err)
		}
	})
}

func (app *application) Broadcast(event string, data any) {
	message, err := sse.NewMessage(event, data)
	if err != nil {
		app.logger.Error("format SSE event", "event", event, "error", err)
		return
	}
	if !app.events.Publish(context.Background(), message) {
		app.logger.Warn("SSE broker rejected broadcast", "event", event)
	}
}

func (app *application) BroadcastTo(userIDs []string, event string, data any) {
	message, err := sse.NewMessage(event, data, userIDs...)
	if err != nil {
		app.logger.Error("format targeted SSE event", "event", event, "error", err)
		return
	}
	if !app.events.Publish(context.Background(), message) {
		app.logger.Warn("SSE broker rejected targeted broadcast", "event", event)
	}
}
