package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
)

type Engine struct {
	DB *sql.DB
}

type pageData struct {
	Resources []Resource
	Resource  Resource
	Fields    []FieldDefinition
	Rows      []map[string]any
	Record    map[string]any
	Inlines   []inlineData
	Error     string
}

type inlineData struct {
	Definition InlineDefinition
	Resource   Resource
	Fields     []FieldDefinition
	Rows       []map[string]any
}

func (e Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin"), "/")
	if path == "" {
		e.dashboard(w, r)
		return
	}

	parts := strings.Split(path, "/")
	res, ok := Get(parts[0])
	if !ok {
		http.NotFound(w, r)
		return
	}

	if len(parts) > 1 && parts[1] == "search" {
		e.search(w, r, res)
		return
	}

	switch r.Method {
	case http.MethodGet:
		e.get(w, r, res, parts)
	case http.MethodPost:
		e.post(w, r, res, parts)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
	}
}

func (e Engine) dashboard(w http.ResponseWriter, r *http.Request) {
	e.render(w, pageData{Resources: Resources()})
}

func (e Engine) get(w http.ResponseWriter, r *http.Request, res Resource, parts []string) {
	repo := res.Repository(e.DB)
	if len(parts) == 1 {
		filters := map[string]string{}
		for key, value := range r.URL.Query() {
			if len(value) > 0 {
				filters[key] = value[0]
			}
		}
		rows, err := repo.FindAll(r.Context(), 50, 0, filters)
		if err != nil {
			e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Error: err.Error()})
			return
		}
		e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Rows: rows})
		return
	}
	if parts[1] == "new" {
		e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Record: map[string]any{}})
		return
	}

	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	record, err := repo.FindByID(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Error: err.Error()})
		return
	}

	e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Record: record, Inlines: e.loadInlines(r.Context(), res, id)})
}

func (e Engine) post(w http.ResponseWriter, r *http.Request, res Resource, parts []string) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer func() {
		_ = r.Body.Close()
	}()
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	repo := res.Repository(e.DB)

	if len(parts) > 2 && parts[2] == "delete" {
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := repo.Delete(r.Context(), id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/admin/"+res.Slug(), http.StatusSeeOther)
		return
	}

	data, err := formData(res.Fields(), r)
	if err != nil {
		e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Record: data, Error: err.Error()})
		return
	}
	if len(parts) > 1 && parts[1] != "new" {
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := repo.Update(r.Context(), id, data); err != nil {
			e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Record: data, Error: err.Error()})
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/admin/%s/%d", res.Slug(), id), http.StatusSeeOther)
		return
	}

	id, err := repo.Create(r.Context(), data)
	if err != nil {
		e.render(w, pageData{Resources: Resources(), Resource: res, Fields: res.Fields(), Record: data, Error: err.Error()})
		return
	}
	if r.Header.Get("Accept") == "application/json" {
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/%s/%d", res.Slug(), id), http.StatusSeeOther)
}

func (e Engine) search(w http.ResponseWriter, r *http.Request, res Resource) {
	rows, err := res.Repository(e.DB).Search(r.Context(), r.URL.Query().Get("q"), 20)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (e Engine) loadInlines(ctx context.Context, res Resource, id int64) []inlineData {
	var out []inlineData
	for _, inline := range res.Inlines() {
		inlineResource, ok := Get(inline.ResourceSlug)
		if !ok {
			continue
		}
		rows, err := inlineResource.Repository(e.DB).FindAll(ctx, 25, 0, map[string]string{inline.FKField: strconv.FormatInt(id, 10)})
		if err != nil {
			continue
		}
		out = append(out, inlineData{Definition: inline, Resource: inlineResource, Fields: inlineResource.Fields(), Rows: rows})
	}
	return out
}

func formData(fields []FieldDefinition, r *http.Request) (map[string]any, error) {
	data := map[string]any{}
	for _, field := range fields {
		if field.PrimaryKey || field.Readonly || field.Hidden {
			continue
		}
		value := strings.TrimSpace(r.PostForm.Get(field.DBName))
		if value == "" {
			if field.Required {
				return data, fmt.Errorf("%s is required", field.Label)
			}
			data[field.DBName] = nil
			continue
		}
		switch field.GoType {
		case "int", "int64":
			v, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return data, fmt.Errorf("%s must be an integer", field.Label)
			}
			data[field.DBName] = v
		default:
			data[field.DBName] = value
		}
	}
	return data, nil
}

