package mythic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// LoginResponse represents the response from a login mutation.
type LoginResponse struct {
	Login struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID       int    `json:"id"`
			Username string `json:"username"`
		} `json:"user"`
	} `json:"login"`
}

// CreateAPITokenResponse represents the response from creating an API token.
type CreateAPITokenResponse struct {
	CreateAPIToken struct {
		ID         int    `json:"id"`
		TokenValue string `json:"token_value"`
		Active     bool   `json:"active"`
	} `json:"createAPIToken"`
}

// Login authenticates the client with the Mythic server.
// It uses the credentials provided in the client configuration.
// After successful login, the client is marked as authenticated.
func (c *Client) Login(ctx context.Context) error {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()

	// If API token is provided, validate it by making a test query
	if c.config.APIToken != "" {
		c.authenticated = true
		// Unlock before making test query to avoid deadlock
		c.authMutex.Unlock()

		// Validate the token by calling GetMe
		_, err := c.GetMe(ctx)

		// Re-lock before modifying state
		c.authMutex.Lock()

		if err != nil {
			c.authenticated = false
			return WrapError("Login", ErrAuthenticationFailed, "invalid API token")
		}
		return nil
	}

	// If access token is already set, we're authenticated
	if c.config.AccessToken != "" {
		c.authenticated = true
		return nil
	}

	// Must have username and password
	if c.config.Username == "" || c.config.Password == "" {
		return WrapError("Login", ErrAuthenticationFailed, "username and password required")
	}

	// Construct auth endpoint URL
	scheme := "https"
	if !c.config.SSL {
		scheme = "http"
	}
	authURL := fmt.Sprintf("%s://%s/auth", scheme, stripScheme(c.config.ServerURL))

	// Prepare login request
	loginReq := map[string]string{
		"username": c.config.Username,
		"password": c.config.Password,
	}

	jsonData, err := json.Marshal(loginReq)
	if err != nil {
		return WrapError("Login", err, "failed to marshal login request")
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", authURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return WrapError("Login", err, "failed to create login request")
	}
	req.Header.Set("Content-Type", "application/json")

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return WrapError("Login", err, "failed to execute login request")
	}
	defer resp.Body.Close() //nolint:errcheck // Response body close error not critical

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return WrapError("Login", err, "failed to read login response")
	}

	// Check status code
	if resp.StatusCode != http.StatusOK {
		return WrapError("Login", ErrAuthenticationFailed, fmt.Sprintf("login failed with status %d: %s", resp.StatusCode, string(body)))
	}

	// Parse response
	var authResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID                     int    `json:"id"`
			UserID                 int    `json:"user_id"`
			Username               string `json:"username"`
			CurrentOperationID     int    `json:"current_operation_id"`
			CurrentOperation       string `json:"current_operation"`
			CurrentOperationBanner string `json:"current_operation_banner_text"`
		} `json:"user"`
	}

	if err := json.Unmarshal(body, &authResp); err != nil {
		return WrapError("Login", err, "failed to parse login response")
	}

	// Check if we got tokens
	if authResp.AccessToken == "" {
		return WrapError("Login", ErrAuthenticationFailed, "no access token returned")
	}

	// Store tokens in config
	c.config.AccessToken = authResp.AccessToken
	c.config.RefreshToken = authResp.RefreshToken
	c.authenticated = true

	// Store current operation ID only if not already pinned/known, so a fresh
	// login after Logout/SetCredentials still resolves it while an existing
	// pinned operation is never silently repointed.
	if authResp.User.CurrentOperationID > 0 && c.currentOperationID == nil {
		id := authResp.User.CurrentOperationID
		c.currentOperationID = &id
	}

	return nil
}

// CreateAPITokenOptions configures a Mythic 4 API token.
type CreateAPITokenOptions struct {
	OperationID int
	OperatorID  int
	Name        string
	Scopes      []string
}

// CreatedAPIToken describes a newly issued Mythic 4 API token. TokenValue is
// only returned once at creation time; Mythic stores only a hash afterwards.
type CreatedAPIToken struct {
	ID          int      `json:"id"`
	TokenValue  string   `json:"token_value"`
	Name        string   `json:"name"`
	OperationID int      `json:"operation_id"`
	OperatorID  int      `json:"operator_id"`
	TokenType   string   `json:"token_type"`
	Scopes      []string `json:"scopes"`
}

