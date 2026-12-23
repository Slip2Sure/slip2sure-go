package slip2surego

import (
	"context"
	"encoding/json"
	goerrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
)

const validateOK = `{"kind":"bank","validate_result":{"passed":false,"failed":["amount"],"receiver_index":0,"is_duplicate":null},`

// validateServer records the validate each request carried, as text.
func validateServer(t *testing.T) (*Slip2SureAPI, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			r.ParseMultipartForm(1 << 20)
			seen = append(seen, r.FormValue("validate"))
		} else {
			var body struct{ Validate json.RawMessage }
			json.NewDecoder(r.Body).Decode(&body)
			seen = append(seen, string(body.Validate))
		}
		if strings.Contains(r.URL.Path, "truemoney") {
			io.WriteString(w, validateOK+`"info":{"paid_at":"2025-01-01T10:00:00Z"}}`)
			return
		}
		io.WriteString(w, validateOK+bankOK[1:])
	}))
	t.Cleanup(srv.Close)
	return New("KEY", WithBaseURL(srv.URL)), &seen
}

func TestValidateOnEveryMethod(t *testing.T) {
	c, seen := validateServer(t)
	ctx, img := context.Background(), pngBytes(t)
	opt := Validate(model.ValidateInput{
		Amount: model.AmountAtLeast(100.5),
		MaxAge: 90 * time.Second,
		Receivers: []model.ValidateReceiver{
			{Account: "1234556780", Bank: "KBANK"},
			{PromptPay: &model.ValidatePromptPay{Value: "0881112222"}},
		},
		CheckDuplicate: true,
	})
	want := `{"amount":{"op":"gte","value":100.5},"check_duplicate":true,"max_age":1.5,` +
		`"receivers":[{"account":"1234556780","bank":"KBANK"},{"promptpay":{"value":"0881112222"}}]}`

	bank := func(r *model.Slip2SureBankSlip, err error) (*model.Slip2SureValidateResult, error) {
		if err != nil {
			return nil, err
		}
		return r.ValidateResult, nil
	}
	slip := func(r *model.Slip2SureSlip, err error) (*model.Slip2SureValidateResult, error) {
		if err != nil {
			return nil, err
		}
		return r.ValidateResult, nil
	}
	calls := map[string]func() (*model.Slip2SureValidateResult, error){
		"ScanBankSlipByPayload": func() (*model.Slip2SureValidateResult, error) { return bank(c.ScanBankSlipByPayload(ctx, "QR", opt)) },
		"ScanBankSlipByFile":    func() (*model.Slip2SureValidateResult, error) { return bank(c.ScanBankSlipByFile(ctx, img, opt)) },
		"ScanBankSlipByBase64":  func() (*model.Slip2SureValidateResult, error) { return bank(c.ScanBankSlipByBase64(ctx, "QUJD", opt)) },
		"ScanBankSlipByImage":   func() (*model.Slip2SureValidateResult, error) { return bank(c.ScanBankSlipByImage(ctx, img, opt)) },
		"ScanSlipByPayload":     func() (*model.Slip2SureValidateResult, error) { return slip(c.ScanSlipByPayload(ctx, "QR", opt)) },
		"ScanSlipByFile":        func() (*model.Slip2SureValidateResult, error) { return slip(c.ScanSlipByFile(ctx, img, opt)) },
		"ScanSlipByBase64":      func() (*model.Slip2SureValidateResult, error) { return slip(c.ScanSlipByBase64(ctx, "QUJD", opt)) },
		"ScanSlipByImage":       func() (*model.Slip2SureValidateResult, error) { return slip(c.ScanSlipByImage(ctx, img, opt)) },
		"ScanTruemoneySlip": func() (*model.Slip2SureValidateResult, error) {
			r, err := c.ScanTruemoneySlip(ctx, img, opt)
			if err != nil {
				return nil, err
			}
			return r.ValidateResult, nil
		},
	}
	for name, call := range calls {
		*seen = nil
		got, err := call()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(*seen) != 1 || (*seen)[0] != want {
			t.Errorf("%s sent %v, want %s", name, *seen, want)
		}
		if got == nil || got.Passed || !reflect.DeepEqual(got.Failed, []model.ValidateFailure{model.ValidateFailureAmount}) ||
			got.ReceiverIndex == nil || *got.ReceiverIndex != 0 || got.IsDuplicate != nil {
			t.Errorf("%s: ValidateResult = %+v", name, got)
		}
	}
}

func TestValidateConditions(t *testing.T) {
	c, seen := validateServer(t)
	ctx := context.Background()
	since := time.Date(2026, 12, 22, 14, 0, 0, 0, time.FixedZone("", 7*3600))
	var zero time.Time

	for want, input := range map[string]model.ValidateInput{
		`{"max_age":"2026-12-22T14:00:00+07:00"}`: {Since: &since},
		`{"amount":{"op":"eq","value":0}}`:        {Amount: model.AmountEqual(0)},
		// Sent for the API to refuse rather than dropped as unchecked.
		`{"receivers":[]}`: {Receivers: []model.ValidateReceiver{}},
		`{}`:               {},
	} {
		*seen = nil
		if _, err := c.ScanSlipByPayload(ctx, "QR", Validate(input)); err != nil {
			t.Fatal(err)
		}
		if (*seen)[0] != want {
			t.Errorf("sent %s, want %s", (*seen)[0], want)
		}
	}

	*seen = nil
	for name, input := range map[string]model.ValidateInput{
		"zero Since":       {Since: &zero},
		"MaxAge and Since": {MaxAge: time.Minute, Since: &since},
	} {
		if _, err := c.ScanSlipByPayload(ctx, "QR", Validate(input)); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
			t.Errorf("%s: err = %v, want VALIDATE_ERROR", name, err)
		}
		if _, err := c.ScanSlipByFile(ctx, pngBytes(t), Validate(input)); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
			t.Errorf("%s: err = %v, want VALIDATE_ERROR", name, err)
		}
	}
	if len(*seen) != 0 {
		t.Error("an invalid condition was sent")
	}

	if _, err := c.ScanSlipByPayload(ctx, "QR"); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0] != "" {
		t.Errorf("sent validate %s without Validate", (*seen)[0])
	}
}

// A repeated call would find the slip its lost first attempt verified.
func TestCheckDuplicateRetries(t *testing.T) {
	const lost = 0
	for _, tc := range []struct {
		failure   int
		duplicate bool
		calls     int
	}{
		{lost, true, 1}, {408, true, 1}, {502, true, 1}, {504, true, 1}, {429, true, 2}, {503, true, 2},
		{lost, false, 2}, {408, false, 2}, {502, false, 2}, {504, false, 2}, {429, false, 2}, {503, false, 2},
	} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			switch {
			case calls > 1:
				io.WriteString(w, validateOK+bankOK[1:])
			case tc.failure == lost:
				panic(http.ErrAbortHandler)
			default:
				w.WriteHeader(tc.failure)
				io.WriteString(w, `{"result":"SERVICE_ERROR"}`)
			}
		}))
		c := New("KEY", WithBaseURL(srv.URL), WithRetryBackoff(time.Millisecond))
		_, err := c.ScanSlipByPayload(context.Background(), "QR",
			Validate(model.ValidateInput{Amount: model.AmountEqual(1), CheckDuplicate: tc.duplicate}))
		srv.Close()
		if calls != tc.calls || (err == nil) != (tc.calls == 2) {
			t.Errorf("failure %d, duplicate %v: %d calls, err = %v", tc.failure, tc.duplicate, calls, err)
		}
	}
}
