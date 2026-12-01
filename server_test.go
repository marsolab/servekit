package servekit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/maxatome/go-testdeep/td"
)

// mockListener implements the Listener interface for testing.
type mockListener struct {
	serveFunc func(ctx context.Context) error
	name      string
}

func (m *mockListener) Serve(ctx context.Context) error {
	if m.serveFunc != nil {
		return m.serveFunc(ctx)
	}
	<-ctx.Done()
	return nil
}

func TestServer_GracefulShutdown(t *testing.T) {
	logger := slog.Default()
	server := NewServer(logger)

	started := make(chan struct{}, 1)
	mockListener := &mockListener{
		name: "test-listener",
		serveFunc: func(ctx context.Context) error {
			started <- struct{}{}
			<-ctx.Done()
			return nil
		},
	}

	server.RegisterListener("test-listener", mockListener)

	// Test graceful shutdown.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Start serving in a goroutine.
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Serve(ctx)
	}()

	td.Require(t).Recv(started, struct{}{}, time.Second, "listener started")
	cancel()

	// Wait for server to shutdown.
	td.CmpRecv(t, errCh, td.Nil(), 3*time.Second, "server shutdown")
}

func TestServer_ListenerError(t *testing.T) {
	logger := slog.Default()
	server := NewServer(logger)

	expectedError := errors.New("listener error")
	mockListener := &mockListener{
		serveFunc: func(ctx context.Context) error {
			return expectedError
		},
	}
	server.RegisterListener("failing-listener", mockListener)

	ctx := context.Background()
	err := server.Serve(ctx)

	td.Cmp(t, err, td.ErrorIs(expectedError))
}

func TestServer_MultipleListeners(t *testing.T) {
	logger := slog.Default()
	server := NewServer(logger)

	const listenerCount = 3
	started := make(chan struct{}, listenerCount)
	for i := range listenerCount {
		listener := &mockListener{
			serveFunc: func(ctx context.Context) error {
				started <- struct{}{}
				<-ctx.Done()
				return nil
			},
		}
		server.RegisterListener(fmt.Sprintf("listener-%d", i), listener)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Serve(ctx)
	}()

	for range listenerCount {
		td.Require(t).Recv(started, struct{}{}, time.Second, "listener started")
	}
	cancel()

	td.CmpRecv(t, errCh, td.Nil(), 3*time.Second, "server shutdown")
}