// CreateAPIToken creates a new API token using the default wildcard scope
// against the client's current operation.
func (c *Client) CreateAPIToken(ctx context.Context) (string, error) {
	created, err := c.CreateAPITokenWithOptions(ctx, &CreateAPITokenOptions{
		Scopes: []string{"*"},
	})
	if err != nil {
		return "", err
	}
	return created.TokenValue, nil
}

// CreateAPITokenWithOptions creates a Mythic 4 API token with explicit
// operation, owner, name, and scopes. Mythic 4 requires a non-empty scopes
// list and an explicit operation_id.
func (c *Client) CreateAPITokenWithOptions(ctx context.Context, opts *CreateAPITokenOptions) (*CreatedAPIToken, error) {
	if !c.IsAuthenticated() {
		return nil, ErrNotAuthenticated
	}
	if opts == nil {
		return nil, WrapError("CreateAPIToken", ErrInvalidInput, "options are required")
	}
	if len(opts.Scopes) == 0 {
		return nil, WrapError("CreateAPIToken", ErrInvalidInput, "at least one scope is required")
	}

	// The token must be bound to the client's pinned/current operation. An
	// explicit OperationID is treated as a requested operation and rejected if
	// it does not match; zero defaults to the current operation.
	operationID, err := c.resolveOperationFor(ctx, "CreateAPIToken", opts.OperationID)
	if err != nil {
		return nil, err
	}

	argParts := []string{"operation_id: $operation_id", "scopes: $scopes"}
	varParts := []string{"$operation_id: Int!", "$scopes: [String!]!"}
	variables := map[string]interface{}{
		"operation_id": operationID,
		"scopes":       opts.Scopes,
	}
	if opts.OperatorID > 0 {
		argParts = append(argParts, "operator_id: $operator_id")
		varParts = append(varParts, "$operator_id: Int")
		variables["operator_id"] = opts.OperatorID
	}
	if opts.Name != "" {
		argParts = append(argParts, "name: $name")
		varParts = append(varParts, "$name: String")
		variables["name"] = opts.Name
	}

	query := fmt.Sprintf(`mutation CreateAPIToken(%s) {
		createAPIToken(%s) {
			status
			error
			id
			token_value
			name
			operation_id
			operator_id
			token_type
			scopes
		}
	}`, strings.Join(varParts, ", "), strings.Join(argParts, ", "))

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return nil, WrapError("CreateAPIToken", err, "failed to create API token")
	}

	raw, ok := result["createAPIToken"].(map[string]interface{})
	if !ok {
		return nil, WrapError("CreateAPIToken", ErrInvalidResponse, "unexpected response format")
	}
	if status, _ := raw["status"].(string); status != "success" {
		errMsg, _ := raw["error"].(string)
		return nil, WrapError("CreateAPIToken", ErrOperationFailed, errMsg)
	}

	created := &CreatedAPIToken{}
	if v, ok := raw["id"].(float64); ok {
		created.ID = int(v)
	}
	if v, ok := raw["operation_id"].(float64); ok {
		created.OperationID = int(v)
	}
	if v, ok := raw["operator_id"].(float64); ok {
		created.OperatorID = int(v)
	}
	created.TokenValue, _ = raw["token_value"].(string)
	created.Name, _ = raw["name"].(string)
	created.TokenType, _ = raw["token_type"].(string)
	if scopes, ok := raw["scopes"].([]interface{}); ok {
		for _, s := range scopes {
			if str, ok := s.(string); ok {
				created.Scopes = append(created.Scopes, str)
			}
		}
	}
	if created.TokenValue == "" {
		return nil, WrapError("CreateAPIToken", ErrInvalidResponse, "no token value returned")
	}
	if created.OperationID != operationID {
		return nil, WrapError("CreateAPIToken", ErrPermissionDenied,
			fmt.Sprintf("created token belongs to operation %d, not the current operation %d", created.OperationID, operationID))
	}
	return created, nil
}

