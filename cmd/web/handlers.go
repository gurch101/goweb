package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gurch101/goweb/internal/domain/auth"
	"github.com/gurch101/goweb/internal/domain/billing"
	"github.com/gurch101/goweb/internal/domain/team"
	"github.com/gurch101/goweb/internal/domain/user"
	"github.com/gurch101/goweb/internal/mailer"
	"github.com/gurch101/goweb/internal/platform/password"
	"github.com/gurch101/goweb/internal/platform/session"
	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/webhook"
)

func (app *application) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		app.notFound(w)
		return
	}

	app.render(w, http.StatusOK, "home.tmpl", templateData{
		AuthenticatedUser: contextGetAuthenticatedUser(r),
		ActiveTeam:        contextGetActiveTeam(r),
	})
}

// @Summary Create account
// @Description Register a user and create their first team.
// @Tags auth
// @Param request body auth.RegisterRequest true "Registration details"
// @Success 201 {object} user.Response
// @Router /auth/register [post]
func (app *application) registerHandler(w http.ResponseWriter, r *http.Request) {
	var input auth.RegisterRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateRequired(map[string]string{"name": input.Name, "team_name": input.TeamName}); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateEmail(input.Email); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validatePassword(input.Password); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateSlug(input.TeamSlug); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}

	hash, err := password.Hash(input.Password)
	if err != nil {
		app.serverError(w, err)
		return
	}

	tx, err := app.db.BeginTx(r.Context(), nil)
	if err != nil {
		app.serverError(w, err)
		return
	}
	defer func() {
		_ = tx.Rollback()
	}()

	userID, err := user.Model{DB: tx}.InsertWithPassword(r.Context(), input.Name, input.Email, hash)
	if errors.Is(err, user.ErrDuplicateEmail) {
		app.clientError(w, http.StatusConflict)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}
	teamID, err := team.Model{DB: tx}.Create(r.Context(), input.TeamName, input.TeamSlug)
	if errors.Is(err, team.ErrDuplicateSlug) {
		app.clientError(w, http.StatusConflict)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}
	if err := (team.Model{DB: tx}).AddMember(r.Context(), teamID, userID, team.RoleOwner); err != nil {
		app.serverError(w, err)
		return
	}
	if err := (team.Model{DB: tx}).SetCurrentTeam(r.Context(), userID, teamID); err != nil {
		app.serverError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		app.serverError(w, err)
		return
	}

	if err := app.putSession(w, r, userID, teamID); err != nil {
		app.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, user.Response{ID: userID, Name: input.Name, Email: input.Email, CurrentTeamID: teamID})
}

