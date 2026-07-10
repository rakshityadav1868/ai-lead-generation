// Command migrate applies the database schema (internal/store/migrations) to
// the PostgreSQL database configured via DATABASE_URL.
//
//	go run ./cmd/migrate
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env")

	if os.Getenv("DATABASE_URL") == "" {
		fmt.Fprintln(os.Stderr, "error: DATABASE_URL is not set. Add your Supabase connection string to .env")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	st, err := store.OpenFromEnv(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: connect: %v\n", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "error: migrate: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✓ database schema is up to date")
}
