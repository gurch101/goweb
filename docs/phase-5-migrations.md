# Phase 5: Database Schema Migrations

## Embedded Migrations

Migration files live in `migrations` and are embedded into the binary. Names must match:

```text
0001_initial_schema.up.sql
0001_initial_schema.down.sql
```

The runner discovers `.up.sql` files, extracts numeric versions, and sorts numerically.

## Running Migrations

Apply pending migrations and exit:

```sh
go run ./cmd/web -dsn=./tmp/goweb.db -migrate=up
```

Dry run:

```sh
go run ./cmd/web -dsn=./tmp/goweb.db -migrate=up -migrate-dry-run
```

Each migration runs in a transaction. The version is inserted into `schema_migrations` inside the same transaction.

## Startup Guard

Normal app startup calls `ValidateSchema()`. If embedded migrations are pending, the app logs an error and exits instead of starting against an out-of-date database.

## Creating Migrations

Create a timestamped `.up.sql` and `.down.sql` pair:

```sh
make migration-create name=create_widgets
```

Migration files are embedded in the binary and covered by startup schema validation.
