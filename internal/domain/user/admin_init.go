package user

import (
	"database/sql"

	"github.com/gurch101/goweb/internal/admin"
)

func init() {
	admin.Register(admin.ResourceConfig{
		ResourceSlug:  "user",
		ResourceLabel: "Users",
		TableName:     "users",
		FieldDefs: []admin.FieldDefinition{
			{DBName: "id", Name: "ID", Label: "ID", GoType: "int64", SQLiteType: "INTEGER", PrimaryKey: true, Readonly: true},
			{DBName: "name", Name: "Name", Label: "Name", GoType: "string", SQLiteType: "TEXT", Input: "text", Required: true},
			{DBName: "email", Name: "Email", Label: "Email", GoType: "string", SQLiteType: "TEXT", Input: "email", Required: true},
			{DBName: "current_team_id", Name: "CurrentTeamID", Label: "Current Team", GoType: "int64", SQLiteType: "INTEGER", Input: "text", ForeignKey: &admin.ForeignKeyDefinition{Table: "teams", ResourceSlug: "team", Column: "id"}},
			{DBName: "password_hash", Name: "PasswordHash", Label: "Password Hash", GoType: "string", SQLiteType: "TEXT", Hidden: true},
			{DBName: "is_staff", Name: "IsStaff", Label: "Staff", GoType: "int64", SQLiteType: "INTEGER", Input: "text"},
			{DBName: "created_at", Name: "CreatedAt", Label: "Created At", GoType: "time.Time", SQLiteType: "TIMESTAMP", Input: "date", Readonly: true},
		},
		RepoFactory: func(db *sql.DB) admin.Repository {
			return admin.NewBaseRepository(db, "users", admin.GetFields("user"))
		},
	})
}
