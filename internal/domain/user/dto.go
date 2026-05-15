package user

type Response struct {
	ID            int64  `json:"id" example:"1"`
	Name          string `json:"name" example:"Pat Smith"`
	Email         string `json:"email" example:"pat@example.com"`
	CurrentTeamID int64  `json:"current_team_id,omitempty" example:"1"`
	IsStaff       bool   `json:"is_staff" example:"false"`
}
