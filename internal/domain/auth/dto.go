package auth

type RegisterRequest struct {
	Name     string `json:"name" example:"Pat Smith"`
	Email    string `json:"email" example:"pat@example.com"`
	Password string `json:"password" example:"correct horse battery staple"`
	TeamName string `json:"team_name" example:"Acme Corp"`
	TeamSlug string `json:"team_slug" example:"acme"`
}

type LoginRequest struct {
	Email    string `json:"email" example:"pat@example.com"`
	Password string `json:"password" example:"correct horse battery staple"`
}

type InviteRequest struct {
	Email string `json:"email" example:"teammate@example.com"`
	Role  string `json:"role" example:"member"`
}

type PasswordResetRequest struct {
	Email string `json:"email" example:"pat@example.com"`
}

type PasswordResetConfirmRequest struct {
	Token       string `json:"token" example:"2NtJ4r..."`
	NewPassword string `json:"new_password" example:"new correct horse battery staple"`
}

type TokenResponse struct {
	Token string `json:"token" example:"2NtJ4r..."`
}
