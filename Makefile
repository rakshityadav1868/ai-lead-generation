# Single-command backend for local / production-like runs.
.PHONY: backend reset migrate watcher server

# One command: migrate, wipe orphans if no users, API server, watcher only if agent exists.
backend:
	go run ./cmd/backend

# Force wipe all pipeline data (agents, campaigns, leads, jobs).
reset:
	go run ./cmd/reset -all

# Soft wipe: only orphan rows when accounts are gone.
reset-orphans:
	go run ./cmd/reset

migrate:
	go run ./cmd/migrate

server:
	go run ./cmd/server

watcher:
	go run ./cmd/voyagerwatcher -batch