func (e Engine) render(w http.ResponseWriter, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := adminTemplate.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

var adminTemplate = template.Must(template.New("admin").Funcs(template.FuncMap{
	"value": func(row map[string]any, key string) any {
		if row == nil {
			return ""
		}
		return row[key]
	},
	"resourceForFK": func(field FieldDefinition) string {
		if field.ForeignKey == nil {
			return ""
		}
		if field.ForeignKey.ResourceSlug != "" {
			return field.ForeignKey.ResourceSlug
		}
		return singularSlug(field.ForeignKey.Table)
	},
}).Parse(adminHTML))

const adminHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Admin</title>
<style>
body{margin:0;font:14px/1.4 system-ui,-apple-system,Segoe UI,sans-serif;color:#1f2937;background:#f8fafc}
.shell{display:grid;grid-template-columns:220px 1fr;min-height:100vh}.side{background:#111827;color:white;padding:18px}.side a{display:block;color:#e5e7eb;text-decoration:none;padding:8px;border-radius:6px}.side a:hover{background:#374151}
.main{padding:24px;max-width:1180px}.bar{display:flex;align-items:center;justify-content:space-between;margin-bottom:18px}.button,button{background:#2563eb;color:white;border:0;border-radius:6px;padding:8px 11px;text-decoration:none;cursor:pointer}.danger{background:#b91c1c}
table{width:100%;border-collapse:collapse;background:white;border:1px solid #d1d5db}th,td{text-align:left;border-bottom:1px solid #e5e7eb;padding:9px}th{background:#f3f4f6}
form{background:white;border:1px solid #d1d5db;padding:16px;max-width:760px}.field{display:grid;gap:5px;margin-bottom:12px}label{font-weight:600}input,textarea{font:inherit;padding:8px;border:1px solid #9ca3af;border-radius:6px}textarea{min-height:150px}.muted{color:#6b7280}.error{background:#fee2e2;color:#7f1d1d;padding:10px;margin-bottom:12px}.fk-row{display:flex;gap:6px}.fk-row input{flex:1}.modal{display:none;position:fixed;inset:0;background:rgb(0 0 0 / .45);align-items:center;justify-content:center}.modal.open{display:flex}.modal>div{background:white;padding:18px;min-width:min(620px,90vw)}
@media(max-width:760px){.shell{grid-template-columns:1fr}.side{position:static}.main{padding:14px;overflow:auto}}
</style>
</head>
<body>
<div class="shell">
<aside class="side"><h2>Admin</h2><a href="/admin">Dashboard</a>{{range .Resources}}<a href="/admin/{{.Slug}}">{{.Label}}</a>{{end}}</aside>
<main class="main">
{{if .Error}}<div class="error">{{.Error}}</div>{{end}}
{{if not .Resource}}
<h1>Dashboard</h1><p class="muted">Registered resources</p><table><tbody>{{range .Resources}}<tr><td><a href="/admin/{{.Slug}}">{{.Label}}</a></td><td>{{.Table}}</td></tr>{{end}}</tbody></table>
{{else if .Rows}}
<div class="bar"><h1>{{.Resource.Label}}</h1><a class="button" href="/admin/{{.Resource.Slug}}/new">New</a></div>
<table><thead><tr>{{range .Fields}}{{if not .Hidden}}<th>{{.Label}}</th>{{end}}{{end}}<th></th></tr></thead><tbody>{{range .Rows}}{{$row := .}}<tr>{{range $.Fields}}{{if not .Hidden}}<td>{{value $row .DBName}}</td>{{end}}{{end}}<td><a href="/admin/{{$.Resource.Slug}}/{{value $row "id"}}">Edit</a></td></tr>{{end}}</tbody></table>
{{else}}
<div class="bar"><h1>{{.Resource.Label}}</h1>{{with value .Record "id"}}<form method="post" action="/admin/{{$.Resource.Slug}}/{{.}}/delete" style="background:transparent;border:0;padding:0"><button class="danger">Delete</button></form>{{end}}</div>
<form method="post">
{{range .Fields}}{{if and (not .Hidden) (not .PrimaryKey)}}
<div class="field"><label for="{{.DBName}}">{{.Label}}</label>
{{if .ForeignKey}}<div class="fk-row"><input id="{{.DBName}}" name="{{.DBName}}" value="{{value $.Record .DBName}}" data-fk="{{resourceForFK .}}" list="{{.DBName}}-options" {{if .Required}}required{{end}}><datalist id="{{.DBName}}-options"></datalist><button type="button" data-add="{{resourceForFK .}}">+</button></div>
{{else if eq .Input "markdown"}}<textarea id="{{.DBName}}" name="{{.DBName}}" {{if .Required}}required{{end}}>{{value $.Record .DBName}}</textarea>
{{else}}<input id="{{.DBName}}" name="{{.DBName}}" type="{{.Input}}" value="{{value $.Record .DBName}}" {{if .Required}}required{{end}} {{if .Readonly}}readonly{{end}}>{{end}}
</div>{{end}}{{end}}
<button>Save</button>
</form>
{{range .Inlines}}<h2>{{.Definition.Label}}</h2><table><thead><tr>{{range .Fields}}{{if not .Hidden}}<th>{{.Label}}</th>{{end}}{{end}}</tr></thead><tbody>{{range .Rows}}{{$row := .}}<tr>{{range $.Fields}}{{if not .Hidden}}<td>{{value $row .DBName}}</td>{{end}}{{end}}</tr>{{end}}</tbody></table>{{end}}
{{end}}
</main></div>
<div class="modal" id="add-modal"><div><button type="button" id="close-modal">Close</button><div id="modal-body"></div></div></div>
<script>
document.querySelectorAll("[data-fk]").forEach(function(input){
 let timer; input.addEventListener("input", function(){
  clearTimeout(timer); timer=setTimeout(function(){
   fetch("/admin/"+input.dataset.fk+"/search?q="+encodeURIComponent(input.value)).then(r=>r.json()).then(rows=>{
    let list=document.getElementById(input.id+"-options"); list.innerHTML="";
    rows.forEach(row=>{let o=document.createElement("option"); o.value=row.id; o.label=row.label; list.appendChild(o);});
   });
  }, 180);
 });
});
document.querySelectorAll("[data-add]").forEach(function(button){
 button.addEventListener("click", function(){
  let modal=document.getElementById("add-modal"), body=document.getElementById("modal-body");
  let target=button.parentElement.querySelector("input");
  fetch("/admin/"+button.dataset.add+"/new").then(r=>r.text()).then(html=>{
   let doc=new DOMParser().parseFromString(html,"text/html"), form=doc.querySelector("form");
   body.innerHTML=""; if(form){body.appendChild(form);}
   modal.classList.add("open");
   let modalForm=body.querySelector("form");
   if(modalForm){modalForm.addEventListener("submit", function(event){
    event.preventDefault();
    fetch("/admin/"+button.dataset.add+"/new",{method:"POST",headers:{"Accept":"application/json"},body:new FormData(modalForm)}).then(r=>r.json()).then(row=>{
     target.value=row.id; modal.classList.remove("open");
    });
   });}
  });
 });
});
document.getElementById("close-modal").addEventListener("click", function(){document.getElementById("add-modal").classList.remove("open");});
</script>
</body></html>`
