// Command worker sends emails and saves the engine's events.
package main

import (
	"context"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/worker"
)

func main() { platform.Main("worker", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	databaseURL := s.Settings.Required("DATABASE_URL")
	brokers := s.Settings.Required("KAFKA_BROKERS")
	topics := platform.NewTopics(s.Settings.Optional("TOPIC_PREFIX"))
	engineAddr := s.Settings.Addr("ENGINE_ADDR")
	token := s.Settings.Required("SERVICE_TOKEN")
	publicURL := s.Settings.Origin("PUBLIC_URL")
	mail := worker.SMTP{
		Addr:     s.Settings.Addr("SMTP_ADDR"),
		From:     s.Settings.Required("EMAIL_FROM"),
		Username: s.Settings.Optional("SMTP_USERNAME"),
		Password: s.Settings.Optional("SMTP_PASSWORD"),
	}
	if err := s.Settings.Err(); err != nil {
		return nil, err
	}

	db, err := platform.OpenPostgres(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	engineConn, err := platform.DialGRPC(engineAddr, token)
	if err != nil {
		db.Close()
		return nil, err
	}
	emails := worker.NewEmailSender(db, mail, publicURL, s.Log, s.Metrics)
	s.Group.Go(func() error { return emails.Run(ctx) })
	events := worker.NewEventSaver(db, brokers, topics, s.Log, s.Tracer, s.Metrics)
	s.Group.Go(func() error { return events.Run(ctx) })
	checks := worker.NewReconciler(db, exchangev1.NewEngineQueryServiceClient(engineConn), s.Log, s.Metrics)
	s.Group.Go(func() error { return checks.Run(ctx) })
	return func() {
		_ = engineConn.Close()
		db.Close()
	}, nil
}
