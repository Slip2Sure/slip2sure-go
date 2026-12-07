package model

// Slip2SureApplication is an application belonging to the authenticated user.
type Slip2SureApplication struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Usage is how many verifications this application has made.
	Usage float64 `json:"usage"`
	// WhitelistIPs are the IPs allowed to use this application's API key.
	// A single "*" entry allows every IP.
	WhitelistIPs []string `json:"whitelist_ips"`
	// APIVersion is the API version used for this application's requests
	// that send no x-api-version header (this SDK always sends one). Empty
	// from API servers older than versioning.
	APIVersion string `json:"api_version,omitempty"`
	CreatedAt  Time   `json:"created_at"`
	UpdatedAt  Time   `json:"updated_at"`

	// APIKey is set only by CreateApplication, which is the one response
	// that returns it in full. Use GetApplicationAPIKey otherwise.
	APIKey string `json:"api_key,omitempty"`
}

// Slip2SureApplicationInput is the body for creating or updating an
// application. Every field but APIVersion is required by the API.
type Slip2SureApplicationInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// WhitelistIPs are the IPs allowed to use the application's API key.
	// Use []string{"*"} to allow every IP.
	WhitelistIPs []string `json:"whitelist_ips"`
	// APIVersion is the API version for requests without x-api-version,
	// e.g. "2026-12-08". Empty: the latest on create, unchanged on update.
	APIVersion string `json:"api_version,omitempty"`
}

// Slip2SureAPIKey is an application's API key.
type Slip2SureAPIKey struct {
	APIKey string `json:"api_key"`
}
