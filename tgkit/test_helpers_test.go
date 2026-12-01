package tgkit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/maxatome/go-testdeep/td"
)

const testBotToken = "123456:test-token"

type telegramRequest struct {
	path   string
	values url.Values
	err    error
}

func newTelegramTestBot(t *testing.T, result any, options ...Option) (*Bot, <-chan telegramRequest) {
	t.Helper()

	requests := make(chan telegramRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		err := request.ParseMultipartForm(1 << 20)
		requests <- telegramRequest{
			path:   request.URL.Path,
			values: request.Form,
			err:    err,
		}

		response.Header().Set("Content-Type", "application/json")
		td.CmpNoError(t, json.NewEncoder(response).Encode(map[string]any{
			"ok":     true,
			"result": result,
		}), "encode Telegram test response")
	}))
	t.Cleanup(server.Close)

	botOptions := []Option{
		WithServerURL(server.URL),
		WithHTTPClient(time.Second, server.Client()),
		WithSkipIdentityCheck(),
	}
	botOptions = append(botOptions, options...)

	bot, err := New(testBotToken, botOptions...)
	td.Require(t).CmpNoError(err)

	return bot, requests
}

func receiveTelegramRequest(t *testing.T, requests <-chan telegramRequest) telegramRequest {
	t.Helper()

	var request telegramRequest
	td.Require(t).Recv(requests, td.Catch(&request, td.Ignore()), time.Second, "Telegram request")
	td.Require(t).CmpNoError(request.err, "parse Telegram request")
	return request
}
