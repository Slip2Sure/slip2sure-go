package slip2surego

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	goerrors "errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{1, 2, 3, 255})
	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const bankOK = `{"credit":{"before":10,"usage":1,"after":9},"is_exist":false,
"info":{"payload":"P","transRef":"R1","ref1":null,"ref2":null,"ref3":null,
"transDate":"20250101","transTime":"10:00","transDateTime":"2025-01-01T10:00:00Z",
"sender":{"displayName":"A","name":"Alice","proxy":{"type":"MSISDN","value":"08x"},"account":{"type":"BANKAC","value":"1234"}},
"receiver":{"displayName":"B","name":null,"proxy":{"type":null,"value":null},"account":{"type":"BANKAC","value":"5678"}},
"amount":100.50,"transFeeAmount":0,"paidLocalAmount":0,"paidLocalCurrency":"THB","countryCode":"TH","toMerchantId":"M1"}}`

// Money must not be truncated: an int Amount turned 100.50 into 100.
func TestAmountKeepsSatang(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-api-key"); got != "KEY" {
			t.Errorf("api key = %q", got)
		}
		w.Write([]byte(bankOK))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	res, err := c.ScanBankSlipByPayload(context.Background(), "QR")
	if err != nil {
		t.Fatal(err)
	}
	if res.Info.Amount != 100.50 {
		t.Errorf("Amount = %v, want 100.50", res.Info.Amount)
	}
	if res.Info.Sender.Name == nil || *res.Info.Sender.Name != "Alice" {
		t.Errorf("Sender.Name not parsed: %v", res.Info.Sender.Name)
	}
	if res.Info.Receiver.Name != nil {
		t.Errorf("Receiver.Name = %v, want nil", res.Info.Receiver.Name)
	}
	if res.Credit.After != 9 {
		t.Errorf("Credit.After = %v", res.Credit.After)
	}
	if !res.Info.TransDateTime.Equal(time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("TransDateTime = %v", res.Info.TransDateTime)
	}
}

