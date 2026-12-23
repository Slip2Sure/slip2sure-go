package slip2surego

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	goerrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
)


func TestGenerateQr(t *testing.T) {
	var method, path, apiKey string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, apiKey = r.Method, r.URL.Path, r.Header.Get("x-api-key")
		json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("x-qr-free-remaining", "97")
		w.Write([]byte(`{"payload":"P","kind":"PROMPTPAY_PHONE","amount":"150.00","target":"0812345678","image":"data:image/png;base64,iVBOR"}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	qr, err := c.GenerateQr(context.Background(), model.QrGenerateInput{
		Type:   model.QrTypePromptPay,
		Data:   model.QrData{Phone: "0812345678"},
		Amount: "150",
		Output: model.QrOutputBase64,
	})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/qr/v1/generate" || apiKey != "KEY" {
		t.Errorf("request = %s %s key %q", method, path, apiKey)
	}
	want := map[string]any{
		"type":   "PROMPTPAY",
		"data":   map[string]any{"phone": "0812345678"},
		"amount": float64(150),
		"output": "base64",
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v, want %v", body, want)
	}
	if qr.Kind != model.QrKindPromptPayPhone || qr.Amount == nil || *qr.Amount != "150.00" {
		t.Errorf("qr = %+v", qr)
	}
	if qr.Image != "data:image/png;base64,iVBOR" {
		t.Errorf("image = %q", qr.Image)
	}
	if qr.FreeRemaining == nil || *qr.FreeRemaining != 97 {
		t.Errorf("FreeRemaining = %v, want 97", qr.FreeRemaining)
	}
}

func TestGenerateQrOmitsUnsetFields(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"payload":"P","kind":"TRUEMONEY","amount":null,"target":"0812345678"}`))
	}))
	defer srv.Close()

	qr, err := New("KEY", WithBaseURL(srv.URL)).GenerateQr(context.Background(), model.QrGenerateInput{
		Type: model.QrTypeTruemoney,
		Data: model.QrData{Phone: "0812345678", Message: "thanks"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"type": "TRUEMONEY",
		"data": map[string]any{"phone": "0812345678", "message": "thanks"},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v, want %v", body, want)
	}
	if qr.Amount != nil || qr.FreeRemaining != nil {
		t.Errorf("Amount = %v, FreeRemaining = %v, want nil", qr.Amount, qr.FreeRemaining)
	}
}

func TestGenerateQrCloneImageFile(t *testing.T) {
	image := pngBytes(t)
	var body struct {
		Data map[string]any `json:"data"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"payload":"P","kind":"KSHOP","amount":"1.00","target":null,"source_payload":"ORIGINAL"}`))
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	qr, err := c.GenerateQr(context.Background(), model.QrGenerateInput{
		Type:   model.QrTypeClone,
		Data:   model.QrData{ImageFile: image},
		Amount: "1.00",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := body.Data["image"], "data:image/png;base64,"+base64.StdEncoding.EncodeToString(image); got != want {
		t.Errorf("image = %v, want the encoded PNG", got)
	}
	if qr.SourcePayload != "ORIGINAL" {
		t.Errorf("SourcePayload = %q", qr.SourcePayload)
	}

	// An unsupported image fails before any request.
	_, err = c.GenerateQr(context.Background(), model.QrGenerateInput{
		Type: model.QrTypeClone,
		Data: model.QrData{ImageFile: []byte("GIF89a")},
	})
	if !goerrors.Is(err, s2serrors.FILE_NOT_SUPPORTED) {
		t.Errorf("err = %v, want FILE_NOT_SUPPORTED", err)
	}
}

func TestGenerateQrPng(t *testing.T) {
	image := pngBytes(t)
	var accept string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("x-qr-payload", "QRTEXT")
		w.Write(image)
	}))
	defer srv.Close()

	qr, err := New("KEY", WithBaseURL(srv.URL)).GenerateQrPng(context.Background(), model.QrGenerateInput{
		Type:   model.QrTypeKShop,
		Data:   model.QrData{ShopID: "KB000000000001"},
		Output: model.QrOutputURL, // ignored
		Size:   256,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(accept, "image/png") {
		t.Errorf("Accept = %q", accept)
	}
	if body["output"] != "png" || body["size"] != float64(256) {
		t.Errorf("body = %v", body)
	}
	if !bytes.Equal(qr.PNG, image) || qr.Payload != "QRTEXT" {
		t.Errorf("png = %d bytes, payload %q", len(qr.PNG), qr.Payload)
	}
}

func TestGenerateQrErrors(t *testing.T) {
	cases := []struct {
		status   int
		body     string
		sentinel error
	}{
		{402, `{"result":"QR_FREE_LIMIT_REACHED","message":"m","limit":100,"reset_at":"2026-12-13T17:00:00.000Z"}`, s2serrors.QR_FREE_LIMIT_REACHED},
		{400, `{"result":"QR_AMOUNT_LOCKED","message":"m"}`, s2serrors.QR_AMOUNT_LOCKED},
		{429, `{"result":"RATE_LIMITED","message":"m","retry_after":12}`, s2serrors.RATE_LIMITED},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))
		c := New("KEY", WithBaseURL(srv.URL), WithMaxRetries(-1))
		_, err := c.GenerateQr(context.Background(), model.QrGenerateInput{Type: model.QrTypePromptPay})
		srv.Close()

		if !goerrors.Is(err, tc.sentinel) {
			t.Errorf("err = %v, want %v", err, tc.sentinel)
			continue
		}
		var apiErr *s2serrors.Error
		goerrors.As(err, &apiErr)
		if apiErr.StatusCode != tc.status {
			t.Errorf("%s status = %d", apiErr.Code, apiErr.StatusCode)
		}
		if apiErr.Code == s2serrors.CodeRateLimited && apiErr.RetryAfter != 12*time.Second {
			t.Errorf("RetryAfter = %v, want 12s", apiErr.RetryAfter)
		}
		if apiErr.Code == s2serrors.CodeQRFreeLimitReached && apiErr.Details["limit"] != float64(100) {
			t.Errorf("Details = %v", apiErr.Details)
		}
	}
}

