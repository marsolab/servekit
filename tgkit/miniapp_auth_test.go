package tgkit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maxatome/go-testdeep/td"
)

const (
	officialMiniAppBotID = int64(7342037359)
	officialMiniAppToken = "7342037359:AAHI25ES9xCOMPokpYoz-p8XVrZUdygo2J4"
	officialMiniAppData  = "user=%7B%22id%22%3A279058397%2C%22first_name%22%3A%22Vladislav%20%2B%20-%20%3F%20%5C%2F%22%2C%22last_name%22%3A%22Kibenko%22%2C%22username%22%3A%22vdkfrost%22%2C%22language_code%22%3A%22ru%22%2C%22is_premium%22%3Atrue%2C%22allows_write_to_pm%22%3Atrue%2C%22photo_url%22%3A%22https%3A%5C%2F%5C%2Ft.me%5C%2Fi%5C%2Fuserpic%5C%2F320%5C%2F4FPEE4tmP3ATHa57u6MqTDih13LTOiMoKoLDRG4PnSA.svg%22%7D&chat_instance=8134722200314281151&chat_type=private&auth_date=1733509682&signature=TYJxVcisqbWjtodPepiJ6ghziUL94-KNpG8Pau-X7oNNLNBM72APCpi_RKiUlBvcqo5L-LAxIc3dnTzcZX_PDg&hash=a433d8f9847bd6addcc563bff7cc82c89e97ea0d90c11fe5729cae6796a36d73"
)

func TestMiniAppValidatorOfficialVector(t *testing.T) {
	t.Parallel()

	validator, err := NewMiniAppValidator(officialMiniAppToken, time.Hour)
	td.Require(t).CmpNoError(err)

	now := time.Unix(1733509682, 0).Add(time.Minute)
	data, err := validator.ValidateAt(officialMiniAppData, now)
	td.Require(t).CmpNoError(err)
	td.Require(t).NotNil(data.User)
	td.Cmp(t, data.User.ID, int64(279058397))
	td.Cmp(t, data.User.FirstName, "Vladislav + - ? /")
	td.Cmp(t, data.ChatType, "private")
	td.Cmp(t, data.ChatInstance, "8134722200314281151")
}

func TestMiniAppSignatureValidatorOfficialVector(t *testing.T) {
	t.Parallel()

	validator, err := NewMiniAppSignatureValidator(
		officialMiniAppBotID,
		MiniAppEnvironmentProduction,
		time.Hour,
	)
	td.Require(t).CmpNoError(err)

	now := time.Unix(1733509682, 0).Add(time.Minute)
	data, err := validator.ValidateAt(officialMiniAppData, now)
	td.Require(t).CmpNoError(err)
	td.Require(t).NotNil(data.User)
	td.Cmp(t, data.User.Username, "vdkfrost")
}

func TestMiniAppValidatorRejectsTamperingAndStaleData(t *testing.T) {
	t.Parallel()

	validator, err := NewMiniAppValidator(officialMiniAppToken, time.Hour)
	td.Require(t).CmpNoError(err)
	authDate := time.Unix(1733509682, 0)

	type tcase struct {
		raw     string
		now     time.Time
		wantErr error
	}

	tests := map[string]tcase{
		"tampered": {
			raw:     strings.Replace(officialMiniAppData, "279058397", "279058398", 1),
			now:     authDate.Add(time.Minute),
			wantErr: ErrInvalidMiniAppInitData,
		},
		"expired": {
			raw:     officialMiniAppData,
			now:     authDate.Add(2 * time.Hour),
			wantErr: ErrExpiredMiniAppInitData,
		},
		"future": {
			raw:     officialMiniAppData,
			now:     authDate.Add(-time.Minute),
			wantErr: ErrFutureMiniAppInitData,
		},
		"duplicate": {
			raw:     officialMiniAppData + "&auth_date=1733509682",
			now:     authDate,
			wantErr: ErrInvalidMiniAppInitData,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := validator.ValidateAt(test.raw, test.now)
			td.Require(t).Cmp(err, td.ErrorIs(test.wantErr))
		})
	}
}

func TestMiniAppValidatorMiddleware(t *testing.T) {
	t.Parallel()

	now := time.Now().Truncate(time.Second)
	raw := signMiniAppData(t, testBotToken, url.Values{
		"auth_date":      []string{strconv.FormatInt(now.Unix(), 10)},
		"can_send_after": []string{"15"},
		"query_id":       []string{"query_123"},
		"user":           []string{`{"id":123,"first_name":"Ada"}`},
	})
	validator, err := NewMiniAppValidator(testBotToken, DefaultMiniAppInitDataMaxAge)
	td.Require(t).CmpNoError(err)

	handler := validator.Middleware(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		data, ok := MiniAppInitDataFromContext(request.Context())
		if !td.CmpTrue(t, ok, "init data in context") {
			return
		}
		td.Cmp(t, data.QueryID, "query_123")
		td.Require(t).NotNil(data.User)
		td.Cmp(t, data.User.ID, int64(123))
		td.Cmp(t, data.CanSendAfter, 15*time.Second)
		response.WriteHeader(http.StatusNoContent)
	}))

	response := httptestResponse(handler, raw)
	td.Cmp(t, response.Code, http.StatusNoContent)
}

func TestMiniAppValidatorConstructors(t *testing.T) {
	t.Parallel()

	_, err := NewMiniAppValidator("", time.Minute)
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniAppInitData))
	_, err = NewMiniAppValidator("token", 0)
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniAppInitData))
	_, err = NewMiniAppSignatureValidator(0, MiniAppEnvironmentProduction, time.Minute)
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniAppInitData))
	_, err = NewMiniAppSignatureValidator(1, MiniAppEnvironment(99), time.Minute)
	td.Cmp(t, err, td.ErrorIs(ErrInvalidMiniAppInitData))
}

func signMiniAppData(t *testing.T, token string, values url.Values) string {
	t.Helper()

	secret := hmac.New(sha256.New, []byte(webAppDataKey))
	_, err := secret.Write([]byte(token))
	td.Require(t).CmpNoError(err, "derive Mini App secret")
	digest := hmac.New(sha256.New, secret.Sum(nil))
	_, err = digest.Write([]byte(miniAppDataCheckString(values, "hash")))
	td.Require(t).CmpNoError(err, "sign Mini App data")
	values.Set("hash", hex.EncodeToString(digest.Sum(nil)))

	return values.Encode()
}

func httptestResponse(handler http.Handler, raw string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/mini-app", nil)
	if raw != "" {
		request.Header.Set(MiniAppInitDataHeader, raw)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	return response
}

func BenchmarkMiniAppDataCheckString(b *testing.B) {
	values, err := url.ParseQuery(officialMiniAppData)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		miniAppDataCheckString(values, "hash", "signature")
	}
}
