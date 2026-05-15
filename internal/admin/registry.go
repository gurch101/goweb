package admin

import (
	"context"
	"database/sql"
	"sort"
	"sync"
)

type Repository interface {
	FindAll(ctx context.Context, limit, offset int, filters map[string]string) ([]map[string]any, error)
	FindByID(ctx context.Context, id int64) (map[string]any, error)
	Create(ctx context.Context, data map[string]any) (int64, error)
	Update(ctx context.Context, id int64, data map[string]any) error
	Delete(ctx context.Context, id int64) error
	Search(ctx context.Context, query string, limit int) ([]map[string]any, error)
}

type Resource interface {
	Slug() string
	Label() string
	Table() string
	Fields() []FieldDefinition
	Repository(*sql.DB) Repository
	Inlines() []InlineDefinition
}

type InlineDefinition struct {
	ResourceSlug string
	Label        string
	FKField      string
}

type ResourceConfig struct {
	ResourceSlug  string
	ResourceLabel string
	TableName     string
	Model         any
	FieldDefs     []FieldDefinition
	RepoFactory   func(*sql.DB) Repository
	InlineDefs    []InlineDefinition
}

func (r ResourceConfig) Slug() string  { return r.ResourceSlug }
func (r ResourceConfig) Label() string { return r.ResourceLabel }
func (r ResourceConfig) Table() string { return r.TableName }
func (r ResourceConfig) Fields() []FieldDefinition {
	if len(r.FieldDefs) > 0 {
		return r.FieldDefs
	}
	return ParseStructFields(r.Model)
}
func (r ResourceConfig) Repository(db *sql.DB) Repository {
	if r.RepoFactory != nil {
		return r.RepoFactory(db)
	}
	return NewBaseRepository(db, r.TableName, r.Fields())
}
func (r ResourceConfig) Inlines() []InlineDefinition { return r.InlineDefs }

var globalRegistry = &Registry{resources: map[string]Resource{}}

type Registry struct {
	mu        sync.RWMutex
	resources map[string]Resource
}

func Register(res Resource) {
	globalRegistry.Register(res)
}

func Get(slug string) (Resource, bool) {
	return globalRegistry.Get(slug)
}

func Resources() []Resource {
	return globalRegistry.Resources()
}

func GetFields(slug string) []FieldDefinition {
	res, ok := Get(slug)
	if !ok {
		return nil
	}
	return res.Fields()
}

func ResetRegistryForTest() {
	globalRegistry = &Registry{resources: map[string]Resource{}}
}

func (r *Registry) Register(res Resource) {
	if res == nil || res.Slug() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resources[res.Slug()] = res
}

func (r *Registry) Get(slug string) (Resource, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res, ok := r.resources[slug]
	return res, ok
}

func (r *Registry) Resources() []Resource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	resources := make([]Resource, 0, len(r.resources))
	for _, res := range r.resources {
		resources = append(resources, res)
	}
	sort.Slice(resources, func(i, j int) bool {
		return resources[i].Label() < resources[j].Label()
	})
	return resources
}
