package slip2surego

// Application management. Every endpoint here authenticates with the User API
// Token, so the client needs WithUserApiToken; the Application API Key cannot
// authenticate them.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
)

const managementPath = "/management/application"

// GetApplications lists the user's active applications.
func (cfg *Slip2SureAPI) GetApplications(ctx context.Context) ([]model.Slip2SureApplication, error) {
	var resp []model.Slip2SureApplication
	err := cfg.requestJSON(ctx, requestSpec{
		method:    http.MethodGet,
		path:      managementPath,
		auth:      authUserToken,
		retryable: true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetApplication returns one application by ID.
func (cfg *Slip2SureAPI) GetApplication(ctx context.Context, appID string) (*model.Slip2SureApplication, error) {
	path, err := applicationPath(appID, "")
	if err != nil {
		return nil, err
	}

	var resp model.Slip2SureApplication
	err = cfg.requestJSON(ctx, requestSpec{
		method:    http.MethodGet,
		path:      path,
		auth:      authUserToken,
		retryable: true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// CreateApplication creates an application and returns it with its API key.
//
// The API key is returned in full only here, so store it before discarding
// the response. This call is never retried automatically, because a retried
// gateway error could create a second application.
func (cfg *Slip2SureAPI) CreateApplication(ctx context.Context, input model.Slip2SureApplicationInput) (*model.Slip2SureApplication, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	var resp model.Slip2SureApplication
	err = cfg.requestJSON(ctx, requestSpec{
		method:      http.MethodPost,
		path:        managementPath,
		contentType: "application/json",
		body:        body,
		auth:        authUserToken,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// UpdateApplication replaces an application's name, description and IP
// whitelist.
func (cfg *Slip2SureAPI) UpdateApplication(ctx context.Context, appID string, input model.Slip2SureApplicationInput) (*model.Slip2SureApplication, error) {
	path, err := applicationPath(appID, "")
	if err != nil {
		return nil, err
	}

	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	var resp model.Slip2SureApplication
	err = cfg.requestJSON(ctx, requestSpec{
		method:      http.MethodPut,
		path:        path,
		contentType: "application/json",
		body:        body,
		auth:        authUserToken,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// DeleteApplication deletes an application. It cannot be undone through the
// API.
func (cfg *Slip2SureAPI) DeleteApplication(ctx context.Context, appID string) error {
	path, err := applicationPath(appID, "")
	if err != nil {
		return err
	}

	// The API answers 204 with no body on success.
	return cfg.requestJSON(ctx, requestSpec{
		method:         http.MethodDelete,
		path:           path,
		auth:           authUserToken,
		allowEmptyBody: true,
	}, nil)
}

// GetApplicationAPIKey returns an application's current API key.
func (cfg *Slip2SureAPI) GetApplicationAPIKey(ctx context.Context, appID string) (*model.Slip2SureAPIKey, error) {
	path, err := applicationPath(appID, "/api_key")
	if err != nil {
		return nil, err
	}

	var resp model.Slip2SureAPIKey
	err = cfg.requestJSON(ctx, requestSpec{
		method:    http.MethodGet,
		path:      path,
		auth:      authUserToken,
		retryable: true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// RotateApplicationAPIKey issues a new API key and invalidates the old one
// immediately. The new key is returned in full only here.
//
// This call is never retried automatically: a retried gateway error could
// rotate the key twice and discard the key the first attempt returned.
func (cfg *Slip2SureAPI) RotateApplicationAPIKey(ctx context.Context, appID string) (*model.Slip2SureAPIKey, error) {
	path, err := applicationPath(appID, "/api_key/rotate")
	if err != nil {
		return nil, err
	}

	var resp model.Slip2SureAPIKey
	err = cfg.requestJSON(ctx, requestSpec{
		method: http.MethodPost,
		path:   path,
		auth:   authUserToken,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// applicationPath builds a management path for appID, escaping it so an ID
// containing a slash cannot reach a different endpoint.
func applicationPath(appID, suffix string) (string, error) {
	if appID == "" {
		return "", s2serrors.New(s2serrors.CodeValidateError, "application ID is empty", 0)
	}
	return managementPath + "/" + url.PathEscape(appID) + suffix, nil
}
