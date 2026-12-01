package tgkit

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"
	"github.com/maxatome/go-testdeep/td"
)

func TestValidateInvoice(t *testing.T) {
	t.Parallel()

	validStars := invoiceFields{
		title:       "Pro plan",
		description: "One month of Pro access",
		payload:     "order_123",
		currency:    StarsCurrency,
		prices:      []models.LabeledPrice{{Label: "Pro", Amount: 250}},
	}
	validFiat := invoiceFields{
		title:         "T-shirt",
		description:   "Cotton T-shirt",
		payload:       "order_456",
		providerToken: "provider-token",
		currency:      "USD",
		prices: []models.LabeledPrice{
			{Label: "Item", Amount: 1000},
			{Label: "Discount", Amount: -100},
		},
		maxTipAmount:        300,
		suggestedTipAmounts: []int{100, 200},
	}

	type tcase struct {
		invoice invoiceFields
		kind    invoiceKind
		wantErr error
	}

	tests := map[string]tcase{
		"valid Stars": {invoice: validStars},
		"valid fiat":  {invoice: validFiat},
		"empty title": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) { invoice.title = "" }),
			wantErr: ErrInvalidInvoice,
		},
		"blank title": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) { invoice.title = "   " }),
			wantErr: ErrInvalidInvoice,
		},
		"long description": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) {
				invoice.description = strings.Repeat("x", maxInvoiceDescriptionLength+1)
			}),
			wantErr: ErrInvalidInvoice,
		},
		"long payload": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) {
				invoice.payload = strings.Repeat("x", maxInvoicePayloadBytes+1)
			}),
			wantErr: ErrInvalidInvoice,
		},
		"lowercase currency": {
			invoice: mutateInvoice(validFiat, func(invoice *invoiceFields) { invoice.currency = "usd" }),
			wantErr: ErrInvalidInvoice,
		},
		"non-letter currency": {
			invoice: mutateInvoice(validFiat, func(invoice *invoiceFields) { invoice.currency = "U1D" }),
			wantErr: ErrInvalidInvoice,
		},
		"fiat without provider": {
			invoice: mutateInvoice(validFiat, func(invoice *invoiceFields) { invoice.providerToken = "" }),
			wantErr: ErrInvalidInvoice,
		},
		"Stars with provider": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) { invoice.providerToken = "provider" }),
			wantErr: ErrInvalidInvoice,
		},
		"Stars with multiple prices": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) {
				invoice.prices = append(invoice.prices, models.LabeledPrice{Label: "Tax", Amount: 1})
			}),
			wantErr: ErrInvalidInvoice,
		},
		"non-positive total": {
			invoice: mutateInvoice(validFiat, func(invoice *invoiceFields) {
				invoice.prices = []models.LabeledPrice{{Label: "Free", Amount: 0}}
			}),
			wantErr: ErrInvalidInvoice,
		},
		"empty price label": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) { invoice.prices[0].Label = "" }),
			wantErr: ErrInvalidInvoice,
		},
		"Stars with tips": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) { invoice.maxTipAmount = 10 }),
			wantErr: ErrInvalidInvoice,
		},
		"unordered tips": {
			invoice: mutateInvoice(validFiat, func(invoice *invoiceFields) {
				invoice.suggestedTipAmounts = []int{200, 100}
			}),
			wantErr: ErrInvalidInvoice,
		},
		"valid subscription": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) {
				invoice.subscriptionPeriod = int(MonthlySubscriptionPeriod / time.Second)
			}),
			kind: invoiceSubscription,
		},
		"subscription must use Stars": {
			invoice: mutateInvoice(validFiat, func(invoice *invoiceFields) {
				invoice.subscriptionPeriod = int(MonthlySubscriptionPeriod / time.Second)
			}),
			kind:    invoiceSubscription,
			wantErr: ErrInvalidSubscription,
		},
		"subscription price maximum": {
			invoice: mutateInvoice(validStars, func(invoice *invoiceFields) {
				invoice.subscriptionPeriod = int(MonthlySubscriptionPeriod / time.Second)
				invoice.prices[0].Amount = MaxStarsSubscriptionPrice + 1
			}),
			kind:    invoiceSubscription,
			wantErr: ErrInvalidSubscription,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := validateInvoice(test.invoice, test.kind)
			if test.wantErr != nil {
				td.Require(t).Cmp(err, td.ErrorIs(test.wantErr))

				return
			}
			td.Require(t).CmpNoError(err)
		})
	}
}

