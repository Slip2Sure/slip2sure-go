package slip2surego

// Receiving QR codes. Generating a QR code costs no credit. Accounts with
// credit left, a top-up in the last 30 days, or a post-paid plan are
// unlimited; others get 100 free QR codes a day (QR_FREE_LIMIT_REACHED once
// used up). Each application may call these 120 times a minute, 20 for a
// CLONE sent as an image (RATE_LIMITED).

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
)

const qrPath = "/qr/v1"

// GenerateQr creates a Thai QR Payment code to receive money, optionally with
// the amount filled in.
//
// With Output set to model.QrOutputURL the image is stored and URL is a
// permanent link to it, which DisableQrLink closes. That variant is never
// retried automatically, since a retried gateway error could leave a second
// live link the caller never learns about.
func (cfg *Slip2SureAPI) GenerateQr(ctx context.Context, input model.QrGenerateInput) (*model.Slip2SureQr, error) {
	body, err := qrBody(input)
	if err != nil {
		return nil, err
	}

	respBody, header, err := cfg.request(ctx, requestSpec{
		method:      http.MethodPost,
		path:        qrPath + "/generate",
		contentType: "application/json",
		body:        body,
		auth:        authAPIKey,
		retryable:   input.Output != model.QrOutputURL,
	})
	if err != nil {
		return nil, err
	}

	var resp model.Slip2SureQr
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	resp.FreeRemaining = freeRemaining(header)
	return &resp, nil
}

// GenerateQrPng creates a receiving QR code as a PNG file. It takes the same
// input as GenerateQr; Output is ignored.
func (cfg *Slip2SureAPI) GenerateQrPng(ctx context.Context, input model.QrGenerateInput) (*model.Slip2SureQrPng, error) {
	input.Output = "png"
	body, err := qrBody(input)
	if err != nil {
		return nil, err
	}

	respBody, header, err := cfg.request(ctx, requestSpec{
		method:      http.MethodPost,
		path:        qrPath + "/generate",
		contentType: "application/json",
		accept:      "image/png, application/json",
		body:        body,
		auth:        authAPIKey,
		retryable:   true,
	})
	if err != nil {
		return nil, err
	}

	return &model.Slip2SureQrPng{
		PNG:           respBody,
		Payload:       header.Get("x-qr-payload"),
		FreeRemaining: freeRemaining(header),
	}, nil
}

// DisableQrLink closes a link made by GenerateQr with model.QrOutputURL. The
// image is deleted and the link shows a "QR disabled" picture from then on;
// it cannot be reopened. Closing a closed link again succeeds.
func (cfg *Slip2SureAPI) DisableQrLink(ctx context.Context, id string) (*model.Slip2SureQrDisabled, error) {
	if id == "" {
		return nil, s2serrors.New(s2serrors.CodeValidateError, "QR link ID is empty", 0)
	}

	var resp model.Slip2SureQrDisabled
	err := cfg.requestJSON(ctx, requestSpec{
		method:    http.MethodDelete,
		path:      qrPath + "/" + url.PathEscape(id),
		auth:      authAPIKey,
		retryable: true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// qrBody serialises a QR generation input, base64 encoding Data.ImageFile.
func qrBody(input model.QrGenerateInput) ([]byte, error) {
	if input.Type == "" {
		return nil, s2serrors.New(s2serrors.CodeValidateError, "QR type is empty", 0)
	}
	if len(input.Data.ImageFile) > 0 {
		mimeType, _, err := detectImage(input.Data.ImageFile)
		if err != nil {
			return nil, err
		}
		input.Data.Image = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(input.Data.ImageFile)
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}
	return body, nil
}

// freeRemaining reads x-qr-free-remaining, absent for accounts without a
// daily quota.
func freeRemaining(header http.Header) *int {
	value, err := strconv.Atoi(strings.TrimSpace(header.Get("x-qr-free-remaining")))
	if err != nil || value < 0 {
		return nil
	}
	return &value
}
