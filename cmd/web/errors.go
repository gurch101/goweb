package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
)

type problemDetails struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func (app *application) serverError(w http.ResponseWriter, err error) {
	file, line := caller(1)
	app.logger.Error("server error", "error", err, "file", file, "line", line, "trace", string(debug.Stack()))
	app.problem(w, http.StatusInternalServerError, "Internal Server Error", "The server encountered a problem and could not process your request.")
}

func (app *application) clientError(w http.ResponseWriter, status int) {
	title := http.StatusText(status)
	if title == "" || status < 400 || status > 499 {
		status = http.StatusBadRequest
		title = http.StatusText(status)
	}
	app.problem(w, status, title, "")
}

func (app *application) notFound(w http.ResponseWriter) {
	app.clientError(w, http.StatusNotFound)
}

func (app *application) problem(w http.ResponseWriter, status int, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)

	body := problemDetails{
		Type:   fmt.Sprintf("https://httpstatuses.com/%d", status),
		Title:  title,
		Status: status,
		Detail: detail,
	}

	if err := json.NewEncoder(w).Encode(body); err != nil {
		app.logger.Error("write problem response", "error", err)
	}
}

func caller(skip int) (string, int) {
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return "unknown", 0
	}
	return file, line
}
