package worker

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// writes collects statements, so that all of them travel to the database in
// one message. Waiting for each answer would take longer than the work itself.
//
// It has the methods that sqlc needs, so the generated queries can fill it.
type writes struct {
	batch pgx.Batch
	// command is the one that the next statements belong to, and commands has
	// one entry for every statement. Without them, an error couldn't say where
	// it comes from.
	command  int64
	commands []int64
}

var errOnlyWrites = errors.New("a collected statement can't return rows")

// Exec only remembers the statement. Mistakes are found by send.
func (w *writes) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	w.batch.Queue(sql, args...)
	w.commands = append(w.commands, w.command)
	return pgconn.CommandTag{}, nil
}

func (w *writes) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, errOnlyWrites }

func (w *writes) QueryRow(context.Context, string, ...any) pgx.Row { return noRow{} }

type noRow struct{}

func (noRow) Scan(...any) error { return errOnlyWrites }

// send runs the statements in their order, and returns the first error.
func (w *writes) send(ctx context.Context, tx pgx.Tx) error {
	results := tx.SendBatch(ctx, &w.batch)
	for _, command := range w.commands {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("save events of command %d: %w", command, errors.Join(err, results.Close()))
		}
	}
	return results.Close()
}