// 503 is transient, so it should be retried and then succeed.
func TestRetriesOn503(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"result":"SERVICE_ERROR","message":"down"}`))
			return
		}
		w.Write([]byte(bankOK))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithRetryBackoff(time.Millisecond))
	if _, err := c.ScanBankSlipByPayload(context.Background(), "QR"); err != nil {
		t.Fatal(err)
	}
	if n := atomic.LoadInt32(&calls); n != 3 {
		t.Errorf("calls = %d, want 3", n)
	}
}

// 500 may have been billed already, so it must not be retried.
func TestDoesNotRetry500(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"result":"SERVER_ERROR","message":"boom"}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithRetryBackoff(time.Millisecond))
	_, err := c.ScanBankSlipByPayload(context.Background(), "QR")
	if !goerrors.Is(err, s2serrors.SERVER_ERROR) {
		t.Errorf("err = %v, want SERVER_ERROR", err)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("calls = %d, want 1 (no retry on 500)", n)
	}
}

// APPLICATION_LOCKED was defined but absent from the old switch, so it
// surfaced as UNKNOWN_ERROR. The message must survive too.
func TestApplicationLockedIsMapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"result":"APPLICATION_LOCKED","message":"locked by admin"}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	_, err := c.ScanBankSlipByPayload(context.Background(), "QR")
	if !goerrors.Is(err, s2serrors.APPLICATION_LOCKED) {
		t.Fatalf("err = %v, want APPLICATION_LOCKED", err)
	}
	var apiErr *s2serrors.Error
	if !goerrors.As(err, &apiErr) {
		t.Fatal("not an *errors.Error")
	}
	if apiErr.Message != "locked by admin" {
		t.Errorf("Message = %q, want the server's message", apiErr.Message)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// A proxy returning HTML used to crash with a JSON parse error.
func TestNonJSONErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte("<html>502 Bad Gateway</html>"))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithMaxRetries(-1))
	_, err := c.ScanBankSlipByPayload(context.Background(), "QR")
	var apiErr *s2serrors.Error
	if !goerrors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *errors.Error", err)
	}
	if apiErr.Code != s2serrors.CodeUnknownError {
		t.Errorf("Code = %v", apiErr.Code)
	}
	if !bytes.Contains([]byte(apiErr.Message), []byte("502")) {
		t.Errorf("Message lost the body: %q", apiErr.Message)
	}
}

// The multipart body must be replayable across retries.
func TestTruemoneyUploadRetries(t *testing.T) {
	var calls int32
	var gotContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Header().Set("Retry-After", "0")
			w.Write([]byte(`{"result":"SERVICE_ERROR","message":"slow down"}`))
			return
		}
		f, hdr, err := r.FormFile("image")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(500)
			return
		}
		defer f.Close()
		gotContentType = hdr.Header.Get("Content-Type")
		buf := &bytes.Buffer{}
		buf.ReadFrom(f)
		if buf.Len() == 0 {
			t.Error("replayed upload had an empty body")
		}
		json.NewEncoder(w).Encode(map[string]any{
			"credit":   map[string]float64{"before": 2, "usage": 1, "after": 1},
			"is_exist": false,
			"info": map[string]any{
				"transaction_id": "T1", "paid_at": "2025-01-01T10:00:00Z",
				"amount": 25.75, "account_from_mobile": nil, "account_to_mobile": "08x",
			},
		})
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithRetryBackoff(time.Millisecond))
	res, err := c.ScanTruemoneySlip(context.Background(), pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.Info.Amount != 25.75 {
		t.Errorf("Amount = %v", res.Info.Amount)
	}
	if gotContentType != "image/png" {
		t.Errorf("part Content-Type = %q, want image/png", gotContentType)
	}
	if n := atomic.LoadInt32(&calls); n != 2 {
		t.Errorf("calls = %d, want 2", n)
	}
}

// A non-image must be rejected locally rather than uploaded.
func TestRejectsNonImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("should not have made a request")
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	_, err := c.ScanTruemoneySlip(context.Background(), []byte("%PDF-1.4\n%hello world padding padding"))
	if !goerrors.Is(err, s2serrors.FILE_NOT_SUPPORTED) {
		t.Errorf("err = %v, want FILE_NOT_SUPPORTED", err)
	}
	if _, err := c.ScanTruemoneySlip(context.Background(), nil); !goerrors.Is(err, s2serrors.FILE_REQUIRED) {
		t.Errorf("empty image err = %v, want FILE_REQUIRED", err)
	}
}

// A hung server must not block forever, which was the old behaviour.
func TestTimeout(t *testing.T) {
	// The handler must eventually return on its own: a handler parked on
	// r.Context().Done() keeps srv.Close() waiting even after the client
	// has given up, which hangs the test rather than the SDK.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithTimeout(150*time.Millisecond))
	start := time.Now()
	_, err := c.ScanBankSlipByPayload(context.Background(), "QR")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("want a timeout error")
	}
	if !goerrors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("returned after %v, timeout not honoured", elapsed)
	}
}

// Caller cancellation must win immediately and not be retried around.
func TestContextCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()

	c := New("KEY", WithBaseURL(srv.URL))
	start := time.Now()
	_, err := c.ScanBankSlipByPayload(ctx, "QR")
	if !goerrors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("returned after %v, cancellation not honoured", elapsed)
	}
}

// A zero-value struct literal must still work, and a missing token must fail
// before any network call.
func TestZeroValueAndMissingToken(t *testing.T) {
	var c Slip2SureAPI
	_, err := c.ScanBankSlipByPayload(context.Background(), "QR")
	if !goerrors.Is(err, s2serrors.UNAUTHORIZED) {
		t.Errorf("err = %v, want UNAUTHORIZED", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(bankOK))
	}))
	defer srv.Close()
	literal := Slip2SureAPI{ApiToken: "KEY", BaseURL: srv.URL}
	if _, err := literal.ScanBankSlipByPayload(context.Background(), "QR"); err != nil {
		t.Errorf("struct literal client failed: %v", err)
	}
}

// --- Endpoints added in v2.0 ---

// ScanTruemoneySlip must hit v3 and surface the fields v1 did not return.
func TestTruemoneyV3(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"credit":{"before":2,"usage":1,"after":1},"is_exist":false,
		"info":{"payload":"0044199","transaction_id":"T1","paid_at":"2025-02-07T14:00:30+07:00",
		"amount":1000.25,"account_from_mobile":"XXXXXX8888","account_from_name":"นายสหกิจ",
		"account_to_mobile":"XXXXXX9999","account_to_name":"นายกรมยัก"}}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	res, err := c.ScanTruemoneySlip(context.Background(), pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	if path != "/truemoney/v3/verifyByFile" {
		t.Errorf("path = %q, want the v3 endpoint", path)
	}
	if res.Info.Payload != "0044199" {
		t.Errorf("Payload = %q", res.Info.Payload)
	}
	if res.Info.AccountFromName == nil || *res.Info.AccountFromName != "นายสหกิจ" {
		t.Errorf("AccountFromName = %v", res.Info.AccountFromName)
	}
	if res.Info.AccountToName == nil {
		t.Error("AccountToName not parsed")
	}
	if res.Info.Amount != 1000.25 {
		t.Errorf("Amount = %v", res.Info.Amount)
	}
}

// V1 lacks the new fields, and the same model must still decode it.
func TestTruemoneyV1StillAvailable(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"credit":{"before":2,"usage":1,"after":1},"is_exist":false,
		"info":{"transaction_id":"T1","paid_at":"2025-01-01T10:00:00Z","amount":25,
		"account_from_mobile":null,"account_to_mobile":"08x"}}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	res, err := c.ScanTruemoneySlipV1(context.Background(), pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	if path != "/truemoney/v1/verify" {
		t.Errorf("path = %q, want the v1 endpoint", path)
	}
	if res.Info.Payload != "" || res.Info.AccountToName != nil {
		t.Error("v1 fields should be empty, not an error")
	}
}

func TestScanBankSlipByFile(t *testing.T) {
	var path, partType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		f, hdr, err := r.FormFile("image")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(500)
			return
		}
		defer f.Close()
		partType = hdr.Header.Get("Content-Type")
		w.Write([]byte(bankOK))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	res, err := c.ScanBankSlipByFile(context.Background(), pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	if path != "/bank/v0/verifyByFile" {
		t.Errorf("path = %q", path)
	}
	if partType != "image/png" {
		t.Errorf("part Content-Type = %q", partType)
	}
	if res.Info.Amount != 100.50 {
		t.Errorf("Amount = %v", res.Info.Amount)
	}
}

func TestScanBankSlipByBase64(t *testing.T) {
	var path string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(bankOK))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	// The API refuses anything but "data:image/<type>;base64,<BASE64>".
	png := base64.StdEncoding.EncodeToString(pngBytes(t))
	jpeg := base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff, 0xe0, 1, 2})
	for _, tc := range []struct{ encoded, want string }{
		{png, "data:image/png;base64," + png},
		{jpeg, "data:image/jpeg;base64," + jpeg},
		{"data:image/png;base64," + png, "data:image/png;base64," + png},
		// The image decides, not a wrong or useless label.
		{"data:image/png;base64," + jpeg, "data:image/jpeg;base64," + jpeg},
		{"data:application/octet-stream;base64," + png, "data:image/png;base64," + png},
		{"data:image/webp;base64,QUJD", "data:image/webp;base64,QUJD"},
		{"QUJD", "data:image/jpeg;base64,QUJD"},
		// The API refuses line breaks inside the encoding.
		{" " + png[:20] + "\r\n" + png[20:] + "\n", "data:image/png;base64," + png},
	} {
		if _, err := c.ScanBankSlipByBase64(context.Background(), tc.encoded); err != nil {
			t.Fatal(err)
		}
		if path != "/bank/v0/verifyByBase64" {
			t.Errorf("path = %q", path)
		}
		if body["payload"] != tc.want {
			t.Errorf("payload of %.40q = %.60q, want %.60q", tc.encoded, body["payload"], tc.want)
		}
	}

	if _, err := c.ScanBankSlipByBase64(context.Background(), "  "); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
		t.Errorf("empty base64 err = %v, want VALIDATE_ERROR", err)
	}

	// ScanBankSlipByImage encodes for the caller.
	if _, err := c.ScanBankSlipByImage(context.Background(), pngBytes(t)); err != nil {
		t.Fatal(err)
	}
	if body["payload"] != "data:image/png;base64,"+png {
		t.Error("ScanBankSlipByImage did not send the encoded image")
	}
}

// The credit endpoint sends a string, and needs the user token not the key.
func TestGetUserCredit(t *testing.T) {
	var auth, hadAPIKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		hadAPIKey = r.Header.Get("x-api-key")
		w.Write([]byte(`{"credit":"36.85"}`))
	}))
	defer srv.Close()

	// Without a user token the call must fail before any request.
	keyOnly := New("KEY", WithBaseURL(srv.URL))
	if _, err := keyOnly.GetUserCredit(context.Background()); !goerrors.Is(err, s2serrors.UNAUTHORIZED) {
		t.Errorf("err = %v, want UNAUTHORIZED", err)
	}

	c := New("KEY", WithBaseURL(srv.URL), WithUserApiToken("USER_TOKEN"))
	res, err := c.GetUserCredit(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer USER_TOKEN" {
		t.Errorf("Authorization = %q", auth)
	}
	if hadAPIKey != "" {
		t.Errorf("x-api-key should not be sent on a user-token call, got %q", hadAPIKey)
	}
	if res.Credit != 36.85 {
		t.Errorf("Credit = %v, want 36.85 parsed from the string", res.Credit)
	}
}

const transactionsOK = `{"result":"SUCCESS","items":[
{"id":"id-1","created_at":"2026-07-08T17:38:39.744917","paid_at":"2026-07-08T11:49:55",
"transfer_id":"004.0X","type":"BANK_SLIP_VERIFY","status":"COMPLETED","amount":70,
"error_code":null,"error_message":null,"fee":0,"ref1":"REF001","ref2":"REF002","ref3":"",
"receiver":{"account":{"type":null,"value":null},"name":"คุณมานี","bank":{"name":null,"code":null,"proxy":"EWALLETID"}},
"sender":{"account":{"type":"BANKAC","value":"xxx-x-x1234-x"},"name":"นาย สมชาย","bank":{"name":"กสิกรไทย","code":"004","proxy":null}}},
{"id":"id-2","created_at":"2026-07-08T16:43:30.666779","paid_at":null,"transfer_id":null,
"type":"BANK_SLIP_VERIFY","status":"FAIL","amount":0,"error_code":"SLIP_INVALID",
"error_message":"Slip invalid","fee":0,"ref1":null,"ref2":null,"ref3":null,"sender":null,"receiver":null}],
"pagination":{"current_page":0,"current_size":20,"total_page":0,"total_size":2,
"is_end_page":true,"is_start_page":true,"is_empty_page":false}}`

func TestGetAllTransactions(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		w.Write([]byte(transactionsOK))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	res, err := c.GetAllTransactions(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/transaction/getAllTransactions" {
		t.Errorf("path = %q", path)
	}
	if query != "" {
		t.Errorf("nil params should send no query, got %q", query)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(res.Items))
	}

	// Timestamps here carry no offset, which a plain time.Time rejects.
	first := res.Items[0]
	if first.CreatedAt.Year() != 2026 || first.CreatedAt.Minute() != 38 {
		t.Errorf("CreatedAt = %v", first.CreatedAt)
	}
	if first.PaidAt == nil || first.PaidAt.Hour() != 11 {
		t.Errorf("PaidAt = %v", first.PaidAt)
	}
	if first.Status != model.TransactionStatusCompleted {
		t.Errorf("Status = %q", first.Status)
	}
	if first.Type != model.SlipTypeBankSlipVerify {
		t.Errorf("Type = %q", first.Type)
	}
	if first.Sender == nil || first.Sender.Bank.Code == nil || *first.Sender.Bank.Code != "004" {
		t.Errorf("Sender.Bank.Code not parsed: %+v", first.Sender)
	}
	if first.Receiver == nil || first.Receiver.Bank.Proxy == nil || *first.Receiver.Bank.Proxy != "EWALLETID" {
		t.Errorf("Receiver.Bank.Proxy not parsed")
	}

	// A failed scan has null parties and a null paid_at.
	second := res.Items[1]
	if second.Sender != nil || second.Receiver != nil || second.PaidAt != nil {
		t.Error("failed scan should have nil parties and paid_at")
	}
	if second.ErrorCode == nil || *second.ErrorCode != "SLIP_INVALID" {
		t.Errorf("ErrorCode = %v", second.ErrorCode)
	}

	if !res.Pagination.IsEndPage || res.Pagination.TotalSize != 2 {
		t.Errorf("Pagination = %+v", res.Pagination)
	}
}

func TestGetAllTransactionsQuery(t *testing.T) {
	var query url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		w.Write([]byte(transactionsOK))
	}))
	defer srv.Close()

	page, size := 0, 50
	from := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	c := New("KEY", WithBaseURL(srv.URL))
	_, err := c.GetAllTransactions(context.Background(), &TransactionListParams{
		Page:     &page,
		Size:     &size,
		From:     &from,
		SlipType: model.SlipTypeTruemoneyP2P,
		Status:   model.TransactionStatusFail,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Page 0 is a real page, so a zero value must still be sent.
	if query.Get("page") != "0" {
		t.Errorf("page = %q, want 0 to be sent", query.Get("page"))
	}
	if query.Get("size") != "50" {
		t.Errorf("size = %q", query.Get("size"))
	}
	if query.Get("from") != "2026-07-01T00:00:00Z" {
		t.Errorf("from = %q", query.Get("from"))
	}
	if query.Get("slip_type") != "TRUEMONEY_P2P" || query.Get("status") != "FAIL" {
		t.Errorf("slip_type/status = %q/%q", query.Get("slip_type"), query.Get("status"))
	}
	// Unset filters must not appear at all.
	if _, ok := query["to"]; ok {
		t.Error("unset 'to' should be omitted")
	}
}

const appOK = `{"id":"app-1","name":"My store","description":"","usage":50,
"whitelist_ips":["203.0.113.10"],"api_version":"2026-12-08","created_at":"2025-02-14T16:14:30.322Z",
"updated_at":"2025-02-14T16:14:30.322Z"}`

func TestApplicationManagement(t *testing.T) {
	var method, path, auth string
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, auth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		body, _ = io.ReadAll(r.Body)

		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent) // no body at all
		case strings.HasSuffix(r.URL.Path, "/api_key/rotate"),
			strings.HasSuffix(r.URL.Path, "/api_key"):
			w.Write([]byte(`{"api_key":"NEW_KEY"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/management/application":
			w.Write([]byte("[" + appOK + "]"))
		case r.Method == http.MethodPost:
			w.Write([]byte(`{"id":"app-1","name":"My store","description":"","usage":0,
			"whitelist_ips":["203.0.113.10"],"created_at":"2025-02-14T16:14:30.322Z",
			"updated_at":"2025-02-14T16:14:30.322Z","api_key":"CREATED_KEY"}`))
		default:
			w.Write([]byte(appOK))
		}
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithUserApiToken("USER_TOKEN"))
	ctx := context.Background()

	apps, err := c.GetApplications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0].ID != "app-1" {
		t.Errorf("GetApplications = %+v", apps)
	}
	if auth != "Bearer USER_TOKEN" {
		t.Errorf("Authorization = %q", auth)
	}
	if apps[0].CreatedAt.Year() != 2025 {
		t.Errorf("CreatedAt = %v", apps[0].CreatedAt)
	}
	if len(apps[0].WhitelistIPs) != 1 {
		t.Errorf("WhitelistIPs = %v", apps[0].WhitelistIPs)
	}
	if apps[0].APIVersion != "2026-12-08" {
		t.Errorf("APIVersion = %q", apps[0].APIVersion)
	}

	app, err := c.GetApplication(ctx, "app-1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/management/application/app-1" || app.Usage != 50 {
		t.Errorf("GetApplication path=%q usage=%v", path, app.Usage)
	}

	input := model.Slip2SureApplicationInput{
		Name:         "My store",
		Description:  "",
		WhitelistIPs: []string{"203.0.113.10"},
	}
	created, err := c.CreateApplication(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || created.APIKey != "CREATED_KEY" {
		t.Errorf("CreateApplication method=%q apiKey=%q", method, created.APIKey)
	}
	var sent model.Slip2SureApplicationInput
	if err := json.Unmarshal(body, &sent); err != nil || sent.Name != "My store" {
		t.Errorf("create body = %s", body)
	}

	if _, err := c.UpdateApplication(ctx, "app-1", input); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut || path != "/management/application/app-1" {
		t.Errorf("UpdateApplication method=%q path=%q", method, path)
	}
	// api_version is sent only when set (left out = unchanged).
	if bytes.Contains(body, []byte("api_version")) {
		t.Errorf("update body without APIVersion = %s", body)
	}
	input.APIVersion = "2025-02-07"
	if _, err := c.UpdateApplication(ctx, "app-1", input); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(`"api_version":"2025-02-07"`)) {
		t.Errorf("update body with APIVersion = %s", body)
	}

	key, err := c.GetApplicationAPIKey(ctx, "app-1")
	if err != nil {
		t.Fatal(err)
	}
	if key.APIKey != "NEW_KEY" || path != "/management/application/app-1/api_key" {
		t.Errorf("GetApplicationAPIKey key=%q path=%q", key.APIKey, path)
	}

	rotated, err := c.RotateApplicationAPIKey(ctx, "app-1")
	if err != nil {
		t.Fatal(err)
	}
	if rotated.APIKey != "NEW_KEY" || path != "/management/application/app-1/api_key/rotate" {
		t.Errorf("RotateApplicationAPIKey key=%q path=%q", rotated.APIKey, path)
	}

	// 204 with no body must not be treated as a parse failure.
	if err := c.DeleteApplication(ctx, "app-1"); err != nil {
		t.Fatalf("DeleteApplication: %v", err)
	}
	if method != http.MethodDelete {
		t.Errorf("DeleteApplication method = %q", method)
	}

	// An empty ID must fail locally rather than hit the collection route.
	if err := c.DeleteApplication(ctx, ""); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
		t.Errorf("empty ID err = %v, want VALIDATE_ERROR", err)
	}
}

