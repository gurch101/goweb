package admin

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
)

type taggedModel struct {
	ID        int64     `db:"id" admin:"label:ID;readonly"`
	Email     string    `db:"email" admin:"label:Email;input:email"`
	Body      string    `db:"body" admin:"input:markdown;hidden"`
	OwnerID   int64     `db:"owner_id" admin:"fk:users;label:Owner"`
	CreatedAt time.Time `db:"created_at" admin:"input:date"`
}

func TestParseStructFields(t *testing.T) {
	fields := ParseStructFields(taggedModel{})

	assert.Equal(t, fields[0].Label, "ID")
	assert.True(t, fields[0].Readonly)
	assert.Equal(t, fields[1].Input, "email")
	assert.True(t, fields[2].Hidden)
	assert.Equal(t, fields[3].ForeignKey.Table, "users")
	assert.Equal(t, fields[4].GoType, "time.Time")
}

func TestSQLiteTypeToGo(t *testing.T) {
	assert.Equal(t, SQLiteTypeToGo("TEXT"), "string")
	assert.Equal(t, SQLiteTypeToGo("INTEGER"), "int64")
	assert.Equal(t, SQLiteTypeToGo("DATETIME"), "time.Time")
}

func TestBaseRepositoryCRUD(t *testing.T) {
	db, err := sql.Open("sqlite", "file:admin_repo?mode=memory&cache=shared")
	assert.Nil(t, err)
	defer func() {
		_ = db.Close()
	}()
	_, err = db.ExecContext(context.Background(), `CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL, owner_id INTEGER)`)
	assert.Nil(t, err)

	repo := NewBaseRepository(db, "posts", []FieldDefinition{
		{DBName: "id", PrimaryKey: true},
		{DBName: "title", GoType: "string", SQLiteType: "TEXT"},
		{DBName: "owner_id", GoType: "int64", SQLiteType: "INTEGER"},
	})

	id, err := repo.Create(context.Background(), map[string]any{"title": "First", "owner_id": int64(7)})
	assert.Nil(t, err)
	got, err := repo.FindByID(context.Background(), id)
	assert.Nil(t, err)
	assert.Equal(t, got["title"], "First")

	err = repo.Update(context.Background(), id, map[string]any{"title": "Updated", "owner_id": int64(8)})
	assert.Nil(t, err)
	rows, err := repo.FindAll(context.Background(), 10, 0, map[string]string{"owner_id": "8"})
	assert.Nil(t, err)
	assert.Equal(t, len(rows), 1)

	err = repo.Delete(context.Background(), id)
	assert.Nil(t, err)
	rows, err = repo.FindAll(context.Background(), 10, 0, nil)
	assert.Nil(t, err)
	assert.Equal(t, len(rows), 0)
}

func TestBaseRepositoryRejectsUnsafeIdentifiers(t *testing.T) {
	db, err := sql.Open("sqlite", "file:admin_identifiers?mode=memory&cache=shared")
	assert.Nil(t, err)
	defer func() {
		_ = db.Close()
	}()

	repo := NewBaseRepository(db, `posts"; DROP TABLE users; --`, nil)
	_, err = repo.FindAll(context.Background(), 10, 0, nil)
	assert.NotNil(t, err)

	repo = NewBaseRepository(db, "posts", []FieldDefinition{{DBName: `title"; DROP TABLE users; --`}})
	_, err = repo.FindAll(context.Background(), 10, 0, nil)
	assert.NotNil(t, err)
}

func TestInspectTableAndForeignKeys(t *testing.T) {
	db, err := sql.Open("sqlite", "file:admin_schema?mode=memory&cache=shared")
	assert.Nil(t, err)
	defer func() {
		_ = db.Close()
	}()

	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL);
		CREATE TABLE posts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			created_at DATETIME,
			FOREIGN KEY (user_id) REFERENCES users(id)
		);
	`)
	assert.Nil(t, err)

	columns, err := InspectTable(context.Background(), db, "posts")
	assert.Nil(t, err)
	assert.Equal(t, columns[0].Name, "id")
	assert.True(t, columns[0].PrimaryKey)
	assert.Equal(t, columns[2].GoType, "string")
	assert.Equal(t, columns[3].GoType, "time.Time")

	keys, err := InspectForeignKeys(context.Background(), db, "posts")
	assert.Nil(t, err)
	assert.Equal(t, len(keys), 1)
	assert.Equal(t, keys[0].From, "user_id")
	assert.Equal(t, keys[0].ToTable, "users")

	_, err = InspectTable(context.Background(), db, `posts"; DROP TABLE users; --`)
	assert.NotNil(t, err)
	_, err = InspectForeignKeys(context.Background(), db, `posts"; DROP TABLE users; --`)
	assert.NotNil(t, err)
}

func TestRegistryAndResourceConfig(t *testing.T) {
	ResetRegistryForTest()
	t.Cleanup(ResetRegistryForTest)

	res := ResourceConfig{
		ResourceSlug:  "post",
		ResourceLabel: "Posts",
		TableName:     "posts",
		Model:         taggedModel{},
		InlineDefs:    []InlineDefinition{{ResourceSlug: "comment", Label: "Comments", FKField: "post_id"}},
	}
	Register(res)

	got, ok := Get("post")
	assert.True(t, ok)
	assert.Equal(t, got.Slug(), "post")
	assert.Equal(t, got.Label(), "Posts")
	assert.Equal(t, got.Table(), "posts")
	assert.Equal(t, len(got.Fields()), 5)
	assert.Equal(t, len(got.Inlines()), 1)
	assert.Equal(t, len(Resources()), 1)
	assert.Equal(t, GetFields("post")[1].DBName, "email")

	_, ok = Get("missing")
	assert.False(t, ok)
}

