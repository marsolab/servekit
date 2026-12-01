package tgkit

import (
	"context"
	"strings"
	"testing"
	"time"

	telegram "github.com/go-telegram/bot"
	"github.com/maxatome/go-testdeep/td"
)

func TestBotChannelValidatesChatID(t *testing.T) {
	t.Parallel()

	bot := &Bot{}
	type tcase struct {
		chatID  any
		wantErr bool
	}

	tests := map[string]tcase{
		"numeric":          {chatID: int64(-100123)},
		"username":         {chatID: "@channel"},
		"empty username":   {chatID: " ", wantErr: true},
		"zero numeric":     {chatID: int64(0), wantErr: true},
		"unsupported type": {chatID: 1.25, wantErr: true},
		"nil":              {wantErr: true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			channel, err := bot.Channel(test.chatID)
			if test.wantErr {
				td.Require(t).Cmp(err, td.ErrorIs(ErrInvalidChatID))

				return
			}
			td.Require(t).CmpNoError(err)
			td.Cmp(t, channel.ID(), test.chatID)
		})
	}
}

func TestChannelSendScopesMessageToChannel(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, map[string]any{"message_id": 42})
	channel, err := bot.Channel(int64(-100123))
	td.Require(t).CmpNoError(err)

	message, err := channel.Send(context.Background(), telegram.SendMessageParams{
		ChatID: "@ignored",
		Text:   "Release shipped",
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, message.ID, 42)

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/sendMessage")
	td.Cmp(t, request.values.Get("chat_id"), "-100123")
	td.Cmp(t, request.values.Get("text"), "Release shipped")
}

func TestChannelCreateSubscriptionInviteLink(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, map[string]any{"invite_link": "https://t.me/+paid"})
	channel, err := bot.Channel("@members")
	td.Require(t).CmpNoError(err)

	link, err := channel.CreateSubscriptionInviteLink(context.Background(), ChannelSubscription{
		Name:       "Gold",
		PriceStars: 250,
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, link.InviteLink, "https://t.me/+paid")

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/createChatSubscriptionInviteLink")
	wants := map[string]string{
		"chat_id":             "@members",
		"name":                "Gold",
		"subscription_period": "2592000",
		"subscription_price":  "250",
	}
	for key, want := range wants {
		td.Cmp(t, request.values.Get(key), want, key)
	}
}

func TestChannelCreateInviteLink(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, map[string]any{"invite_link": "https://t.me/+invite"})
	channel, err := bot.Channel("@members")
	td.Require(t).CmpNoError(err)
	expiresAt := time.Unix(2_000_000_000, 0)

	link, err := channel.CreateInviteLink(context.Background(), InviteLink{
		Name:        "Launch",
		ExpireAt:    expiresAt,
		MemberLimit: 100,
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, link.InviteLink, "https://t.me/+invite")

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/createChatInviteLink")
	wants := map[string]string{
		"chat_id":      "@members",
		"name":         "Launch",
		"expire_date":  "2000000000",
		"member_limit": "100",
	}
	for key, want := range wants {
		td.Cmp(t, request.values.Get(key), want, key)
	}
}

func TestInviteLinkValidate(t *testing.T) {
	t.Parallel()

	type tcase struct {
		invite  InviteLink
		wantErr bool
	}

	tests := map[string]tcase{
		"empty is valid": {},
		"expiring limited link": {
			invite: InviteLink{
				Name:        "Launch",
				ExpireAt:    time.Now().Add(time.Hour),
				MemberLimit: 100,
			},
		},
		"name too long": {
			invite:  InviteLink{Name: strings.Repeat("x", maxInviteLinkNameLength+1)},
			wantErr: true,
		},
		"limit too high": {
			invite:  InviteLink{MemberLimit: maxInviteLinkMembers + 1},
			wantErr: true,
		},
		"join request with limit": {
			invite: InviteLink{
				MemberLimit:        10,
				CreatesJoinRequest: true,
			},
			wantErr: true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := test.invite.validate()
			if test.wantErr {
				td.Cmp(t, err, td.ErrorIs(ErrInvalidInviteLink))
			} else {
				td.CmpNoError(t, err)
			}
		})
	}
}

func TestChannelSubscriptionValidate(t *testing.T) {
	t.Parallel()

	tests := map[string]ChannelSubscription{
		"zero":          {PriceStars: 0},
		"above maximum": {PriceStars: MaxStarsSubscriptionPrice + 1},
		"name too long": {
			Name:       strings.Repeat("x", maxInviteLinkNameLength+1),
			PriceStars: 1,
		},
	}

	for name, subscription := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := subscription.validate()
			td.Require(t).Cmp(err, td.ErrorIs(ErrInvalidSubscription))
		})
	}
}

func TestCheckTelegramResultRejectsFalse(t *testing.T) {
	t.Parallel()

	err := checkTelegramResult("test operation", telegramResult(false), nil)
	td.Require(t).Cmp(err, td.ErrorIs(ErrRequestRejected))
}