// Creating or rotating must not be retried: a retried gateway error could
// duplicate the application or discard the key the first attempt issued.
func TestMutatingManagementIsNotRetried(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte(`{"result":"SERVER_ERROR","message":"gateway"}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithUserApiToken("T"), WithRetryBackoff(time.Millisecond))
	ctx := context.Background()

	if _, err := c.CreateApplication(ctx, model.Slip2SureApplicationInput{Name: "n"}); err == nil {
		t.Fatal("want an error")
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("CreateApplication made %d calls, want 1", n)
	}

	atomic.StoreInt32(&calls, 0)
	if _, err := c.RotateApplicationAPIKey(ctx, "app-1"); err == nil {
		t.Fatal("want an error")
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("RotateApplicationAPIKey made %d calls, want 1", n)
	}

	// A read is safe to retry, so it should use the retry budget.
	atomic.StoreInt32(&calls, 0)
	if _, err := c.GetApplications(ctx); err == nil {
		t.Fatal("want an error")
	}
	if n := atomic.LoadInt32(&calls); n != 3 {
		t.Errorf("GetApplications made %d calls, want 3", n)
	}
}

// The codes added in v2.0 must be reachable as sentinels.
func TestNewErrorCodes(t *testing.T) {
	cases := []struct {
		code string
		want error
	}{
		{"IP_NOT_ALLOWED", s2serrors.IP_NOT_ALLOWED},
		{"SLIP_QRCODE_NOT_EXIST", s2serrors.SLIP_QRCODE_NOT_EXIST},
		{"SLIP_BBL_PENDING", s2serrors.SLIP_BBL_PENDING},
		{"TRANSACTION_NOT_EXIST", s2serrors.TRANSACTION_NOT_EXIST},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprintf(w, `{"result":%q,"message":"m"}`, tc.code)
			}))
			defer srv.Close()

			c := New("KEY", WithBaseURL(srv.URL))
			_, err := c.ScanBankSlipByPayload(context.Background(), "QR")
			if !goerrors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// Image detection is implemented in this package rather than delegated to a
// MIME-sniffing library, so it gets direct coverage.
func TestDetectImage(t *testing.T) {
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 32)...)

	cases := []struct {
		name     string
		input    []byte
		wantMIME string
		wantExt  string
		wantErr  error
	}{
		{"png", pngBytes(t), "image/png", ".png", nil},
		{"jpeg", jpeg, "image/jpeg", ".jpg", nil},
		{"empty", nil, "", "", s2serrors.FILE_REQUIRED},
		{"pdf", []byte("%PDF-1.4\n%padding padding padding"), "", "", s2serrors.FILE_NOT_SUPPORTED},
		{"gif", []byte("GIF89a\x00\x00\x00\x00"), "", "", s2serrors.FILE_NOT_SUPPORTED},
		// A prefix of the PNG magic must not be accepted.
		{"truncated png magic", []byte{0x89, 'P', 'N', 'G'}, "", "", s2serrors.FILE_NOT_SUPPORTED},
		{"text", []byte("just some text, definitely not an image"), "", "", s2serrors.FILE_NOT_SUPPORTED},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mime, ext, err := detectImage(tc.input)
			if tc.wantErr != nil {
				if !goerrors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if mime != tc.wantMIME || ext != tc.wantExt {
				t.Errorf("got (%q, %q), want (%q, %q)", mime, ext, tc.wantMIME, tc.wantExt)
			}
		})
	}
}

// A JPEG must upload with the right part Content-Type, not just a PNG.
func TestJPEGUpload(t *testing.T) {
	var partType, filename string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, hdr, err := r.FormFile("image")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(500)
			return
		}
		defer f.Close()
		partType = hdr.Header.Get("Content-Type")
		filename = hdr.Filename
		w.Write([]byte(bankOK))
	}))
	defer srv.Close()

	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 32)...)
	c := New("KEY", WithBaseURL(srv.URL))
	if _, err := c.ScanBankSlipByFile(context.Background(), jpeg); err != nil {
		t.Fatal(err)
	}
	if partType != "image/jpeg" {
		t.Errorf("part Content-Type = %q, want image/jpeg", partType)
	}
	if !strings.HasSuffix(filename, ".jpg") {
		t.Errorf("filename = %q, want a .jpg suffix", filename)
	}
}

// --- Auto-detect endpoints added in v2.1 ---

const autoTruemoneyOK = `{"kind":"truemoney","credit":{"before":5,"usage":2,"after":3},"is_exist":true,
"info":{"payload":"0044199","transaction_id":"T1","paid_at":"2025-02-07T14:00:30+07:00",
"amount":1000.25,"account_from_mobile":"XXXXXX8888","account_from_name":"นายสหกิจ",
"account_to_mobile":"XXXXXX9999","account_to_name":"นายกรมยัก"}}`

// autoBankOK wraps bankOK's info in an auto-detect response.
func autoBankOK(t *testing.T) []byte {
	t.Helper()
	var bank map[string]json.RawMessage
	if err := json.Unmarshal([]byte(bankOK), &bank); err != nil {
		t.Fatal(err)
	}
	bank["kind"] = json.RawMessage(`"bank"`)
	out, err := json.Marshal(bank)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestScanSlipEndpoints(t *testing.T) {
	var path, contentType, partType string
	var body map[string]string
	bankBody := autoBankOK(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		contentType = r.Header.Get("Content-Type")
		body, partType = nil, ""
		if strings.HasPrefix(contentType, "multipart/") {
			f, hdr, err := r.FormFile("image")
			if err != nil {
				t.Errorf("FormFile: %v", err)
				w.WriteHeader(500)
				return
			}
			f.Close()
			partType = hdr.Header.Get("Content-Type")
		} else {
			json.NewDecoder(r.Body).Decode(&body)
		}
		if got := r.Header.Get("x-api-key"); got != "KEY" {
			t.Errorf("api key = %q", got)
		}
		w.Write(bankBody)
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	ctx := context.Background()

	if _, err := c.ScanSlipByFile(ctx, pngBytes(t)); err != nil {
		t.Fatal(err)
	}
	if path != "/slip/v1/verifyByFile" || partType != "image/png" {
		t.Errorf("file: path = %q, part Content-Type = %q", path, partType)
	}

	if _, err := c.ScanSlipByPayload(ctx, "QR"); err != nil {
		t.Fatal(err)
	}
	if path != "/slip/v1/verifyByPayload" || body["payload"] != "QR" {
		t.Errorf("payload: path = %q, body = %v", path, body)
	}

	if _, err := c.ScanSlipByBase64(ctx, "data:image/png;base64,QUJD"); err != nil {
		t.Fatal(err)
	}
	if path != "/slip/v1/verifyByBase64" || body["payload"] != "data:image/png;base64,QUJD" {
		t.Errorf("base64: path = %q, body = %v (must be sent as a data URL)", path, body)
	}

	if _, err := c.ScanSlipByImage(ctx, pngBytes(t)); err != nil {
		t.Fatal(err)
	}
	if path != "/slip/v1/verifyByBase64" || !strings.HasPrefix(body["payload"], "data:image/png;base64,iVBORw0KGgo") {
		t.Errorf("image: path = %q, ScanSlipByImage did not send the encoded image", path)
	}
}

func TestScanSlipKindBank(t *testing.T) {
	bankBody := autoBankOK(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(bankBody)
	}))
	defer srv.Close()

	res, err := New("KEY", WithBaseURL(srv.URL)).ScanSlipByPayload(context.Background(), "QR")
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != model.SlipKindBank {
		t.Errorf("Kind = %q", res.Kind)
	}
	if res.Bank == nil || res.Truemoney != nil {
		t.Fatalf("Bank = %v, Truemoney = %v; want only Bank", res.Bank, res.Truemoney)
	}
	if res.Bank.Amount != 100.50 || res.Bank.TransRef != "R1" {
		t.Errorf("Bank = %+v", res.Bank)
	}
	if res.Credit.After != 9 || res.IsExist {
		t.Errorf("Credit = %+v, IsExist = %v", res.Credit, res.IsExist)
	}
}

func TestScanSlipKindTruemoney(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(autoTruemoneyOK))
	}))
	defer srv.Close()

	res, err := New("KEY", WithBaseURL(srv.URL)).ScanSlipByFile(context.Background(), pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != model.SlipKindTruemoney {
		t.Errorf("Kind = %q", res.Kind)
	}
	if res.Truemoney == nil || res.Bank != nil {
		t.Fatalf("Bank = %v, Truemoney = %v; want only Truemoney", res.Bank, res.Truemoney)
	}
	if res.Truemoney.Amount != 1000.25 || res.Truemoney.TransactionID != "T1" {
		t.Errorf("Truemoney = %+v", res.Truemoney)
	}
	if res.Truemoney.AccountFromName == nil || *res.Truemoney.AccountFromName != "นายสหกิจ" {
		t.Errorf("AccountFromName = %v", res.Truemoney.AccountFromName)
	}
	if res.Credit.Usage != 2 || !res.IsExist {
		t.Errorf("Credit = %+v, IsExist = %v", res.Credit, res.IsExist)
	}
}

// A kind this SDK predates keeps its raw kind and info instead of failing.
func TestSlipUnknownKindKeptRaw(t *testing.T) {
	var res model.Slip2SureSlip
	if err := json.Unmarshal([]byte(`{"kind":"promptpay_x","info":{"a":1},"credit":{"before":1,"usage":0,"after":1},"is_exist":false}`), &res); err != nil {
		t.Fatal(err)
	}
	if res.Kind != "promptpay_x" || res.Bank != nil || res.Truemoney != nil {
		t.Errorf("res = %+v", res)
	}
	if string(res.Info) != `{"a":1}` {
		t.Errorf("Info = %s", res.Info)
	}

	var unknown model.Slip2SureSlip
	if err := json.Unmarshal([]byte(`{"kind":"unknown","info":null}`), &unknown); err != nil {
		t.Fatal(err)
	}
	if unknown.Kind != model.SlipKindUnknown || unknown.Bank != nil || unknown.Truemoney != nil {
		t.Errorf("unknown = %+v", unknown)
	}
}

func TestScanSlipValidation(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	ctx := context.Background()
	if _, err := c.ScanSlipByPayload(ctx, ""); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
		t.Errorf("empty payload err = %v, want VALIDATE_ERROR", err)
	}
	if _, err := c.ScanSlipByBase64(ctx, "  "); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
		t.Errorf("empty base64 err = %v, want VALIDATE_ERROR", err)
	}
	if _, err := c.ScanSlipByBase64(ctx, "data:image/png;base64,"); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
		t.Errorf("prefix-only base64 err = %v, want VALIDATE_ERROR", err)
	}
	if _, err := c.ScanSlipByFile(ctx, []byte("not an image")); !goerrors.Is(err, s2serrors.FILE_NOT_SUPPORTED) {
		t.Errorf("non-image err = %v, want FILE_NOT_SUPPORTED", err)
	}
	if n := atomic.LoadInt32(&calls); n != 0 {
		t.Errorf("made %d requests, want 0", n)
	}
}

// A slip that is neither kind is a 400 SLIP_INVALID, not retried.
func TestScanSlipInvalid(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"result":"SLIP_INVALID","message":"not a slip"}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithRetryBackoff(time.Millisecond))
	_, err := c.ScanSlipByPayload(context.Background(), "QR")
	if !goerrors.Is(err, s2serrors.SLIP_INVALID) {
		t.Fatalf("err = %v, want SLIP_INVALID", err)
	}
	var apiErr *s2serrors.Error
	if !goerrors.As(err, &apiErr) {
		t.Fatal("not an *errors.Error")
	}
	if apiErr.Code != s2serrors.CodeSlipInvalid || apiErr.StatusCode != http.StatusBadRequest || apiErr.Message != "not a slip" {
		t.Errorf("apiErr = %+v", apiErr)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("calls = %d, want 1", n)
	}
}

// Every request asks for API version 2026-12-08 unless the client pins another.
func TestSendsAPIVersion(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("x-api-version"))
		w.WriteHeader(http.StatusPaymentRequired)
		fmt.Fprint(w, `{"result":"CREDIT_INSUFFICIENT","message":"m"}`)
	}))
	defer srv.Close()

	_, _ = New("KEY", WithBaseURL(srv.URL)).ScanBankSlipByPayload(context.Background(), "QR")
	_, _ = New("", WithBaseURL(srv.URL), WithUserApiToken("T")).GetUserCredit(context.Background())
	_, _ = New("KEY", WithBaseURL(srv.URL), WithAPIVersion("2025-02-07")).ScanBankSlipByPayload(context.Background(), "QR")

	want := []string{APIVersion, APIVersion, "2025-02-07"}
	if APIVersion != "2026-12-08" || fmt.Sprint(seen) != fmt.Sprint(want) {
		t.Errorf("x-api-version = %v, want %v", seen, want)
	}
}

func TestSlipPendingDetails(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Retry-After", "95")
		w.Header().Set("x-api-version", "2026-12-08")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"result":"SLIP_PENDING","message":"m","bank_code":"002","charged":false,"retry_after":95,"next_check_at":"2026-12-07T07:03:00.000Z","checks_left":5}`)
	}))
	defer srv.Close()

	_, err := New("KEY", WithBaseURL(srv.URL)).ScanBankSlipByPayload(context.Background(), "QR")
	var apiErr *s2serrors.Error
	if !goerrors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *errors.Error", err)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("SLIP_PENDING made %d calls, want 1 (never retried)", n)
	}
	if !apiErr.IsPending() || !goerrors.Is(err, s2serrors.SLIP_PENDING) || !goerrors.Is(err, s2serrors.SLIP_BBL_PENDING) {
		t.Errorf("SLIP_PENDING should match both pending sentinels: %v", err)
	}
	if apiErr.RetryAfter != 95*time.Second || apiErr.APIVersion != "2026-12-08" {
		t.Errorf("RetryAfter = %v, APIVersion = %q", apiErr.RetryAfter, apiErr.APIVersion)
	}
	if apiErr.Details["bank_code"] != "002" || apiErr.Details["checks_left"] != float64(5) || apiErr.Details["charged"] != false {
		t.Errorf("Details = %v", apiErr.Details)
	}
	if _, ok := apiErr.Details["result"]; ok {
		t.Errorf("Details should not repeat result: %v", apiErr.Details)
	}
}