func TestBaseRepositorySearch(t *testing.T) {
	db, err := sql.Open("sqlite", "file:admin_search?mode=memory&cache=shared")
	assert.Nil(t, err)
	defer func() {
		_ = db.Close()
	}()
	_, err = db.ExecContext(context.Background(), `CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL, hidden TEXT)`)
	assert.Nil(t, err)

	repo := NewBaseRepository(db, "posts", []FieldDefinition{
		{DBName: "id", PrimaryKey: true},
		{DBName: "title", GoType: "string", SQLiteType: "TEXT"},
		{DBName: "hidden", GoType: "string", SQLiteType: "TEXT", Hidden: true},
	})
	_, err = repo.Create(context.Background(), map[string]any{"title": "Alpha"})
	assert.Nil(t, err)
	_, err = repo.Create(context.Background(), map[string]any{"title": "Beta"})
	assert.Nil(t, err)

	rows, err := repo.Search(context.Background(), "Al", 20)
	assert.Nil(t, err)
	assert.Equal(t, len(rows), 1)
	assert.Equal(t, rows[0]["label"], "Alpha")
}

func TestFormDataValidatesAndConvertsFields(t *testing.T) {
	fields := []FieldDefinition{
		{DBName: "id", Label: "ID", PrimaryKey: true},
		{DBName: "title", Label: "Title", GoType: "string", Required: true},
		{DBName: "owner_id", Label: "Owner", GoType: "int64"},
		{DBName: "secret", Label: "Secret", Hidden: true},
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/posts", strings.NewReader("title=First&owner_id=7&secret=nope"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	err := req.ParseForm()
	assert.Nil(t, err)

	data, err := formData(fields, req)
	assert.Nil(t, err)
	assert.Equal(t, data["title"], "First")
	assert.Equal(t, data["owner_id"].(int64), int64(7))
	_, ok := data["secret"]
	assert.False(t, ok)

	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/posts", strings.NewReader("owner_id=bad"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	err = req.ParseForm()
	assert.Nil(t, err)
	_, err = formData(fields, req)
	assert.NotNil(t, err)
}

func TestEngineRoutes(t *testing.T) {
	ResetRegistryForTest()
	t.Cleanup(ResetRegistryForTest)

	db, err := sql.Open("sqlite", "file:admin_engine?mode=memory&cache=shared")
	assert.Nil(t, err)
	defer func() {
		_ = db.Close()
	}()
	_, err = db.ExecContext(context.Background(), `CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL, owner_id INTEGER)`)
	assert.Nil(t, err)

	Register(ResourceConfig{
		ResourceSlug:  "post",
		ResourceLabel: "Posts",
		TableName:     "posts",
		FieldDefs: []FieldDefinition{
			{DBName: "id", Name: "ID", Label: "ID", GoType: "int64", PrimaryKey: true, Readonly: true},
			{DBName: "title", Name: "Title", Label: "Title", GoType: "string", Input: "text", Required: true},
			{DBName: "owner_id", Name: "OwnerID", Label: "Owner", GoType: "int64", Input: "text"},
		},
	})
	engine := Engine{DB: db}

	assertStatus(t, engine, http.MethodGet, "/admin", nil, http.StatusOK)
	assertStatus(t, engine, http.MethodGet, "/admin/post/new", nil, http.StatusOK)

	createBody := url.Values{"title": {"First"}, "owner_id": {"7"}}.Encode()
	rr := assertStatus(t, engine, http.MethodPost, "/admin/post", strings.NewReader(createBody), http.StatusSeeOther)
	assert.Equal(t, rr.Header().Get("Location"), "/admin/post/1")

	rr = assertStatus(t, engine, http.MethodGet, "/admin/post", nil, http.StatusOK)
	assert.True(t, strings.Contains(rr.Body.String(), "First"))

	rr = assertStatus(t, engine, http.MethodGet, "/admin/post/1", nil, http.StatusOK)
	assert.True(t, strings.Contains(rr.Body.String(), "First"))

	updateBody := url.Values{"title": {"Updated"}, "owner_id": {"8"}}.Encode()
	rr = assertStatus(t, engine, http.MethodPost, "/admin/post/1", strings.NewReader(updateBody), http.StatusSeeOther)
	assert.Equal(t, rr.Header().Get("Location"), "/admin/post/1")

	rr = assertStatus(t, engine, http.MethodGet, "/admin/post/search?q=Upd", nil, http.StatusOK)
	assert.True(t, strings.Contains(rr.Body.String(), "Updated"))

	assertStatus(t, engine, http.MethodPost, "/admin/post/1/delete", strings.NewReader(""), http.StatusSeeOther)
	assertStatus(t, engine, http.MethodGet, "/admin/missing", nil, http.StatusNotFound)
	assertStatus(t, engine, http.MethodPut, "/admin/post", nil, http.StatusMethodNotAllowed)
}

func assertStatus(t *testing.T, handler http.Handler, method, target string, body *strings.Reader, want int) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		reader = body
	}
	req := httptest.NewRequestWithContext(context.Background(), method, target, reader)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	assert.Equal(t, rr.Code, want)
	return rr
}
