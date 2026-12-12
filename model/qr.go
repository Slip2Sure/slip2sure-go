package model

import "encoding/json"

// QrType is a kind of receiving QR code GenerateQr can create. Which QrData
// fields apply depends on it.
type QrType string

const (
	// QrTypePromptPay uses one of Phone, NationalID or EwalletID.
	QrTypePromptPay QrType = "PROMPTPAY"
	// QrTypeTruemoney uses Phone and, optionally, Message.
	QrTypeTruemoney QrType = "TRUEMONEY"
	// QrTypeBiller uses BillerID, Ref1, Ref2, TerminalID and ReferenceLabel.
	QrTypeBiller QrType = "BILLER"
	// QrTypeKShop uses ShopID (KB + 12 digits).
	QrTypeKShop QrType = "KSHOP"
	// QrTypeMaeManee uses ShopID (15 digits) and, optionally, TerminalID.
	QrTypeMaeManee QrType = "MAE_MANEE"
	// QrTypeTungNgern uses ShopID and MerchantName.
	QrTypeTungNgern QrType = "TUNGNGERN"
	// QrTypeClone takes a shop's existing QR code, as Payload (its text) or
	// Image / ImageFile (a picture of it), and fills in the amount.
	QrTypeClone QrType = "CLONE"
)

// QrKind is what a generated QR code pays into, as the API identified it. A
// kind this SDK predates is kept as is.
type QrKind string

const (
	QrKindPromptPayPhone      QrKind = "PROMPTPAY_PHONE"
	QrKindPromptPayNationalID QrKind = "PROMPTPAY_NATIONAL_ID"
	QrKindPromptPayEwallet    QrKind = "PROMPTPAY_EWALLET"
	QrKindTruemoney           QrKind = "TRUEMONEY"
	QrKindKShop               QrKind = "KSHOP"
	QrKindMaeManee            QrKind = "MAE_MANEE"
	QrKindTungNgern           QrKind = "TUNGNGERN"
	QrKindBiller              QrKind = "BILLER"
	QrKindUnknown             QrKind = "UNKNOWN"
)

// QrOutput is what GenerateQr returns besides the QR text. A PNG file is
// served by GenerateQrPng instead, since that response is an image.
type QrOutput string

const (
	// QrOutputPayload returns the QR text only.
	QrOutputPayload QrOutput = "payload"
	// QrOutputBase64 also returns a PNG as a data URL, in Image.
	QrOutputBase64 QrOutput = "base64"
	// QrOutputURL also stores the image behind a permanent link, in URL,
	// which DisableQrLink closes by ID.
	QrOutputURL QrOutput = "url"
)

// QrData is who a QR code pays. Leave unused fields empty.
type QrData struct {
	// Phone is a mobile number for PROMPTPAY / TRUEMONEY
	// ("081-234-5678" and "+66..." are accepted).
	Phone string `json:"phone,omitempty"`
	// NationalID is a 13-digit national ID or tax ID for PROMPTPAY.
	NationalID string `json:"national_id,omitempty"`
	// EwalletID is a 15-digit e-Wallet ID for PROMPTPAY.
	EwalletID string `json:"ewallet_id,omitempty"`
	// Message is a note to the payer for TRUEMONEY, at most 24 characters.
	Message string `json:"message,omitempty"`
	// BillerID is a 15-digit Biller ID for BILLER.
	BillerID string `json:"biller_id,omitempty"`
	// Ref1 is Reference 1 for BILLER (1-20 ASCII characters).
	Ref1 string `json:"ref1,omitempty"`
	// Ref2 is Reference 2 for BILLER.
	Ref2 string `json:"ref2,omitempty"`
	// TerminalID is the Terminal ID (tag 62/07) for BILLER / MAE_MANEE.
	TerminalID string `json:"terminal_id,omitempty"`
	// ReferenceLabel is the Reference label (tag 62/05) for BILLER.
	ReferenceLabel string `json:"reference_label,omitempty"`
	// ShopID is the shop for KSHOP (KB + 12 digits), MAE_MANEE (15 digits)
	// and TUNGNGERN (shop code).
	ShopID string `json:"shop_id,omitempty"`
	// MerchantName is the shop's name in English for TUNGNGERN.
	MerchantName string `json:"merchant_name,omitempty"`
	// Payload is the text of the shop's existing QR code, for CLONE.
	Payload string `json:"payload,omitempty"`
	// Image is a picture of the shop's existing QR code for CLONE, as base64
	// or a data URL, under 5 MiB.
	Image string `json:"image,omitempty"`
	// ImageFile is Image as raw PNG / JPEG bytes; the SDK base64 encodes it
	// into Image. Set one or the other.
	ImageFile []byte `json:"-"`
}

// QrGenerateInput is the input of GenerateQr and GenerateQrPng.
type QrGenerateInput struct {
	Type QrType `json:"type"`
	Data QrData `json:"data"`
	// Amount in baht, at most 2 decimal places, such as "150" or "150.00".
	// Empty lets the payer enter it.
	Amount json.Number `json:"amount,omitempty"`
	// Output is what to return besides the QR text; empty leaves the API
	// default. GenerateQrPng ignores it.
	Output QrOutput `json:"output,omitempty"`
	// Size is the image width in pixels for base64 / PNG output: 128-2048.
	// Zero leaves the API default of 512.
	Size int `json:"size,omitempty"`
}

// Slip2SureQr is a generated receiving QR code.
type Slip2SureQr struct {
	// Payload is the QR text (Thai QR Payment / EMVCo).
	Payload string `json:"payload"`
	Kind    QrKind `json:"kind"`
	// Amount is the amount in the QR, such as "150.00", or nil when the
	// payer enters it.
	Amount *string `json:"amount"`
	// Target is who is paid: phone, national ID, e-Wallet ID or the shop's
	// ref1.
	Target *string `json:"target"`
	// SourcePayload is the shop's original QR text as read, for CLONE.
	SourcePayload string `json:"source_payload,omitempty"`
	// Image is the PNG as a data URL, for QrOutputBase64.
	Image string `json:"image,omitempty"`
	// ID is the link's ID, for QrOutputURL; pass it to DisableQrLink.
	ID string `json:"id,omitempty"`
	// URL is the permanent image link (WebP, 1024 px), for QrOutputURL.
	// Append ".png" for a PNG.
	URL string `json:"url,omitempty"`
	// FreeRemaining is how many free QR codes are left today, from the
	// x-qr-free-remaining header. Nil for accounts without a daily quota.
	FreeRemaining *int `json:"-"`
}

// Slip2SureQrPng is a generated receiving QR code as a PNG file.
type Slip2SureQrPng struct {
	// PNG is the PNG file's bytes.
	PNG []byte
	// Payload is the QR text, from the x-qr-payload header.
	Payload string
	// FreeRemaining is as in Slip2SureQr.
	FreeRemaining *int
}

// Slip2SureQrDisabled is the response of DisableQrLink.
type Slip2SureQrDisabled struct {
	ID       string `json:"id"`
	Disabled bool   `json:"disabled"`
}
