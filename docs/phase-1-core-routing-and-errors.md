# Phase 1: Core Routing and Server Setup

## Application Dependencies

`cmd/web` defines an `application` struct that holds explicit dependencies:

- `logger`
- `db`
- domain models such as `users`
- `templateCache`

Handlers are methods on `application`, for example `app.home`, so they can use dependencies without globals.

## Routing and Server

`app.routes()` creates a centralized `http.ServeMux` and wraps it with middleware. `newServer()` configures:

- `ReadTimeout`: 5 seconds
- `WriteTimeout`: 10 seconds
- `IdleTimeout`: 1 minute

`serve()` listens for `SIGINT` and `SIGTERM`, then shuts down gracefully with a 30 second timeout.

## Errors

`serverError`, `clientError`, and `notFound` produce `application/problem+json` responses. Server errors log the source file, line number, error, and stack trace.