// @Summary Login
// @Description Create a session for an existing user.
// @Tags auth
// @Param request body auth.LoginRequest true "Login details"
// @Success 204
// @Router /auth/login [post]
func (app *application) loginHandler(w http.ResponseWriter, r *http.Request) {
	var input auth.LoginRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateEmail(input.Email); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}

	u, err := app.users.GetByEmail(r.Context(), input.Email)
	if errors.Is(err, sql.ErrNoRows) || !u.PasswordHash.Valid || !password.Verify(input.Password, u.PasswordHash.String) {
		app.clientError(w, http.StatusUnauthorized)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}
	if !u.CurrentTeamID.Valid {
		app.clientError(w, http.StatusForbidden)
		return
	}

	if err := app.putSession(w, r, u.ID, u.CurrentTeamID.Int64); err != nil {
		app.serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Create a Team
// @Description Initialize a new team and subscription.
// @Tags teams
// @Param request body team.CreateRequest true "Team Details"
// @Success 201 {object} team.Response
// @Router /teams [post]
func (app *application) createTeamHandler(w http.ResponseWriter, r *http.Request) {
	var input team.CreateRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateRequired(map[string]string{"name": input.Name}); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateSlug(input.Slug); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	u := contextGetAuthenticatedUser(r)
	if u == nil {
		app.clientError(w, http.StatusUnauthorized)
		return
	}

	teamID, err := app.teams.Create(r.Context(), input.Name, input.Slug)
	if errors.Is(err, team.ErrDuplicateSlug) {
		app.clientError(w, http.StatusConflict)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}
	if err := app.teams.AddMember(r.Context(), teamID, u.ID, team.RoleOwner); err != nil {
		app.serverError(w, err)
		return
	}
	if err := app.teams.SetCurrentTeam(r.Context(), u.ID, teamID); err != nil {
		app.serverError(w, err)
		return
	}

	t, err := app.teams.Get(r.Context(), teamID)
	if err != nil {
		app.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t.DTO())
}

// @Summary Create team invite
// @Description Create a secure, time-limited team invitation token.
// @Tags teams
// @Param request body auth.InviteRequest true "Invite details"
// @Success 201 {object} auth.TokenResponse
// @Router /teams/invites [post]
func (app *application) createTeamInviteHandler(w http.ResponseWriter, r *http.Request) {
	activeTeam := contextGetActiveTeam(r)
	if activeTeam == nil {
		app.clientError(w, http.StatusUnauthorized)
		return
	}
	u := contextGetAuthenticatedUser(r)
	if u == nil {
		app.clientError(w, http.StatusUnauthorized)
		return
	}
	role, err := app.teams.RoleForUser(r.Context(), activeTeam.ID, u.ID)
	if errors.Is(err, team.ErrNotMember) {
		app.clientError(w, http.StatusForbidden)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}
	if role != team.RoleOwner && role != team.RoleAdmin {
		app.clientError(w, http.StatusForbidden)
		return
	}
	var input auth.InviteRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if input.Role == "" {
		input.Role = team.RoleMember
	}
	if err := validateEmail(input.Email); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateTeamRole(input.Role); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}

	token, err := app.auth.CreateInvite(r.Context(), activeTeam.ID, input.Email, input.Role, 7*24*time.Hour)
	if err != nil {
		app.serverError(w, err)
		return
	}

	body, _ := app.emailRenderer.Render("team_invite.tmpl", map[string]string{
		"TeamName":  activeTeam.Name,
		"InviteURL": "/teams/invites/accept?token=" + token,
	})
	app.SendEmail(r.Context(), mailer.Message{To: input.Email, Subject: "Team invitation", HTML: body})
	writeJSON(w, http.StatusCreated, auth.TokenResponse{Token: token})
}

