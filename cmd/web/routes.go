package main

import (
	"net/http"

	"github.com/gurch101/goweb/internal/admin"
)

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", app.home)
	mux.HandleFunc("GET /events", app.eventsStream)
	mux.HandleFunc("POST /auth/register", app.registerHandler)
	mux.HandleFunc("POST /auth/login", app.loginHandler)
	mux.HandleFunc("POST /auth/password-reset", app.requestPasswordResetHandler)
	mux.HandleFunc("POST /auth/password-reset/confirm", app.confirmPasswordResetHandler)
	mux.Handle("POST /teams", app.requireAuthentication(http.HandlerFunc(app.createTeamHandler)))
	mux.Handle("POST /teams/invites", app.requireAuthentication(http.HandlerFunc(app.createTeamInviteHandler)))
	mux.HandleFunc("POST /teams/invites/accept", app.acceptTeamInviteHandler)
	mux.Handle("POST /billing/checkout", app.requireAuthentication(http.HandlerFunc(app.createCheckoutSessionHandler)))
	mux.HandleFunc("POST /webhooks/stripe", app.stripeWebhookHandler)
	adminHandler := app.requireStaff(admin.Engine{DB: app.db})
	mux.Handle("GET /admin", adminHandler)
	mux.Handle("GET /admin/", adminHandler)
	mux.Handle("POST /admin/", adminHandler)

	return app.recoverPanic(app.secureHeaders(app.logRequest(app.rateLimit(app.sameOrigin(app.authenticate(mux))))))
}
