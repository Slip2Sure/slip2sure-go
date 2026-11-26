package slip2surego

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
)

// Version is this SDK's version, reported in the User-Agent header.
const Version = "2.0.0"

const userAgent = "slip2sure-go/" + Version

// supportedImageTypes are the MIME types the API accepts. Anything else is
// rejected locally so the caller gets a clear error without a round trip.
var supportedImageTypes = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
}

// dataURLPrefix matches the "data:image/png;base64," preamble that browsers
// prepend, which the API does not accept.
var dataURLPrefix = regexp.MustCompile(`^data:[^;,]*(;[^;,]*)*,`)

// detectImage identifies raw by its magic bytes and returns the MIME type and
// file extension to upload it under.
func detectImage(raw []byte) (mimeType, extension string, err error) {
	if len(raw) == 0 {
		return "", "", s2serrors.New(s2serrors.CodeFileRequired, "image is empty", 0)
	}

	detected := mimetype.Detect(raw).String()
	// Detect can append parameters such as "; charset=utf-8".
	if index := strings.IndexByte(detected, ';'); index != -1 {
		detected = detected[:index]
	}

	ext, ok := supportedImageTypes[detected]
	if !ok {
		return "", "", s2serrors.New(
			s2serrors.CodeFileNotSupported,
			fmt.Sprintf("file not supported (PNG/JPEG only), detected %s", detected),
			0,
		)
	}

	return detected, ext, nil
}

// multipartImage builds a multipart body carrying image under the "image"
// field, and returns it with the Content-Type to send it under.
func multipartImage(image []byte) (body []byte, contentType string, err error) {
	mimeType, extension, err := detectImage(image)
	if err != nil {
		return nil, "", err
	}

	filename, err := uuid.NewV7()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate filename: %w", err)
	}

	buffer := &bytes.Buffer{}
	writer := multipart.NewWriter(buffer)

	// Built by hand rather than with CreateFormFile so the part carries the
	// detected Content-Type; CreateFormFile hardcodes application/octet-stream.
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{
		fmt.Sprintf(`form-data; name="image"; filename="%s%s"`, filename.String(), extension),
	}
	header["Content-Type"] = []string{mimeType}

	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create form file: %w", err)
	}
	if _, err := part.Write(image); err != nil {
		return nil, "", fmt.Errorf("failed to write image: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("failed to close writer: %w", err)
	}

	return buffer.Bytes(), writer.FormDataContentType(), nil
}

// scanImage posts an image to path and decodes the response into out.
func (cfg *Slip2SureAPI) scanImage(ctx context.Context, path string, image []byte, out any) error {
	body, contentType, err := multipartImage(image)
	if err != nil {
		return err
	}

	return cfg.requestJSON(ctx, requestSpec{
		method:      http.MethodPost,
		path:        path,
		contentType: contentType,
		body:        body,
		auth:        authAPIKey,
		retryable:   true,
	}, out)
}

// scanPayload posts a JSON {"payload": ...} body to path.
func (cfg *Slip2SureAPI) scanPayload(ctx context.Context, path, payload string, out any) error {
	body, err := json.Marshal(map[string]string{"payload": payload})
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	return cfg.requestJSON(ctx, requestSpec{
		method:      http.MethodPost,
		path:        path,
		contentType: "application/json",
		body:        body,
		auth:        authAPIKey,
		retryable:   true,
	}, out)
}

// ScanTruemoneySlip verifies a TrueMoney Wallet slip image against the v2
// endpoint, which also returns the slip's payload and both parties' names.
//
// The image must be PNG or JPEG; its format is detected from its contents,
// not a filename.
func (cfg *Slip2SureAPI) ScanTruemoneySlip(ctx context.Context, image []byte) (*model.Slip2SureTruemoney, error) {
	var resp model.Slip2SureTruemoney
	if err := cfg.scanImage(ctx, "/truemoney/v2/verify", image, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanTruemoneySlipV1 verifies a TrueMoney Wallet slip image against the v1
// endpoint.
//
// Deprecated: use ScanTruemoneySlip, which calls v2. v1 omits Payload,
// AccountFromName and AccountToName.
func (cfg *Slip2SureAPI) ScanTruemoneySlipV1(ctx context.Context, image []byte) (*model.Slip2SureTruemoney, error) {
	var resp model.Slip2SureTruemoney
	if err := cfg.scanImage(ctx, "/truemoney/v1/verify", image, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByPayload verifies a bank slip from the payload encoded in its
// QR code.
func (cfg *Slip2SureAPI) ScanBankSlipByPayload(ctx context.Context, payload string) (*model.Slip2SureBankSlip, error) {
	if payload == "" {
		return nil, s2serrors.New(s2serrors.CodeValidateError, "payload is empty", 0)
	}

	var resp model.Slip2SureBankSlip
	if err := cfg.scanPayload(ctx, "/bank/v0/verifyByPayload", payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByFile verifies a bank slip from its image, for when the QR
// code has not been decoded yet.
//
// The image must be PNG or JPEG; its format is detected from its contents,
// not a filename.
func (cfg *Slip2SureAPI) ScanBankSlipByFile(ctx context.Context, image []byte) (*model.Slip2SureBankSlip, error) {
	var resp model.Slip2SureBankSlip
	if err := cfg.scanImage(ctx, "/bank/v0/verifyByFile", image, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByBase64 verifies a bank slip from a base64 encoded image.
//
// A "data:image/png;base64," prefix is stripped if present, since the API
// expects the bare encoding.
func (cfg *Slip2SureAPI) ScanBankSlipByBase64(ctx context.Context, encoded string) (*model.Slip2SureBankSlip, error) {
	encoded = strings.TrimSpace(dataURLPrefix.ReplaceAllString(strings.TrimSpace(encoded), ""))
	if encoded == "" {
		return nil, s2serrors.New(s2serrors.CodeValidateError, "base64 image is empty", 0)
	}

	var resp model.Slip2SureBankSlip
	if err := cfg.scanPayload(ctx, "/bank/v0/verifyByBase64", encoded, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByImage verifies a bank slip by base64 encoding image and
// sending it to the base64 endpoint.
//
// Prefer ScanBankSlipByFile, which uploads the bytes directly and avoids the
// roughly one third size increase of base64. This exists for callers whose
// infrastructure cannot send multipart bodies.
func (cfg *Slip2SureAPI) ScanBankSlipByImage(ctx context.Context, image []byte) (*model.Slip2SureBankSlip, error) {
	if _, _, err := detectImage(image); err != nil {
		return nil, err
	}
	return cfg.ScanBankSlipByBase64(ctx, base64.StdEncoding.EncodeToString(image))
}
