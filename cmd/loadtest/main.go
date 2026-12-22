// Command loadtest sends many orders to a running exchange and prints a report.
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"crypto-exchange/internal/loadtest"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "loadtest:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := loadtest.Config{Settle: 30 * time.Second}
	flag.StringVar(&cfg.URL, "url", "http://localhost:3000", "address of the exchange")
	flag.IntVar(&cfg.Rate, "rate", 100, "orders per second")
	flag.DurationVar(&cfg.Duration, "duration", time.Minute, "how long to send orders")
	flag.IntVar(&cfg.Users, "users", 20, "number of new users")
	flag.StringVar(&cfg.MailURL, "mail", "http://localhost:8025", "address of Mailpit, for the emails to new users")
	accounts := flag.String("accounts", "", "file with email,password lines of existing users, instead of new ones")
	allowRemote := flag.Bool("allow-remote", false, "allow another computer than this one")
	flag.Parse()
	if err := loadtest.CheckTarget(cfg.URL, *allowRemote); err != nil {
		return err
	}
	if cfg.Rate < 1 || cfg.Rate > 1000 || cfg.Users < 1 || cfg.Duration < time.Second {
		return fmt.Errorf("choose 1 to 1000 orders per second, at least one user, and at least one second")
	}
	if *accounts != "" {
		var err error
		if cfg.Accounts, err = readAccounts(*accounts); err != nil {
			return err
		}
		cfg.Users = 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Printf("%d orders per second to %s for %v\n\n", cfg.Rate, cfg.URL, cfg.Duration)
	report, err := loadtest.Run(ctx, cfg)
	if err != nil {
		return err
	}
	fmt.Print(report)
	if problems := report.Problems(); len(problems) > 0 {
		return fmt.Errorf("%v", problems)
	}
	return nil
}

func readAccounts(path string) ([]loadtest.Account, error) {
	file, err := os.Open(path) //nolint:gosec // The user of this command chooses the file.
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = 2
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read accounts: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s has no accounts", path)
	}
	accounts := make([]loadtest.Account, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, loadtest.Account{Email: row[0], Password: row[1]})
	}
	return accounts, nil
}