// GetMe returns information about the currently authenticated user using
// Mythic 4's GraphQL whoami query.
func (c *Client) GetMe(ctx context.Context) (*Operator, error) {
	if !c.IsAuthenticated() {
		return nil, ErrNotAuthenticated
	}

	var query struct {
		Whoami struct {
			Status               string   `graphql:"status"`
			Error                string   `graphql:"error"`
			UserID               int      `graphql:"user_id"`
			Username             string   `graphql:"username"`
			Admin                bool     `graphql:"admin"`
			Active               bool     `graphql:"active"`
			CurrentOperationID   int      `graphql:"current_operation_id"`
			CurrentOperationName string   `graphql:"current_operation"`
			AuthMethod           string   `graphql:"auth_method"`
			Scopes               []string `graphql:"scopes"`
		} `graphql:"whoami"`
	}

	if err := c.executeQuery(ctx, &query, nil); err != nil {
		return nil, WrapError("GetMe", err, "whoami query failed")
	}

	me := query.Whoami
	if me.Status != "success" {
		msg := me.Error
		if msg == "" {
			msg = me.Status
		}
		return nil, WrapError("GetMe", ErrAuthenticationFailed, msg)
	}
	if me.UserID == 0 {
		return nil, WrapError("GetMe", ErrInvalidResponse, "whoami returned no user_id")
	}

	operator := &Operator{
		ID:         me.UserID,
		Username:   me.Username,
		Admin:      me.Admin,
		Active:     me.Active,
		AuthMethod: me.AuthMethod,
		Scopes:     me.Scopes,
	}
	if me.CurrentOperationID > 0 {
		operator.CurrentOperation = &Operation{
			ID:   me.CurrentOperationID,
			Name: me.CurrentOperationName,
		}
		// Record the operation only while none is set. GetMe must never
		// repoint an already pinned/current operation (for example after the
		// server operation guard pinned one or a concurrent call observed a
		// different value).
		c.observeCurrentOperation(me.CurrentOperationID)
	}

	return operator, nil
}

// Operator represents a Mythic operator (user).
type Operator struct {
	ID               int        `json:"id"`
	Username         string     `json:"username"`
	Admin            bool       `json:"admin"`
	Active           bool       `json:"active"`
	AuthMethod       string     `json:"auth_method,omitempty"`
	Scopes           []string   `json:"scopes,omitempty"`
	CurrentOperation *Operation `json:"current_operation,omitempty"`
}

// Operation represents a Mythic operation.
type Operation struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Complete bool   `json:"complete"`
	Webhook  string `json:"webhook,omitempty"`
}

// Logout clears authentication state and credentials.
// Note: This does not revoke tokens on the server.
func (c *Client) Logout() {
	c.ClearCredentials()
}

// ClearCredentials clears all configured username/password and token
// credentials and resets authentication state. Use this to ensure the client
// cannot silently re-authenticate after an explicit logout or failed auth.
func (c *Client) ClearCredentials() {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()

	c.config.Username = ""
	c.config.Password = ""
	c.config.APIToken = ""
	c.config.AccessToken = ""
	c.config.RefreshToken = ""
	c.authenticated = false
	c.currentOperationID = nil
	c.operationPinned = false
}

// SetCredentials updates the username and password used for authentication.
// Call this before Login() to re-authenticate as a different user.
// This also clears any existing tokens so the next Login() performs a fresh
// username/password authentication instead of reusing stale tokens.
func (c *Client) SetCredentials(username, password string) {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()

	c.config.Username = username
	c.config.Password = password
	c.config.AccessToken = ""
	c.config.RefreshToken = ""
	c.config.APIToken = ""
	c.authenticated = false
	c.currentOperationID = nil
	c.operationPinned = false
}

// ClearRefreshToken clears only the refresh token.
// This is primarily for testing scenarios where you need to simulate a missing refresh token.
func (c *Client) ClearRefreshToken() {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()

	c.config.RefreshToken = ""
}