func TestPaymentsSendInvoice(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, map[string]any{"message_id": 77})
	message, err := bot.Payments().SendInvoice(context.Background(), SendInvoiceParams{
		ChatID:      int64(123),
		Title:       "Credits",
		Description: "100 account credits",
		Payload:     "order_123",
		Currency:    StarsCurrency,
		Prices:      []LabeledPrice{{Label: "Credits", Amount: 100}},
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, message.ID, 77)

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/sendInvoice")
	td.Cmp(t, request.values.Get("currency"), StarsCurrency)
	td.Cmp(t, request.values.Get("prices"), `[{"label":"Credits","amount":100}]`)
}

func TestPaymentsCreateSubscriptionLink(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, "https://t.me/$invoice")
	link, err := bot.Payments().CreateSubscriptionLink(context.Background(), CreateInvoiceLinkParams{
		Title:       "Pro",
		Description: "Monthly Pro access",
		Payload:     "subscription_pro",
		Currency:    StarsCurrency,
		Prices:      []LabeledPrice{{Label: "Pro", Amount: 500}},
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, link, "https://t.me/$invoice")

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/createInvoiceLink")
	td.Cmp(t, request.values.Get("subscription_period"), "2592000")
}

func TestPaymentsCreateInvoiceLink(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, "https://t.me/$one-time")
	link, err := bot.Payments().CreateInvoiceLink(context.Background(), CreateInvoiceLinkParams{
		Title:         "T-shirt",
		Description:   "Cotton T-shirt",
		Payload:       "order_456",
		ProviderToken: "provider-token",
		Currency:      "USD",
		Prices:        []LabeledPrice{{Label: "T-shirt", Amount: 2500}},
	})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, link, "https://t.me/$one-time")

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/createInvoiceLink")
	td.Cmp(t, request.values.Get("provider_token"), "provider-token")
	td.Cmp(t, request.values.Get("subscription_period"), "")
}

func TestPaymentsCheckoutAndRefundOperations(t *testing.T) {
	t.Parallel()

	type tcase struct {
		call       func(*Payments) error
		path       string
		wantValues map[string]string
	}

	tests := map[string]tcase{
		"approve checkout": {
			call: func(payments *Payments) error {
				return payments.ApprovePreCheckout(context.Background(), "checkout_123")
			},
			path: "/bot" + testBotToken + "/answerPreCheckoutQuery",
			wantValues: map[string]string{
				"pre_checkout_query_id": "checkout_123",
				"ok":                    "true",
			},
		},
		"reject checkout": {
			call: func(payments *Payments) error {
				return payments.RejectPreCheckout(context.Background(), "checkout_456", "Item unavailable")
			},
			path: "/bot" + testBotToken + "/answerPreCheckoutQuery",
			wantValues: map[string]string{
				"pre_checkout_query_id": "checkout_456",
				"ok":                    "false",
				"error_message":         "Item unavailable",
			},
		},
		"refund Stars": {
			call: func(payments *Payments) error {
				return payments.RefundStars(context.Background(), 123, "charge_refund")
			},
			path: "/bot" + testBotToken + "/refundStarPayment",
			wantValues: map[string]string{
				"user_id":                    "123",
				"telegram_payment_charge_id": "charge_refund",
			},
		},
		"resume subscription": {
			call: func(payments *Payments) error {
				return payments.ResumeSubscription(context.Background(), 456, "charge_resume")
			},
			path: "/bot" + testBotToken + "/editUserStarSubscription",
			wantValues: map[string]string{
				"user_id":                    "456",
				"telegram_payment_charge_id": "charge_resume",
				"is_canceled":                "false",
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bot, requests := newTelegramTestBot(t, true)
			td.Require(t).CmpNoError(test.call(bot.Payments()))

			request := receiveTelegramRequest(t, requests)
			td.Cmp(t, request.path, test.path)
			for key, want := range test.wantValues {
				td.Cmp(t, request.values.Get(key), want, key)
			}
		})
	}
}

