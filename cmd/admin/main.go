// Command admin gives the admin role to a user: admin ana@example.com
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"crypto-exchange/internal/admin"
	"crypto-exchange/internal/platform"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv("OWNER_DATABASE_URL")); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	fmt.Println("Done. The user is an admin now.")
}

func run(ctx context.Context, args []string, databaseURL string) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("give exactly one email address")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := platform.OpenPostgres(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return admin.Grant(ctx, db, args[0])
}
