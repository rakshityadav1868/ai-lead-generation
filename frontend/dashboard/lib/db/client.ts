// Database client - the dashboard's single connection point to PostgreSQL
// (Supabase). Server-side only: UI components never import this; they go
// through lib/api → repositories → here.
//
// Vercel serverless + Supabase session pooler only allows ~15 clients TOTAL
// across every lambda. Each isolate must use max:1 and a process-wide
// singleton, or we hit EMAXCONNSESSION (500s on /onboarding, /agents, …).

import fs from "fs";
import path from "path";
import postgres from "postgres";

type Sql = ReturnType<typeof postgres>;

const globalForDb = globalThis as unknown as {
  postgresSql?: Sql | null;
};

let sql: Sql | null = globalForDb.postgresSql ?? null;

const isServerless =
  process.env.VERCEL === "1" ||
  process.env.AWS_LAMBDA_FUNCTION_NAME != null ||
  process.env.NEXT_RUNTIME === "nodejs";

// Resolves DATABASE_URL from the process env or, in development, from the
// pipeline root .env (the dashboard lives at <root>/frontend/dashboard).
function resolveDatabaseUrl(): string | null {
  // Prefer explicit pooled URL on serverless (transaction mode, port 6543).
  const pooled =
    process.env.DATABASE_POOLER_URL ||
    process.env.DATABASE_URL_POOLED ||
    process.env.POSTGRES_URL ||
    process.env.POSTGRES_PRISMA_URL;
  if (pooled) return preferTransactionPooler(pooled);

  if (process.env.DATABASE_URL) {
    return preferTransactionPooler(process.env.DATABASE_URL);
  }

  if (process.env.NODE_ENV === "production") {
    return null;
  }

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
        if (value) return preferTransactionPooler(value);
      }
    } catch {
      // unreadable file - try the next candidate
    }
  }
  return null;
}

/**
 * Supabase session-mode pooler (*.pooler.supabase.com:5432) caps ~15 clients
 * and is wrong for serverless. Transaction mode (:6543) multiplexes better.
 * Direct db.*.supabase.co is left alone (local / long-lived backends).
 */
function preferTransactionPooler(url: string): string {
  try {
    const u = new URL(url);
    const host = u.hostname.toLowerCase();
    const port = u.port || "5432";

    // Already transaction pooler.
    if (host.includes("pooler.supabase.com") && port === "6543") {
      return ensurePgBouncerParam(url);
    }

    // Session pooler → switch to transaction mode on same host.
    if (host.includes("pooler.supabase.com") && (port === "5432" || port === "")) {
      u.port = "6543";
      return ensurePgBouncerParam(u.toString());
    }

    return url;
  } catch {
    return url;
  }
}

function ensurePgBouncerParam(url: string): string {
  try {
    const u = new URL(url);
    // Helps some drivers; postgres.js uses prepare:false separately.
    if (!u.searchParams.has("pgbouncer")) {
      u.searchParams.set("pgbouncer", "true");
    }
    return u.toString();
  } catch {
    return url;
  }
}

export function isDatabaseConfigured(): boolean {
  return resolveDatabaseUrl() !== null;
}

// Returns the shared postgres client, creating it on first use.
// Throws with a setup hint when DATABASE_URL is missing.
export function getSql(): Sql {
  if (sql) return sql;
  if (globalForDb.postgresSql) {
    sql = globalForDb.postgresSql;
    return sql;
  }

  const url = resolveDatabaseUrl();
  if (!url) {
    throw new Error(
      "DATABASE_URL is not set. Add your Supabase connection string (prefer transaction pooler :6543) to the project .env and run `go run ./cmd/migrate`.",
    );
  }

  // Serverless: small pool so Promise.all of ~10 reads can run in parallel
  // (max:1 serialized every query → multi-second pages). Still capped low
  // vs Supabase session pool (~15 total across ALL lambdas).
  // Prefer transaction pooler :6543 on Vercel (see preferTransactionPooler).
  const defaultMax = isServerless ? 3 : 5;
  const max = Number(process.env.PG_POOL_MAX || defaultMax);
  const instance = postgres(url, {
    max: Math.max(1, Math.min(max, isServerless ? 4 : 8)),
    // Release slots quickly so session poolers do not hold dead lambdas.
    idle_timeout: isServerless ? 10 : 20,
    max_lifetime: isServerless ? 60 * 10 : 60 * 30,
    connect_timeout: 10,
    prepare: false, // required for Supabase transaction-mode / pgbouncer
    connection: {
      application_name: isServerless ? "scout-dashboard-vercel" : "scout-dashboard",
    },
    onnotice: () => {
      // swallow DDL "already exists" notices during ensure-schema paths
    },
  });

  globalForDb.postgresSql = instance;
  sql = instance;
  return sql;
}
