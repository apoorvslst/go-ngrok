package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/store"
)

func usage() {
	fmt.Println("tunnel-admin — Manage Go-Ngrok users and hashed API tokens")
	fmt.Println("\nUsage:")
	fmt.Println("  tunnel-admin create-user  --email <email> --dsn <postgres_dsn>")
	fmt.Println("  tunnel-admin revoke-token --id <token_id> --dsn <postgres_dsn>")
}

// tunnel-admin is kept as a separate local CLI binary (never exposed over HTTP)
// so creating users and revoking leaked API keys requires shell/SSH access to
// the server rather than relying on another public endpoint.
func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	subcmd := os.Args[1]
	// Bound admin DB calls so a typo'd host fails cleanly instead of hanging.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	switch subcmd {
	case "create-user":
		// flag.NewFlagSet isolates flags per subcommand (os.Args[2:]) so create-user
		// and revoke-token don't collide in Go's global flag registry.
		fs := flag.NewFlagSet("create-user", flag.ExitOnError)
		email := fs.String("email", "", "Developer email address")
		dsn := fs.String("dsn", os.Getenv("TUNNEL_POSTGRES_DSN"), "PostgreSQL connection string")
		_ = fs.Parse(os.Args[2:])

		if *email == "" || *dsn == "" {
			fmt.Fprintln(os.Stderr, "error: --email and --dsn (or TUNNEL_POSTGRES_DSN) are required")
			os.Exit(1)
		}

		pg, err := store.NewPostgresStore(ctx, *dsn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error connecting to postgres: %v\n", err)
			os.Exit(1)
		}
		defer pg.Close()

		rawToken, userID, err := pg.CreateUserAndToken(ctx, *email)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating user/token: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("✅ User ready: %s (id=%d)\n", *email, userID)
		fmt.Println("🔑 API Token (SAVE THIS NOW — only its SHA-256 hash is stored in Postgres):")
		fmt.Printf("   %s\n", rawToken)

	case "revoke-token":
		fs := flag.NewFlagSet("revoke-token", flag.ExitOnError)
		tokenID := fs.Int64("id", 0, "Token ID to revoke")
		dsn := fs.String("dsn", os.Getenv("TUNNEL_POSTGRES_DSN"), "PostgreSQL connection string")
		_ = fs.Parse(os.Args[2:])

		if *tokenID <= 0 || *dsn == "" {
			fmt.Fprintln(os.Stderr, "error: --id (>0) and --dsn (or TUNNEL_POSTGRES_DSN) are required")
			os.Exit(1)
		}

		pg, err := store.NewPostgresStore(ctx, *dsn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error connecting to postgres: %v\n", err)
			os.Exit(1)
		}
		defer pg.Close()

		if err := pg.RevokeToken(ctx, *tokenID); err != nil {
			fmt.Fprintf(os.Stderr, "error revoking token: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("🚫 Token id=%d revoked.\n", *tokenID)

	default:
		usage()
		os.Exit(1)
	}
}

/*
Real-world picture (the back-room key maker):

Creating developer accounts and revoking leaked API keys should not live on a
public web URL. Keeping tunnel-admin as a small standalone CLI means someone needs
direct server/SSH access to issue or kill keys. When create-user runs, it prints
the raw "tun_live_..." token once because only its one-way SHA-256 hash is saved
in Postgres.
*/