// @Summary Accept team invite
// @Description Accept a pending team invitation.
// @Tags teams
// @Success 204
// @Router /teams/invites/accept [post]
func (app *application) acceptTeamInviteHandler(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	u := contextGetAuthenticatedUser(r)
	if token == "" || u == nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}

	inv, err := app.auth.GetValidInvite(r.Context(), token)
	if errors.Is(err, auth.ErrTokenNotFound) {
		app.clientError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}
	if err := app.auth.AcceptInvite(r.Context(), inv.ID, inv.TeamID, u.ID, inv.Role); err != nil {
		app.serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Request password reset
// @Description Create a short-lived password reset token stored in SQLite.
// @Tags auth
// @Param request body auth.PasswordResetRequest true "Password reset request"
// @Success 204
// @Router /auth/password-reset [post]
func (app *application) requestPasswordResetHandler(w http.ResponseWriter, r *http.Request) {
	var input auth.PasswordResetRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validateEmail(input.Email); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}

	u, err := app.users.GetByEmail(r.Context(), input.Email)
	if err == nil {
		token, err := app.auth.CreatePasswordReset(r.Context(), u.ID, 30*time.Minute)
		if err != nil {
			app.serverError(w, err)
			return
		}
		body, _ := app.emailRenderer.Render("password_reset.tmpl", map[string]string{"ResetURL": "/auth/password-reset/confirm?token=" + token})
		app.SendEmail(r.Context(), mailer.Message{To: input.Email, Subject: "Reset your password", HTML: body})
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		app.serverError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// @Summary Confirm password reset
// @Description Update a password using a valid short-lived reset token.
// @Tags auth
// @Param request body auth.PasswordResetConfirmRequest true "New password"
// @Success 204
// @Router /auth/password-reset/confirm [post]
func (app *application) confirmPasswordResetHandler(w http.ResponseWriter, r *http.Request) {
	var input auth.PasswordResetConfirmRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if input.Token == "" {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if err := validatePassword(input.NewPassword); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	hash, err := password.Hash(input.NewPassword)
	if err != nil {
		app.serverError(w, err)
		return
	}
	if err := app.auth.ResetPassword(r.Context(), input.Token, hash); errors.Is(err, auth.ErrTokenNotFound) {
		app.clientError(w, http.StatusNotFound)
		return
	} else if err != nil {
		app.serverError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// @Summary Create checkout session
// @Description Create a Stripe Checkout subscription session for a team.
// @Tags billing
// @Param request body billing.CheckoutRequest true "Checkout details"
// @Success 201 {object} billing.CheckoutResponse
// @Router /billing/checkout [post]
func (app *application) createCheckoutSessionHandler(w http.ResponseWriter, r *http.Request) {
	var input billing.CheckoutRequest
	if err := readJSON(w, r, &input); err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if input.TeamID <= 0 || input.PriceID == "" {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	u := contextGetAuthenticatedUser(r)
	if u == nil {
		app.clientError(w, http.StatusUnauthorized)
		return
	}

	t, err := app.teams.GetForUser(r.Context(), input.TeamID, u.ID)
	if errors.Is(err, team.ErrNotMember) {
		app.clientError(w, http.StatusForbidden)
		return
	}
	if err != nil {
		app.serverError(w, err)
		return
	}

	session, err := app.billing.CreateCheckoutSession(r.Context(), t.ID, t.StripeCustomerID.String, input.PriceID)
	if err != nil {
		app.serverError(w, err)
		return
	}
	if session.CustomerID != "" && !t.StripeCustomerID.Valid {
		_ = app.teams.SetStripeCustomer(r.Context(), t.ID, session.CustomerID)
	}

	writeJSON(w, http.StatusCreated, billing.CheckoutResponse{URL: session.URL})
}

// @Summary Stripe webhook
// @Description Sync subscription updates from Stripe.
// @Tags billing
// @Success 204
// @Router /webhooks/stripe [post]
func (app *application) stripeWebhookHandler(w http.ResponseWriter, r *http.Request) {
	if app.stripeWebhookSecret == "" {
		app.clientError(w, http.StatusServiceUnavailable)
		return
	}

	defer func() {
		_ = r.Body.Close()
	}()
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}
	event, err := webhook.ConstructEvent(payload, r.Header.Get("Stripe-Signature"), app.stripeWebhookSecret)
	if err != nil {
		app.clientError(w, http.StatusBadRequest)
		return
	}

	switch event.Type {
	case "customer.subscription.updated", "customer.subscription.deleted":
		var sub stripe.Subscription
		if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
			app.clientError(w, http.StatusBadRequest)
			return
		}
		plan := "free"
		if len(sub.Items.Data) > 0 && sub.Items.Data[0].Price != nil {
			if tier, ok := app.billing.Config.TierForPrice(sub.Items.Data[0].Price.ID); ok {
				plan = string(tier)
			}
		}
		status := string(sub.Status)
		if event.Type == "customer.subscription.deleted" {
			status = "canceled"
			plan = "free"
		}
		customerID := ""
		if sub.Customer != nil {
			customerID = sub.Customer.ID
		}
		if customerID != "" {
			if err := app.teams.UpdateSubscriptionByCustomer(r.Context(), customerID, plan, status); err != nil {
				app.serverError(w, err)
				return
			}
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

func (app *application) putSession(w http.ResponseWriter, r *http.Request, userID, teamID int64) error {
	token, expiresAt, err := app.sessions.Create(r.Context(), session.Data{
		"user_id": strconv.FormatInt(userID, 10),
		"team_id": strconv.FormatInt(teamID, 10),
	})
	if err != nil {
		return err
	}
	app.sessions.PutCookie(w, token, expiresAt)
	return nil
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	defer func() {
		_ = r.Body.Close()
	}()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
