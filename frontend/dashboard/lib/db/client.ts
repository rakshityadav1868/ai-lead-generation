
// Database client — the dashboard's single connection point to PostgreSQL
// (Supabase). Server-side only: UI components never import this; they go
// through lib/api → repositories → here.

import fs from "fs";
import path from "path";
import postgres from "postgres";

let sql: ReturnType<typeof postgres> | null = null;

if (process.env.NODE_ENV !== "production") {
  if (!(globalThis as any).postgresSql) {
    (globalThis as any).postgresSql = null;
  }
  sql = (globalThis as any).postgresSql;
}

// Resolves DATABASE_URL from the process env or, in development, from the
// pipeline root .env (the dashboard lives at <root>/frontend/dashboard).
function resolveDatabaseUrl(): string | null {
  if (process.env.DATABASE_URL) return process.env.DATABASE_URL;

  const candidates = [
    path.join(process.cwd(), ".env"),
    path.join(process.cwd(), "..", ".env"),
    path.join(process.cwd(), "..", "..", ".env"),
  ];
  for (const file of candidates) {
    if (!fs.existsSync(file)) continue;
    try {
      const content = fs.readFileSync(file, "utf-8");
      for (const line of content.split("\n")) {
        const trimmed = line.trim();
        if (!trimmed.startsWith("DATABASE_URL=")) continue;
        let value = trimmed.slice("DATABASE_URL=".length).trim();
        if (
          (value.startsWith('"') && value.endsWith('"')) ||
          (value.startsWith("'") && value.endsWith("'"))
        ) {
          value = value.slice(1, -1);
        }
        if (value) return value;
      }
    } catch {
      // unreadable file — try the next candidate
    }
  }
  return null;
}

export function isDatabaseConfigured(): boolean {
  return resolveDatabaseUrl() !== null;
}

// Returns the shared postgres client, creating it on first use.
// Throws with a setup hint when DATABASE_URL is missing.
export function getSql(): ReturnType<typeof postgres> {
  if (sql) return sql;
  const url = resolveDatabaseUrl();
  if (!url) {
    throw new Error(
      "DATABASE_URL is not set. Add your Supabase connection string to the project .env and run `go run ./cmd/migrate`."
    );
  }
  const instance = postgres(url, {
    max: 5,
    idle_timeout: 30,
    connect_timeout: 10,
    prepare: false, // Supabase transaction-mode pooling (pgbouncer) compatibility
  });
  if (process.env.NODE_ENV !== "production") {
    (globalThis as any).postgresSql = instance;
  }
  sql = instance;
  return sql;
}