func TestRenamedCodesMatchBothNames(t *testing.T) {
	for _, tc := range []struct{ wire, header string }{
		{"SLIP_BBL_PENDING", "30"},
		{"CREDIT_INSUFFIENCT", ""},
		{"CREDIT_INSUFFICIENT", ""},
	} {
		t.Run(tc.wire, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.header != "" {
					w.Header().Set("Retry-After", tc.header)
				}
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprintf(w, `{"result":%q,"message":"m"}`, tc.wire)
			}))
			defer srv.Close()

			_, err := New("KEY", WithBaseURL(srv.URL), WithAPIVersion("2025-02-07")).ScanBankSlipByPayload(context.Background(), "QR")
			var apiErr *s2serrors.Error
			if !goerrors.As(err, &apiErr) || string(apiErr.Code) != tc.wire {
				t.Fatalf("err = %v", err)
			}
			if tc.wire == "SLIP_BBL_PENDING" {
				if !goerrors.Is(err, s2serrors.SLIP_PENDING) || apiErr.RetryAfter != 30*time.Second {
					t.Errorf("old pending name: Is=%v RetryAfter=%v", goerrors.Is(err, s2serrors.SLIP_PENDING), apiErr.RetryAfter)
				}
				return
			}
			if !goerrors.Is(err, s2serrors.CREDIT_INSUFFICIENT) || !goerrors.Is(err, s2serrors.CREDIT_INSUFFIENCT) || apiErr.IsPending() {
				t.Errorf("%s should match both credit sentinels and not be pending", tc.wire)
			}
		})
	}
}
