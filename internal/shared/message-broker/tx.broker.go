package messagebroker

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
)

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type txContextState struct {
	tx         *sql.Tx
	mu         sync.Mutex
	afterHooks []func()
}

func (s *txContextState) addAfterCommitHook(fn func()) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterHooks = append(s.afterHooks, fn)
}

func (s *txContextState) runAfterCommitHooks() {
	s.mu.Lock()
	hooks := make([]func(), len(s.afterHooks))
	copy(hooks, s.afterHooks)
	s.mu.Unlock()

	for _, fn := range hooks {
		fn()
	}
}

type txContextKey struct{}

func ExtractDBTX(ctx context.Context, fallback *sql.DB) DBTX {
	if ctx != nil {
		if state, ok := ctx.Value(txContextKey{}).(*txContextState); ok && state != nil && state.tx != nil {
			return state.tx
		}
	}
	return fallback
}

func registerAfterCommitOrRunNow(ctx context.Context, fn func()) {
	if fn == nil {
		return
	}
	if ctx != nil {
		if state, ok := ctx.Value(txContextKey{}).(*txContextState); ok && state != nil && state.tx != nil {
			state.addAfterCommitHook(fn)
			return
		}
	}
	fn()
}

func runWithinTransaction(ctx context.Context, db *sql.DB, fn func(txCtx context.Context) error) error {
	if db == nil {
		return fmt.Errorf("koneksi database belum tersedia untuk memulai transaksi")
	}

	if state, ok := ctx.Value(txContextKey{}).(*txContextState); ok && state != nil && state.tx != nil {
		return fn(ctx)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi database: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	state := &txContextState{tx: tx}
	txCtx := context.WithValue(ctx, txContextKey{}, state)

	if err := fn(txCtx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("gagal melakukan commit transaksi database: %w", err)
	}

	state.runAfterCommitHooks()
	return nil
}
