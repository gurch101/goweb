package team

import (
	"database/sql"

	"github.com/gurch101/goweb/internal/admin"
)

func init() {
	admin.Register(admin.ResourceConfig{
		ResourceSlug:  "team",
		ResourceLabel: "Teams",
		TableName:     "teams",
		FieldDefs: []admin.FieldDefinition{
			{DBName: "id", Name: "ID", Label: "ID", GoType: "int64", SQLiteType: "INTEGER", PrimaryKey: true, Readonly: true},
			{DBName: "name", Name: "Name", Label: "Name", GoType: "string", SQLiteType: "TEXT", Input: "text", Required: true},
			{DBName: "slug", Name: "Slug", Label: "Slug", GoType: "string", SQLiteType: "TEXT", Input: "text", Required: true},
			{DBName: "stripe_customer_id", Name: "StripeCustomerID", Label: "Stripe Customer", GoType: "string", SQLiteType: "TEXT", Input: "text"},
			{DBName: "plan", Name: "Plan", Label: "Plan", GoType: "string", SQLiteType: "TEXT", Input: "text", Required: true},
			{DBName: "status", Name: "Status", Label: "Status", GoType: "string", SQLiteType: "TEXT", Input: "text", Required: true},
			{DBName: "created_at", Name: "CreatedAt", Label: "Created At", GoType: "time.Time", SQLiteType: "TIMESTAMP", Input: "date", Readonly: true},
			{DBName: "updated_at", Name: "UpdatedAt", Label: "Updated At", GoType: "time.Time", SQLiteType: "TIMESTAMP", Input: "date", Readonly: true},
		},
		RepoFactory: func(db *sql.DB) admin.Repository {
			return admin.NewBaseRepository(db, "teams", admin.GetFields("team"))
		},
		InlineDefs: []admin.InlineDefinition{
			{ResourceSlug: "user", Label: "Users", FKField: "current_team_id"},
		},
	})
}