func TestPaymentsRejectInvalidOperationInput(t *testing.T) {
	t.Parallel()

	payments := &Payments{}
	type tcase struct {
		call    func() error
		wantErr error
	}

	tests := map[string]tcase{
		"approve without query": {
			call:    func() error { return payments.ApprovePreCheckout(context.Background(), "") },
			wantErr: ErrInvalidInvoice,
		},
		"reject without message": {
			call: func() error {
				return payments.RejectPreCheckout(context.Background(), "checkout", "")
			},
			wantErr: ErrInvalidInvoice,
		},
		"refund without user": {
			call:    func() error { return payments.RefundStars(context.Background(), 0, "charge") },
			wantErr: ErrInvalidInvoice,
		},
		"cancel without charge": {
			call:    func() error { return payments.CancelSubscription(context.Background(), 123, "") },
			wantErr: ErrInvalidSubscription,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := test.call()
			td.Require(t).Cmp(err, td.ErrorIs(test.wantErr))
		})
	}
}

func TestPaymentsManageSubscription(t *testing.T) {
	t.Parallel()

	bot, requests := newTelegramTestBot(t, true)
	err := bot.Payments().CancelSubscription(context.Background(), 123, "charge_123")
	td.Require(t).CmpNoError(err)

	request := receiveTelegramRequest(t, requests)
	td.Cmp(t, request.path, "/bot"+testBotToken+"/editUserStarSubscription")
	wants := map[string]string{
		"user_id":                    "123",
		"telegram_payment_charge_id": "charge_123",
		"is_canceled":                "true",
	}
	for key, want := range wants {
		td.Cmp(t, request.values.Get(key), want, key)
	}
}

func TestPaymentFromUpdate(t *testing.T) {
	t.Parallel()

	expiresAt := time.Now().Add(MonthlySubscriptionPeriod).Truncate(time.Second)
	type tcase struct {
		payment *models.SuccessfulPayment
		kind    PaymentKind
	}

	tests := map[string]tcase{
		"one-time": {
			payment: &models.SuccessfulPayment{TelegramPaymentChargeID: "one"},
			kind:    PaymentOneTime,
		},
		"subscription started": {
			payment: &models.SuccessfulPayment{
				TelegramPaymentChargeID:    "start",
				IsRecurring:                true,
				IsFirstRecurring:           true,
				SubscriptionExpirationDate: int(expiresAt.Unix()),
			},
			kind: PaymentSubscriptionStarted,
		},
		"subscription renewed": {
			payment: &models.SuccessfulPayment{
				TelegramPaymentChargeID: "renew",
				IsRecurring:             true,
			},
			kind: PaymentSubscriptionRenewed,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			update := &models.Update{Message: &models.Message{
				ID:                99,
				From:              &models.User{ID: 123},
				Chat:              models.Chat{ID: 456},
				SuccessfulPayment: test.payment,
			}}
			event, ok := PaymentFromUpdate(update)
			td.Require(t).True(ok)
			td.Cmp(t, event.Kind, test.kind)
			td.Cmp(t, event.UserID, int64(123))
			td.Cmp(t, event.ChatID, int64(456))
			td.Cmp(t, event.MessageID, 99)
			td.Cmp(t, event.IdempotencyKey(), test.payment.TelegramPaymentChargeID)
			if test.payment.SubscriptionExpirationDate != 0 {
				got, found := event.SubscriptionExpiresAt()
				td.CmpTrue(t, found)
				td.Cmp(t, got, td.TruncTime(expiresAt))
			}
		})
	}
}

func TestRefundFromUpdate(t *testing.T) {
	t.Parallel()

	update := &models.Update{BusinessMessage: &models.Message{
		ID:   12,
		From: &models.User{ID: 34},
		Chat: models.Chat{ID: 56},
		RefundedPayment: &models.RefundedPayment{
			TelegramPaymentChargeID: "refund_123",
		},
	}}
	event, ok := RefundFromUpdate(update)
	td.Require(t).True(ok)
	td.Cmp(t, event.Refund.TelegramPaymentChargeID, "refund_123")
}

func TestPaymentFromUpdateWithoutPayment(t *testing.T) {
	t.Parallel()

	_, ok := PaymentFromUpdate(nil)
	td.CmpFalse(t, ok)
	_, ok = RefundFromUpdate(&models.Update{})
	td.CmpFalse(t, ok)
}

func mutateInvoice(invoice invoiceFields, mutate func(*invoiceFields)) invoiceFields {
	invoice.prices = append([]models.LabeledPrice(nil), invoice.prices...)
	invoice.suggestedTipAmounts = append([]int(nil), invoice.suggestedTipAmounts...)
	mutate(&invoice)

	return invoice
}
