package tgkit

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/go-telegram/bot/models"
	"github.com/maxatome/go-testdeep/td"
)

func TestNewMiniAppAndButtons(t *testing.T) {
	t.Parallel()

	app, err := NewMiniApp("https://app.example.com/telegram")
	td.Require(t).CmpNoError(err)
	td.Cmp(t, app.URL(), "https://app.example.com/telegram")

	keyboard, err := app.KeyboardButton("Open")
	td.Require(t).CmpNoError(err)
	td.Require(t).NotNil(keyboard.WebApp)
	td.Cmp(t, keyboard.WebApp.URL, app.URL())

	inline, err := app.InlineButton("Open")
	td.Require(t).CmpNoError(err)
	td.Require(t).NotNil(inline.WebApp)
	td.Cmp(t, inline.WebApp.URL, app.URL())

	query, err := app.InlineQueryButton("Create")
	td.Require(t).CmpNoError(err)
	td.Require(t).NotNil(query.WebApp)
	td.Cmp(t, query.WebApp.URL, app.URL())

	menu, err := app.MenuButton("Launch")
	td.Require(t).CmpNoError(err)
	td.Cmp(t, menu.Type, models.MenuButtonTypeWebApp)
	td.Require(t).NotNil(menu.WebApp)
	td.Cmp(t, menu.WebApp.URL, app.URL())
}

func TestNewMiniAppRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	tests := []string{
		"",
		"http://app.example.com",
		"/relative",
		"https://user:secret@app.example.com",
	}
	for _, rawURL := range tests {
		t.Run(rawURL, func(t *testing.T) {
			t.Parallel()

			_, err := NewMiniApp(rawURL)
			td.Require(t).Cmp(err, td.ErrorIs(ErrInvalidMiniApp))
		})
	}
}

func TestMiniAppButtonsRejectEmptyText(t *testing.T) {
	t.Parallel()

	app, err := NewMiniApp("https://app.example.com")
	td.Require(t).CmpNoError(err)

	_, err = app.KeyboardButton(" ")
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniApp))
	_, err = app.InlineButton("")
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniApp))
	_, err = app.InlineQueryButton("")
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniApp))
	_, err = app.MenuButton("")
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniApp))
}

func TestMiniAppSetMenuButtonRequiresBot(t *testing.T) {
	t.Parallel()

	app, err := NewMiniApp("https://app.example.com")
	td.Require(t).CmpNoError(err)

	err = app.SetMenuButton(context.Background(), nil, "Launch")
	td.Require(t).Cmp(err, td.ErrorIs(ErrMiniAppNotBound))
}

func TestMiniAppSetMenuButton(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, true)
	app, err := bot.MiniApp("https://app.example.com")
	td.Require(t).CmpNoError(err)

	err = app.SetMenuButton(context.Background(), int64(123), "Launch")
	td.Require(t).CmpNoError(err)

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/setChatMenuButton")
	td.Cmp(t, request.values.Get("chat_id"), "123")
	menuButton := request.values.Get("menu_button")
	td.CmpContains(t, menuButton, `"type":"web_app"`)
	td.CmpContains(t, menuButton, `"url":"https://app.example.com"`)
}

func TestMiniAppAnswerQuery(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, map[string]any{"inline_message_id": "inline_123"})
	app, err := bot.MiniApp("https://app.example.com")
	td.Require(t).CmpNoError(err)

	message, err := app.AnswerQuery(context.Background(), "query_123", &models.InlineQueryResultArticle{
		ID:    "result_123",
		Title: "Created",
		InputMessageContent: models.InputTextMessageContent{
			MessageText: "Created in the Mini App.",
		},
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, message.InlineMessageID, "inline_123")

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/answerWebAppQuery")
	td.Cmp(t, request.values.Get("web_app_query_id"), "query_123")
	result := request.values.Get("result")
	td.CmpContains(t, result, `"type":"article"`)
	td.CmpContains(t, result, `"message_text":"Created in the Mini App."`)
}

func TestMiniAppLink(t *testing.T) {
	t.Parallel()

	type tcase struct {
		username   string
		shortName  string
		startParam string
		mode       MiniAppMode
		want       string
		wantErr    bool
	}

	tests := map[string]tcase{
		"main app": {
			username: "@example_bot",
			want:     "https://t.me/example_bot?startapp",
		},
		"named compact app": {
			username:   "example_bot",
			shortName:  "store",
			startParam: "order 123",
			mode:       MiniAppModeCompact,
			want:       "https://t.me/example_bot/store?startapp=order+123&mode=compact",
		},
		"minimum length username": {
			username: "mybot",
			want:     "https://t.me/mybot?startapp",
		},
		"maximum length username": {
			username: strings.Repeat("a", maxBotUsernameLength-len(botUsernameSuffix)) + botUsernameSuffix,
			want: "https://t.me/" +
				strings.Repeat("a", maxBotUsernameLength-len(botUsernameSuffix)) + botUsernameSuffix + "?startapp",
		},
		"mixed-case suffix": {
			username: "ExampleBot",
			want:     "https://t.me/ExampleBot?startapp",
		},
		"invalid username character": {
			username: "bad/name",
			wantErr:  true,
		},
		"username too short": {
			username: "x",
			wantErr:  true,
		},
		"username too long": {
			username: strings.Repeat("a", maxBotUsernameLength-len(botUsernameSuffix)+1) + botUsernameSuffix,
			wantErr:  true,
		},
		"username without bot suffix": {
			username: "example_user",
			wantErr:  true,
		},
		"invalid short name": {
			username:  "example_bot",
			shortName: "bad/name",
			wantErr:   true,
		},
		"invalid mode": {
			username: "example_bot",
			mode:     MiniAppMode("full"),
			wantErr:  true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := MiniAppLink(test.username, test.shortName, test.startParam, test.mode)
			if test.wantErr {
				td.Require(t).Cmp(err, td.ErrorIs(ErrInvalidMiniApp))

				return
			}
			td.Require(t).CmpNoError(err)
			td.Cmp(t, got, test.want)
		})
	}
}

func TestMiniAppMiddlewareRejectsMissingData(t *testing.T) {
	t.Parallel()

	validator, err := NewMiniAppValidator(testBotToken, DefaultMiniAppInitDataMaxAge)
	td.Require(t).CmpNoError(err)

	called := false
	handler := validator.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	response := httptestResponse(handler, "")
	td.CmpFalse(t, called, "next handler called")
	td.Cmp(t, response.Code, http.StatusUnauthorized)
}
