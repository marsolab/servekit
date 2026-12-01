package tgkit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	telegram "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/maxatome/go-testdeep/td"
)

func TestNew(t *testing.T) {
	t.Parallel()

	type tcase struct {
		token     string
		options   []Option
		wantError bool
		wantErrIs error
		mode      Mode
	}

	tests := map[string]tcase{
		"polling by default": {
			token:   testBotToken,
			options: []Option{WithSkipIdentityCheck()},
			mode:    ModePolling,
		},
		"webhook": {
			token:   testBotToken,
			options: []Option{WithSkipIdentityCheck(), WithWebhook("secret")},
			mode:    ModeWebhook,
		},
		"webhook mode without secret": {
			token:     testBotToken,
			options:   []Option{WithSkipIdentityCheck(), WithMode(ModeWebhook)},
			wantError: true,
			wantErrIs: ErrInvalidBotConfig,
		},
		"empty token": {
			options:   []Option{WithSkipIdentityCheck()},
			wantError: true,
		},
		"invalid mode": {
			token:     testBotToken,
			options:   []Option{WithSkipIdentityCheck(), WithMode(Mode(99))},
			wantError: true,
			wantErrIs: ErrInvalidMode,
		},
		"zero workers": {
			token:     testBotToken,
			options:   []Option{WithSkipIdentityCheck(), WithWorkers(0)},
			wantError: true,
			wantErrIs: ErrInvalidBotConfig,
		},
		"nil option": {
			token:     testBotToken,
			options:   []Option{WithSkipIdentityCheck(), nil},
			wantError: true,
			wantErrIs: ErrInvalidBotConfig,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bot, err := New(test.token, test.options...)
			if test.wantError {
				td.Require(t).CmpError(err)
				if test.wantErrIs != nil {
					td.Cmp(t, err, td.ErrorIs(test.wantErrIs))
				}

				return
			}
			td.Require(t).CmpNoError(err)
			td.Cmp(t, bot.Mode(), test.mode)
			td.CmpNotNil(t, bot.Telegram())
		})
	}
}

func TestWithWebhookValidatesSecretToken(t *testing.T) {
	t.Parallel()

	type tcase struct {
		secret    string
		wantError bool
	}

	tests := map[string]tcase{
		"minimum length": {
			secret: "a",
		},
		"maximum length": {
			secret: strings.Repeat("a", maxWebhookSecretTokenLength),
		},
		"allowed symbols": {
			secret: "AZaz09_-",
		},
		"empty": {
			wantError: true,
		},
		"too long": {
			secret:    strings.Repeat("a", maxWebhookSecretTokenLength+1),
			wantError: true,
		},
		"invalid character": {
			secret:    "secret.token",
			wantError: true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := New(testBotToken, WithSkipIdentityCheck(), WithWebhook(test.secret))
			if test.wantError {
				td.Require(t).Cmp(err, td.ErrorIs(ErrInvalidBotConfig))

				return
			}
			td.Require(t).CmpNoError(err)
		})
	}
}

func TestWebhookHandlerRejectsMissingSecret(t *testing.T) {
	t.Parallel()

	var handlerError error
	bot, err := New(
		testBotToken,
		WithSkipIdentityCheck(),
		WithWebhook("webhook-secret"),
		WithErrorHandler(func(err error) {
			handlerError = err
		}),
	)
	td.Require(t).CmpNoError(err)

	request := httptest.NewRequest(http.MethodPost, "/telegram", strings.NewReader(`{"update_id":42}`))
	response := httptest.NewRecorder()
	bot.WebhookHandler().ServeHTTP(response, request)

	td.Require(t).CmpError(handlerError)
	td.Require(t).Contains(handlerError.Error(), "invalid webhook secret token")
}

func TestBotServeWebhookDispatchesUpdate(t *testing.T) {
	t.Parallel()

	updates := make(chan int64, 1)
	bot, err := New(
		testBotToken,
		WithSkipIdentityCheck(),
		WithWebhook("webhook-secret"),
		WithDefaultHandler(func(_ context.Context, _ *telegram.Bot, update *models.Update) {
			updates <- update.ID
		}),
	)
	td.Require(t).CmpNoError(err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- bot.Serve(ctx)
	}()

	// Telegram retries a 503 while the webhook workers are starting.
	requestCtx, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	handler := bot.WebhookHandler()
	for {
		request := httptest.NewRequestWithContext(requestCtx, http.MethodPost, "/telegram", strings.NewReader(`{"update_id":42}`))
		request.Header.Set("X-Telegram-Bot-Api-Secret-Token", "webhook-secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusServiceUnavailable {
			td.Require(t).Cmp(response.Code, http.StatusOK)
			break
		}
		td.Require(t).CmpNoError(requestCtx.Err(), "webhook workers started")
		time.Sleep(time.Millisecond)
	}

	td.Require(t).Recv(updates, int64(42), time.Second, "dispatched update")

	cancel()
	td.Require(t).Recv(serveDone, td.Nil(), time.Second, "shutdown after cancellation")
}

func TestBotServePollingDispatchesUpdate(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if calls.Add(1) > 1 {
			select {
			case <-request.Context().Done():
			case <-t.Context().Done():
			}

			return
		}

		response.Header().Set("Content-Type", "application/json")
		td.CmpNoError(t, json.NewEncoder(response).Encode(map[string]any{
			"ok": true,
			"result": []map[string]any{
				{"update_id": 84},
			},
		}), "encode polling response")
	}))
	t.Cleanup(server.Close)

	updates := make(chan int64, 1)
	bot, err := New(
		testBotToken,
		WithSkipIdentityCheck(),
		WithServerURL(server.URL),
		WithHTTPClient(2*time.Second, server.Client()),
		WithDefaultHandler(func(_ context.Context, _ *telegram.Bot, update *models.Update) {
			updates <- update.ID
		}),
	)
	td.Require(t).CmpNoError(err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- bot.Serve(ctx)
	}()

	td.Require(t).Recv(updates, int64(84), time.Second, "dispatched update")

	cancel()
	td.Require(t).Recv(serveDone, td.Nil(), time.Second, "shutdown after cancellation")
}

func TestBotServeRejectsInvalidMode(t *testing.T) {
	t.Parallel()

	bot := &Bot{mode: Mode(99)}
	err := bot.Serve(context.Background())
	td.Require(t).Cmp(err, td.ErrorIs(ErrInvalidMode))
}