// A url output creates a public link, so a retried gateway error must not
// leave a second one behind; other outputs are retried as usual.
func TestGenerateQrURLIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"result":"SERVICE_ERROR","message":"down"}`)
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL), WithMaxRetries(2), WithRetryBackoff(time.Millisecond))
	c.GenerateQr(context.Background(), model.QrGenerateInput{Type: model.QrTypePromptPay, Output: model.QrOutputURL})
	if got := calls.Load(); got != 1 {
		t.Errorf("url output calls = %d, want 1", got)
	}

	calls.Store(0)
	c.GenerateQr(context.Background(), model.QrGenerateInput{Type: model.QrTypePromptPay})
	if got := calls.Load(); got != 3 {
		t.Errorf("payload output calls = %d, want 3", got)
	}
}

func TestDisableQrLink(t *testing.T) {
	var method, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		if strings.HasSuffix(path, "/missing") {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"result":"QR_NOT_EXIST","message":"QR not exist."}`)
			return
		}
		io.WriteString(w, `{"id":"8bVxq3KdT2m","disabled":true}`)
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	resp, err := c.DisableQrLink(context.Background(), "8bVxq3KdT2m")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodDelete || path != "/qr/v1/8bVxq3KdT2m" {
		t.Errorf("request = %s %s", method, path)
	}
	if resp.ID != "8bVxq3KdT2m" || !resp.Disabled {
		t.Errorf("resp = %+v", resp)
	}

	if _, err := c.DisableQrLink(context.Background(), "missing"); !goerrors.Is(err, s2serrors.QR_NOT_EXIST) {
		t.Errorf("err = %v, want QR_NOT_EXIST", err)
	}
	if _, err := c.DisableQrLink(context.Background(), ""); !goerrors.Is(err, s2serrors.VALIDATE_ERROR) {
		t.Errorf("empty id err = %v, want VALIDATE_ERROR", err)
	}
}

func TestIncludeNames(t *testing.T) {
	var form map[string][]string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		form, body = nil, nil
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			r.ParseMultipartForm(1 << 20)
			form = r.MultipartForm.Value
		} else {
			json.NewDecoder(r.Body).Decode(&body)
		}
		io.WriteString(w, `{"kind":"bank",`+bankOK[1:])
	}))
	defer srv.Close()

	c := New("KEY", WithBaseURL(srv.URL))
	ctx := context.Background()

	// Left out unless set.
	if _, err := c.ScanSlipByFile(ctx, pngBytes(t)); err != nil {
		t.Fatal(err)
	}
	if _, ok := form["include_names"]; ok {
		t.Error("include_names sent without IncludeNames")
	}
	if _, err := c.ScanSlipByBase64(ctx, "QUJD"); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["include_names"]; ok {
		t.Error("include_names sent without IncludeNames")
	}

	if _, err := c.ScanSlipByFile(ctx, pngBytes(t), IncludeNames(false)); err != nil {
		t.Fatal(err)
	}
	if got := form["include_names"]; len(got) != 1 || got[0] != "false" {
		t.Errorf("form include_names = %v, want [false]", got)
	}
	if _, err := c.ScanSlipByBase64(ctx, "QUJD", IncludeNames(false)); err != nil {
		t.Fatal(err)
	}
	if body["include_names"] != false || body["payload"] != "data:image/jpeg;base64,QUJD" {
		t.Errorf("body = %v", body)
	}
	if _, err := c.ScanSlipByImage(ctx, pngBytes(t), IncludeNames(true)); err != nil {
		t.Fatal(err)
	}
	if body["include_names"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestPostPaidErrors(t *testing.T) {
	cases := []struct {
		code     string
		status   int
		sentinel error
	}{
		{"ACCOUNT_SUSPENDED", 403, s2serrors.ACCOUNT_SUSPENDED},
		{"CREDIT_LIMIT_REACHED", 402, s2serrors.CREDIT_LIMIT_REACHED},
	}
	for _, tc := range cases {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(tc.status)
			io.WriteString(w, `{"result":"`+tc.code+`","message":"m"}`)
		}))
		_, err := New("KEY", WithBaseURL(srv.URL)).ScanSlipByPayload(context.Background(), "QR")
		srv.Close()

		if !goerrors.Is(err, tc.sentinel) {
			t.Errorf("err = %v, want %v", err, tc.sentinel)
		}
		if calls.Load() != 1 {
			t.Errorf("%s was retried %d times", tc.code, calls.Load()-1)
		}
	}
}