// RefreshAccessToken refreshes the access token using the refresh token.
// This uses the REST /refresh endpoint, not GraphQL.
// Requires both access_token and refresh_token from the initial login.
func (c *Client) RefreshAccessToken(ctx context.Context) error {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()

	if c.config.RefreshToken == "" {
		return WrapError("RefreshAccessToken", ErrAuthenticationFailed, "no refresh token available")
	}

	// Construct refresh endpoint URL
	scheme := "https"
	if !c.config.SSL {
		scheme = "http"
	}
	refreshURL := fmt.Sprintf("%s://%s/refresh", scheme, stripScheme(c.config.ServerURL))

	// Prepare refresh request
	refreshReq := map[string]string{
		"access_token":  c.config.AccessToken,
		"refresh_token": c.config.RefreshToken,
	}

	jsonData, err := json.Marshal(refreshReq)
	if err != nil {
		return WrapError("RefreshAccessToken", err, "failed to marshal refresh request")
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", refreshURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return WrapError("RefreshAccessToken", err, "failed to create refresh request")
	}
	req.Header.Set("Content-Type", "application/json")

	// Mythic 4 requires Authorization: Bearer for the refresh endpoint too.
	// authMutex is already held, so build the headers without re-locking.
	for key, value := range AuthHeaders(c.config.APIToken, c.config.AccessToken) {
		req.Header.Set(key, value)
	}

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return WrapError("RefreshAccessToken", err, "failed to execute refresh request")
	}
	defer resp.Body.Close() //nolint:errcheck // Response body close error not critical

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return WrapError("RefreshAccessToken", err, "failed to read refresh response")
	}

	// Check status code
	if resp.StatusCode != http.StatusOK {
		return WrapError("RefreshAccessToken", ErrAuthenticationFailed, fmt.Sprintf("refresh failed with status %d: %s", resp.StatusCode, string(body)))
	}

	// Parse response (same structure as login response)
	var refreshResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		User         struct {
			ID                     int    `json:"id"`
			UserID                 int    `json:"user_id"`
			Username               string `json:"username"`
			CurrentOperationID     int    `json:"current_operation_id"`
			CurrentOperation       string `json:"current_operation"`
			CurrentOperationBanner string `json:"current_operation_banner_text"`
		} `json:"user"`
	}

	if err := json.Unmarshal(body, &refreshResp); err != nil {
		return WrapError("RefreshAccessToken", err, "failed to parse refresh response")
	}

	// Check if we got tokens
	if refreshResp.AccessToken == "" {
		return WrapError("RefreshAccessToken", ErrAuthenticationFailed, "no access token returned")
	}

	// Validate the operation binding before installing any token. Mythic mints
	// refreshed JWTs from the operator's current database operation, so a
	// changed operation would leave local scoping pinned to the old operation
	// while the new token authorizes requests in the new one.
	responseOpID := refreshResp.User.CurrentOperationID
	currentOpID := 0
	if c.currentOperationID != nil {
		currentOpID = *c.currentOperationID
	}
	if c.operationPinned || currentOpID > 0 {
		if responseOpID <= 0 {
			return WrapError("RefreshAccessToken", ErrPermissionDenied,
				fmt.Sprintf("refresh response did not report an operation for the new token; refusing to replace pins for operation %d", currentOpID))
		}
		if currentOpID <= 0 || responseOpID != currentOpID {
			return WrapError("RefreshAccessToken", ErrPermissionDenied,
				fmt.Sprintf("refreshed token belongs to operation %d, not the client's pinned operation %d; refusing to install new tokens", responseOpID, currentOpID))
		}
	}

	// Update tokens in config only after the operation binding is verified.
	c.config.AccessToken = refreshResp.AccessToken
	c.config.RefreshToken = refreshResp.RefreshToken

	// Record the operation only when none is set; an existing operation was
	// validated above so token refresh can never silently repoint the client.
	if responseOpID > 0 && c.currentOperationID == nil {
		id := responseOpID
		c.currentOperationID = &id
	}

	return nil
}

// EnsureAuthenticated checks if the client is authenticated and attempts to login if not.
func (c *Client) EnsureAuthenticated(ctx context.Context) error {
	if c.IsAuthenticated() {
		return nil
	}

	return c.Login(ctx)
}

// String returns a string representation of the operator.
func (o *Operator) String() string {
	if o.CurrentOperation != nil {
		return fmt.Sprintf("%s (ID: %d, Admin: %t, Operation: %s)",
			o.Username, o.ID, o.Admin, o.CurrentOperation.Name)
	}
	return fmt.Sprintf("%s (ID: %d, Admin: %t)", o.Username, o.ID, o.Admin)
}
