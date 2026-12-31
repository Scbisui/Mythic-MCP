//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_Auth_LoginLogout(t *testing.T) {
	setup := SetupE2ETest(t)

	if e2eTokenMode() {
		t.Run("LoginRejectedInTokenMode", func(t *testing.T) {
			username := setup.AuthenticatedUsername
			require.NotEmpty(t, username, "token owner username must be known from whoami")
			_, loginErr := setup.CallMCPTool("mythic_login", map[string]interface{}{
				"username": username,
				"password": "ignored",
			})
			requireToolError(t, "mythic_login", loginErr, "auth_mode")

			// A rejected login must not clear the configured token/session.
			authRes, err := setup.CallMCPTool("mythic_is_authenticated", nil)
			require.NoError(t, err)
			authMeta := requireMetadataMap(t, authRes, "mythic_is_authenticated")
			assert.True(t, mapBool(authMeta, "authenticated"),
				"rejected mythic_login must not clear the API token session")
			logEvidence(t, "mythic_is_authenticated",
				"auth_mode", e2eAuthModeTokenOnly,
				"authenticated_after_rejected_login", mapBool(authMeta, "authenticated"))
		})

		t.Run("IsAuthenticated", func(t *testing.T) {
			result, err := setup.CallMCPTool("mythic_is_authenticated", nil)
			require.NoError(t, err)
			meta := requireMetadataMap(t, result, "mythic_is_authenticated")
			assert.True(t, mapBool(meta, "authenticated"), "API token session should be authenticated")
			logEvidence(t, "mythic_is_authenticated",
				"auth_mode", e2eAuthModeTokenOnly,
				"authenticated", mapBool(meta, "authenticated"))
		})

		t.Run("GetCurrentUser", func(t *testing.T) {
			operationID := setup.OperationID
			require.NotZero(t, operationID, "test operation ID must be known")
			result, err := setup.CallMCPTool("mythic_get_current_user", nil)
			require.NoError(t, err)
			meta := requireMetadataMap(t, result, "mythic_get_current_user")
			username := mapString(meta, "username")
			require.NotEmpty(t, username)
			assert.Equal(t, setup.AuthenticatedUsername, username)
			op := mapGet(meta, "current_operation")
			opMap, _ := op.(map[string]interface{})
			require.NotNil(t, opMap, "current_operation should be present")
			assert.Equal(t, setup.OperationName, mapString(opMap, "name"))
			assert.Equal(t, operationID, mapInt(opMap, "id"),
				"mythic_get_current_user operation_id should match the session operation")
			logEvidence(t, "mythic_get_current_user",
				"auth_mode", e2eAuthModeTokenOnly,
				"user_id", mapGet(meta, "id"),
				"username", username,
				"admin", mapGet(meta, "admin"),
				"active", mapGet(meta, "active"),
				"operator_id", mapGet(meta, "id"),
				"operation_id", mapGet(opMap, "id"),
				"session_operation_id", operationID,
				"operation_name", mapString(opMap, "name"),
				"operation_complete", mapGet(opMap, "complete"))
		})

		t.Run("LogoutRejectedInTokenMode", func(t *testing.T) {
			_, logoutErr := setup.CallMCPTool("mythic_logout", nil)
			requireToolError(t, "mythic_logout", logoutErr, "auth_mode")
			require.Contains(t, strings.ToLower(logoutErr.Error()), "cannot be logged out",
				"token-mode logout should explain API-token sessions cannot be logged out")

			userResult, err := setup.CallMCPTool("mythic_get_current_user", nil)
			require.NoError(t, err, "rejected logout must not break the token session")
			userMeta := requireMetadataMap(t, userResult, "mythic_get_current_user")
			username := mapString(userMeta, "username")
			assert.Equal(t, setup.AuthenticatedUsername, username)
			opMap, _ := mapGet(userMeta, "current_operation").(map[string]interface{})
			require.NotNil(t, opMap, "current_operation should remain present after rejected logout")
			assert.Equal(t, setup.OperationID, mapInt(opMap, "id"))
			logEvidence(t, "mythic_logout",
				"auth_mode", e2eAuthModeTokenOnly,
				"rejected", true,
				"session_username", username,
				"operation_id", mapGet(opMap, "id"),
				"session_operation_id", setup.OperationID)
		})

		t.Run("IsAuthenticatedAfterRejectedLogout", func(t *testing.T) {
			result, err := setup.CallMCPTool("mythic_is_authenticated", nil)
			require.NoError(t, err)
			meta := requireMetadataMap(t, result, "mythic_is_authenticated")
			assert.True(t, mapBool(meta, "authenticated"),
				"token-only session must stay authenticated after rejected logout")
			logEvidence(t, "mythic_is_authenticated",
				"auth_mode", e2eAuthModeTokenOnly,
				"authenticated", mapBool(meta, "authenticated"))
		})
		return
	}

	t.Run("Login", func(t *testing.T) {
		username := e2eUsername()
		result, err := setup.CallMCPTool("mythic_login", map[string]interface{}{
			"username": username,
			"password": os.Getenv("MYTHIC_PASSWORD"),
		})
		require.NoError(t, err)
		require.NotNil(t, result)
		logEvidence(t, "mythic_login", "username", username, "result", responseTextPreview(result))

		authRes, err := setup.CallMCPTool("mythic_is_authenticated", nil)
		require.NoError(t, err)
		authMeta := requireMetadataMap(t, authRes, "mythic_is_authenticated")
		assert.True(t, mapBool(authMeta, "authenticated"))
		logEvidence(t, "mythic_is_authenticated", "authenticated", mapBool(authMeta, "authenticated"))
	})

	t.Run("IsAuthenticated", func(t *testing.T) {
		result, err := setup.CallMCPTool("mythic_is_authenticated", nil)
		require.NoError(t, err)
		meta := requireMetadataMap(t, result, "mythic_is_authenticated")
		assert.True(t, mapBool(meta, "authenticated"), "should be authenticated after login")
		logEvidence(t, "mythic_is_authenticated", "authenticated", mapBool(meta, "authenticated"))
	})

	t.Run("GetCurrentUser", func(t *testing.T) {
		operationID, _ := verifiedOperation(t, setup)
		result, err := setup.CallMCPTool("mythic_get_current_user", nil)
		require.NoError(t, err)
		meta := requireMetadataMap(t, result, "mythic_get_current_user")
		username := mapString(meta, "username")
		require.NotEmpty(t, username)
		assert.Equal(t, e2eUsername(), username)
		op := mapGet(meta, "current_operation")
		opMap, _ := op.(map[string]interface{})
		require.NotNil(t, opMap, "current_operation should be present")
		assert.Equal(t, setup.OperationName, mapString(opMap, "name"))
		assert.Equal(t, operationID, mapInt(opMap, "id"),
			"mythic_get_current_user operation_id should match the session operation")
		logEvidence(t, "mythic_get_current_user",
			"user_id", mapGet(meta, "id"),
			"username", username,
			"admin", mapGet(meta, "admin"),
			"active", mapGet(meta, "active"),
			"operator_id", mapGet(meta, "id"),
			"operation_id", mapGet(opMap, "id"),
			"session_operation_id", operationID,
			"operation_name", mapString(opMap, "name"),
			"operation_complete", mapGet(opMap, "complete"))
	})

	t.Run("Logout", func(t *testing.T) {
		result, err := setup.CallMCPTool("mythic_logout", nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		logEvidence(t, "mythic_logout", "result", responseTextPreview(result))
	})

	t.Run("NotAuthenticatedAfterLogout", func(t *testing.T) {
		result, err := setup.CallMCPTool("mythic_is_authenticated", nil)
		require.NoError(t, err)
		meta := requireMetadataMap(t, result, "mythic_is_authenticated")
		assert.False(t, mapBool(meta, "authenticated"), "should not be authenticated after logout")
		logEvidence(t, "mythic_is_authenticated", "authenticated", mapBool(meta, "authenticated"))
	})
}

func TestE2E_Auth_APITokens(t *testing.T) {
	setup := SetupE2ETest(t)

	if !e2eTokenMode() {
		_, err := setup.CallMCPTool("mythic_login", map[string]interface{}{
			"username": e2eUsername(),
			"password": os.Getenv("MYTHIC_PASSWORD"),
		})
		require.NoError(t, err)
	}

	var tokenID int
	var tokenDeleted bool
	t.Cleanup(func() {
		if tokenID == 0 || tokenDeleted {
			return
		}
		if _, err := setup.CallMCPTool("mythic_delete_api_token", map[string]interface{}{
			"token_id": tokenID,
		}); err != nil {
			t.Logf("WARNING: failed to clean up leaked API token %d: %v", tokenID, err)
		}
	})

	t.Run("CreateAPIToken", func(t *testing.T) {
		operationID, _ := verifiedOperation(t, setup)
		tokenName := fmt.Sprintf("e2e-test-token-%d", time.Now().UnixNano())
		result, err := setup.CallMCPTool("mythic_create_api_token", map[string]interface{}{
			"name":   tokenName,
			"scopes": []interface{}{"*"},
		})
		require.NoError(t, err)
		require.NotNil(t, result)

		meta, ok := result["metadata"].(map[string]interface{})
		require.True(t, ok, "Expected metadata in create api token result")
		val, ok := meta["token_value"].(string)
		require.True(t, ok && val != "", "Expected metadata.token_value to be a non-empty string")

		idFloat, ok := meta["token_id"].(float64)
		require.True(t, ok && idFloat > 0, "Expected metadata.token_id to be returned by mythic_create_api_token")
		tokenID = int(idFloat)
		require.NotZero(t, tokenID, "Expected token_id for created token")

		scopes, _ := meta["scopes"].([]interface{})
		assert.NotEmpty(t, scopes, "created token should report scopes")
		assert.Equal(t, tokenName, mapString(meta, "name"))
		assert.Equal(t, operationID, mapInt(meta, "operation_id"),
			"created API token should be bound to the session operation")
		logEvidence(t, "mythic_create_api_token",
			"auth_mode", setup.AuthMode,
			"authenticated_username", setup.AuthenticatedUsername,
			"token_id", tokenID,
			"name", mapString(meta, "name"),
			"scopes", scopes,
			"operation_id", mapGet(meta, "operation_id"),
			"operator_id", mapGet(meta, "operator_id"),
			"token_value_present", val != "")
	})

	t.Run("DeleteAPIToken", func(t *testing.T) {
		require.NotZero(t, tokenID, "Expected token_id to be set by CreateAPIToken")
		result, err := setup.CallMCPTool("mythic_delete_api_token", map[string]interface{}{
			"token_id": tokenID,
		})
		require.NoError(t, err)
		meta := requireMetadataMap(t, result, "mythic_delete_api_token")
		assert.True(t, mapBool(meta, "success"))
		tokenDeleted = true
		logEvidence(t, "mythic_delete_api_token",
			"auth_mode", setup.AuthMode,
			"token_id", tokenID,
			"success", mapBool(meta, "success"))
	})
}

func TestE2E_Auth_TokenOnlyServerWorksWithoutLogin(t *testing.T) {
	setup := SetupE2ETest(t)

	if e2eTokenMode() {
		require.Equal(t, e2eAuthModeTokenOnly, setup.AuthMode,
			"API token E2E setup must run in token-only mode")
		operationID := setup.OperationID
		require.NotZero(t, operationID, "test operation ID must be known")
		require.NotEmpty(t, setup.AuthenticatedUsername, "token owner username must be known from whoami")

		me, err := setup.MythicClient.GetMe(setup.Ctx)
		require.NoError(t, err)
		require.NotNil(t, me.CurrentOperation)
		assert.Equal(t, operationID, me.CurrentOperation.ID)
		assert.Equal(t, setup.AuthenticatedUsername, me.Username)
		assert.Equal(t, setup.OperationName, me.CurrentOperation.Name)
		logEvidence(t, "mythic_get_current_user",
			"auth_mode", e2eAuthModeTokenOnly,
			"user_id", me.ID,
			"username", me.Username,
			"admin", me.Admin,
			"operation_id", me.CurrentOperation.ID,
			"session_operation_id", operationID,
			"operation_name", me.CurrentOperation.Name)

		userResult, err := setup.CallMCPTool("mythic_get_current_user", nil)
		require.NoError(t, err)
		userMeta := requireMetadataMap(t, userResult, "mythic_get_current_user(token-only)")
		assert.Equal(t, setup.AuthenticatedUsername, mapString(userMeta, "username"))
		opMap, _ := mapGet(userMeta, "current_operation").(map[string]interface{})
		require.NotNil(t, opMap, "token-only current_operation should be present")
		assert.Equal(t, setup.OperationName, mapString(opMap, "name"))
		assert.Equal(t, operationID, mapInt(opMap, "id"),
			"token-only current user operation_id should match the session operation")
		logEvidence(t, "mythic_get_current_user",
			"auth_mode", e2eAuthModeTokenOnly,
			"user_id", mapGet(userMeta, "id"),
			"username", mapString(userMeta, "username"),
			"operation_id", mapGet(opMap, "id"),
			"session_operation_id", operationID,
			"operation_name", mapString(opMap, "name"))

		authResult, err := setup.CallMCPTool("mythic_is_authenticated", nil)
		require.NoError(t, err)
		authMeta := requireMetadataMap(t, authResult, "mythic_is_authenticated(token-only)")
		assert.True(t, mapBool(authMeta, "authenticated"), "token-only session should be authenticated")
		logEvidence(t, "mythic_is_authenticated",
			"auth_mode", e2eAuthModeTokenOnly,
			"authenticated", mapBool(authMeta, "authenticated"))

		// mythic_login is rejected in token mode and must not break the session.
		_, loginErr := setup.CallMCPTool("mythic_login", map[string]interface{}{
			"username": "ignored",
			"password": "ignored",
		})
		requireToolError(t, "mythic_login(token-only)", loginErr, "auth_mode")

		readAgain, err := setup.CallMCPTool("mythic_get_current_user", nil)
		require.NoError(t, err)
		againMeta := requireMetadataMap(t, readAgain, "mythic_get_current_user(token-only, again)")
		assert.Equal(t, setup.AuthenticatedUsername, mapString(againMeta, "username"))
		againOpMap, _ := mapGet(againMeta, "current_operation").(map[string]interface{})
		require.NotNil(t, againOpMap, "token-only current_operation should still be present")
		assert.Equal(t, operationID, mapInt(againOpMap, "id"))
		logEvidence(t, "mythic_get_current_user",
			"auth_mode", e2eAuthModeTokenOnly,
			"after_rejected_login_username", mapString(againMeta, "username"),
			"operation_id", mapGet(againOpMap, "id"))

		// A scoped data tool must work on the token-only server.
		hostsResult, err := setup.CallMCPTool("mythic_get_hosts", map[string]interface{}{})
		require.NoError(t, err)
		hosts := requireContentList(t, hostsResult, "mythic_get_hosts(token-only)")
		requireItemsInOperation(t, "mythic_get_hosts", hosts, operationID, "token_only_primary_hosts")
		logEvidence(t, "mythic_get_hosts",
			"auth_mode", e2eAuthModeTokenOnly,
			"operation_id", operationID,
			"session_operation_id", operationID,
			"count", len(hosts))

		// An explicit operation_id within the token's bound operation is
		// accepted and forwarded to Mythic.
		explicitResult, err := setup.CallMCPTool("mythic_get_hosts", map[string]interface{}{
			"operation_id": operationID,
		})
		require.NoError(t, err)
		explicitHosts := requireContentList(t, explicitResult, "mythic_get_hosts(token-only explicit operation_id)")
		requireItemsInOperation(t, "mythic_get_hosts", explicitHosts, operationID, "token_only_explicit_operation")
		logEvidence(t, "mythic_get_hosts",
			"auth_mode", e2eAuthModeTokenOnly,
			"requested_operation_id", operationID,
			"count", len(explicitHosts))
		return
	}

	_, err := setup.CallMCPTool("mythic_login", map[string]interface{}{
		"username": e2eUsername(),
		"password": os.Getenv("MYTHIC_PASSWORD"),
	})
	require.NoError(t, err)

	me, err := setup.MythicClient.GetMe(setup.Ctx)
	require.NoError(t, err)
	require.NotNil(t, me.CurrentOperation)
	operationID, _ := verifiedOperation(t, setup)
	assert.Equal(t, operationID, me.CurrentOperation.ID)
	logEvidence(t, "mythic_get_current_user",
		"user_id", me.ID,
		"username", me.Username,
		"admin", me.Admin,
		"operation_id", me.CurrentOperation.ID,
		"session_operation_id", operationID,
		"operation_name", me.CurrentOperation.Name)

	var tokenID int
	var tokenDeleted bool
	t.Cleanup(func() {
		if tokenID == 0 || tokenDeleted {
			return
		}
		if _, err := setup.CallMCPTool("mythic_delete_api_token", map[string]interface{}{
			"token_id": tokenID,
		}); err != nil {
			t.Logf("WARNING: failed to clean up leaked API token %d: %v", tokenID, err)
		}
	})

	tokenName := fmt.Sprintf("e2e-token-only-%d", time.Now().UnixNano())
	result, err := setup.CallMCPTool("mythic_create_api_token", map[string]interface{}{
		"name":   tokenName,
		"scopes": []interface{}{"*"},
	})
	require.NoError(t, err)
	require.NotNil(t, result)

	meta, ok := result["metadata"].(map[string]interface{})
	require.True(t, ok, "Expected metadata in create api token result")
	tokenValue, ok := meta["token_value"].(string)
	require.True(t, ok && tokenValue != "", "Expected metadata.token_value to be a non-empty string")
	idFloat, ok := meta["token_id"].(float64)
	require.True(t, ok && idFloat > 0, "Expected metadata.token_id to be returned by mythic_create_api_token")
	tokenID = int(idFloat)
	scopes, _ := meta["scopes"].([]interface{})
	assert.Equal(t, operationID, mapInt(meta, "operation_id"),
		"created API token should be bound to the session operation")
	logEvidence(t, "mythic_create_api_token",
		"token_id", tokenID,
		"name", mapString(meta, "name"),
		"scopes", scopes,
		"operation_id", mapGet(meta, "operation_id"),
		"operator_id", mapGet(meta, "operator_id"),
		"token_value_present", tokenValue != "")

	// Start a second MCP server configured with MYTHIC_API_TOKEN only (no
	// username/password) and verify a read tool works without mythic_login.
	tokenSetup := SetupTokenOnlyMCPServer(t, tokenValue)

	readResult, err := tokenSetup.CallMCPTool("mythic_get_current_user", nil)
	require.NoError(t, err)
	require.NotNil(t, readResult)
	readMeta := requireMetadataMap(t, readResult, "mythic_get_current_user(token-only)")
	assert.Equal(t, me.Username, mapString(readMeta, "username"))
	opMap, _ := mapGet(readMeta, "current_operation").(map[string]interface{})
	require.NotNil(t, opMap, "token-only current_operation should be present")
	assert.Equal(t, setup.OperationName, mapString(opMap, "name"))
	assert.Equal(t, operationID, mapInt(opMap, "id"),
		"token-only current user operation_id should match the session operation")
	logEvidence(t, "mythic_get_current_user",
		"auth_mode", "token_only",
		"user_id", mapGet(readMeta, "id"),
		"username", mapString(readMeta, "username"),
		"operation_id", mapGet(opMap, "id"),
		"session_operation_id", operationID,
		"operation_name", mapString(opMap, "name"))

	// In token mode the session is authenticated lazily by the first call, so
	// mythic_is_authenticated should report true without mythic_login.
	authResult, err := tokenSetup.CallMCPTool("mythic_is_authenticated", nil)
	require.NoError(t, err)
	authMeta := requireMetadataMap(t, authResult, "mythic_is_authenticated(token-only)")
	assert.True(t, mapBool(authMeta, "authenticated"), "token-only session should be authenticated")
	logEvidence(t, "mythic_is_authenticated",
		"auth_mode", "token_only",
		"authenticated", mapBool(authMeta, "authenticated"))

	// mythic_login is rejected in token mode and must not break the session.
	_, err = tokenSetup.CallMCPTool("mythic_login", map[string]interface{}{
		"username": "ignored",
		"password": "ignored",
	})
	requireToolError(t, "mythic_login(token-only)", err, "auth_mode")

	readAgain, err := tokenSetup.CallMCPTool("mythic_get_current_user", nil)
	require.NoError(t, err)
	againMeta := requireMetadataMap(t, readAgain, "mythic_get_current_user(token-only, again)")
	assert.Equal(t, me.Username, mapString(againMeta, "username"))
	againOpMap, _ := mapGet(againMeta, "current_operation").(map[string]interface{})
	require.NotNil(t, againOpMap, "token-only current_operation should still be present")
	assert.Equal(t, operationID, mapInt(againOpMap, "id"))
	logEvidence(t, "mythic_get_current_user",
		"auth_mode", "token_only",
		"after_rejected_login_username", mapString(againMeta, "username"),
		"operation_id", mapGet(againOpMap, "id"))

	// A scoped data tool must work on the token-only server.
	hostsResult, err := tokenSetup.CallMCPTool("mythic_get_hosts", map[string]interface{}{})
	require.NoError(t, err)
	hosts := requireContentList(t, hostsResult, "mythic_get_hosts(token-only)")
	requireItemsInOperation(t, "mythic_get_hosts", hosts, operationID, "token_only_hosts")
	logEvidence(t, "mythic_get_hosts",
		"auth_mode", "token_only",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"count", len(hosts))

	// An explicit operation_id within the token's bound operation is accepted
	// and forwarded to Mythic.
	explicitResult, err := tokenSetup.CallMCPTool("mythic_get_hosts", map[string]interface{}{
		"operation_id": operationID,
	})
	require.NoError(t, err)
	explicitHosts := requireContentList(t, explicitResult, "mythic_get_hosts(token-only explicit operation_id)")
	requireItemsInOperation(t, "mythic_get_hosts", explicitHosts, operationID, "token_only_explicit_operation")
	logEvidence(t, "mythic_get_hosts",
		"auth_mode", "token_only",
		"requested_operation_id", operationID,
		"count", len(explicitHosts))

	// Revoke the token through the original authenticated session.
	delResult, err := setup.CallMCPTool("mythic_delete_api_token", map[string]interface{}{
		"token_id": tokenID,
	})
	require.NoError(t, err)
	delMeta := requireMetadataMap(t, delResult, "mythic_delete_api_token")
	assert.True(t, mapBool(delMeta, "success"))
	tokenDeleted = true
	logEvidence(t, "mythic_delete_api_token", "token_id", tokenID, "success", mapBool(delMeta, "success"))
}

func TestE2E_Auth_RefreshToken(t *testing.T) {
	setup := SetupE2ETest(t)

	if e2eTokenMode() {
		t.Run("RefreshTokenUnsupportedInTokenMode", func(t *testing.T) {
			_, refreshErr := setup.CallMCPTool("mythic_refresh_token", nil)
			requireToolError(t, "mythic_refresh_token", refreshErr, "auth_mode")
			require.Contains(t, strings.ToLower(refreshErr.Error()), "not supported for api tokens",
				"token-mode refresh should clearly report that API token refresh is unsupported")

			authResult, err := setup.CallMCPTool("mythic_is_authenticated", nil)
			require.NoError(t, err)
			authMeta := requireMetadataMap(t, authResult, "mythic_is_authenticated")
			assert.True(t, mapBool(authMeta, "authenticated"),
				"session should remain authenticated after unsupported refresh")
			logEvidence(t, "mythic_is_authenticated",
				"auth_mode", e2eAuthModeTokenOnly,
				"after_refresh_authenticated", mapBool(authMeta, "authenticated"))

			userResult, err := setup.CallMCPTool("mythic_get_current_user", nil)
			require.NoError(t, err)
			userMeta := requireMetadataMap(t, userResult, "mythic_get_current_user")
			username := mapString(userMeta, "username")
			assert.Equal(t, setup.AuthenticatedUsername, username)
			opMap, _ := mapGet(userMeta, "current_operation").(map[string]interface{})
			require.NotNil(t, opMap, "current_operation should be present after unsupported refresh")
			assert.Equal(t, setup.OperationID, mapInt(opMap, "id"))
			assert.Equal(t, setup.OperationName, mapString(opMap, "name"))
			logEvidence(t, "mythic_refresh_token",
				"auth_mode", e2eAuthModeTokenOnly,
				"rejected", true,
				"after_refresh_username", username,
				"operation_id", mapGet(opMap, "id"),
				"session_operation_id", setup.OperationID)
		})
		return
	}

	_, err := setup.CallMCPTool("mythic_login", map[string]interface{}{
		"username": e2eUsername(),
		"password": os.Getenv("MYTHIC_PASSWORD"),
	})
	require.NoError(t, err)

	t.Run("RefreshToken", func(t *testing.T) {
		result, err := setup.CallMCPTool("mythic_refresh_token", nil)
		require.NoError(t, err)
		meta := requireMetadataMap(t, result, "mythic_refresh_token")
		assert.True(t, mapBool(meta, "success"))
		logEvidence(t, "mythic_refresh_token", "success", mapBool(meta, "success"), "result", responseTextPreview(result))

		authResult, err := setup.CallMCPTool("mythic_is_authenticated", nil)
		require.NoError(t, err)
		authMeta := requireMetadataMap(t, authResult, "mythic_is_authenticated")
		assert.True(t, mapBool(authMeta, "authenticated"), "should still be authenticated after refresh")
		logEvidence(t, "mythic_is_authenticated", "after_refresh", mapBool(authMeta, "authenticated"))

		userResult, err := setup.CallMCPTool("mythic_get_current_user", nil)
		require.NoError(t, err)
		userMeta := requireMetadataMap(t, userResult, "mythic_get_current_user")
		username := mapString(userMeta, "username")
		assert.Equal(t, e2eUsername(), username)
		operationID, _ := verifiedOperation(t, setup)
		opMap, _ := mapGet(userMeta, "current_operation").(map[string]interface{})
		require.NotNil(t, opMap, "current_operation should be present after refresh")
		assert.Equal(t, operationID, mapInt(opMap, "id"))
		logEvidence(t, "mythic_get_current_user",
			"after_refresh_username", username,
			"operation_id", mapGet(opMap, "id"),
			"session_operation_id", operationID)
	})
}

func TestE2E_Auth_ErrorHandling(t *testing.T) {
	setup := SetupE2ETest(t)

	if e2eTokenMode() {
		t.Run("LoginRejectedInTokenMode", func(t *testing.T) {
			_, err := setup.CallMCPTool("mythic_login", map[string]interface{}{
				"username": "invalid_user",
				"password": "wrong_password",
			})
			requireToolError(t, "mythic_login", err, "auth_mode")

			userResult, err := setup.CallMCPTool("mythic_get_current_user", nil)
			require.NoError(t, err, "rejected login must not clear the API token session")
			userMeta := requireMetadataMap(t, userResult, "mythic_get_current_user")
			assert.Equal(t, setup.AuthenticatedUsername, mapString(userMeta, "username"))
			logEvidence(t, "mythic_get_current_user",
				"auth_mode", e2eAuthModeTokenOnly,
				"after_rejected_login_username", mapString(userMeta, "username"))
		})

		t.Run("LogoutRejectedAndSessionSurvives", func(t *testing.T) {
			_, logoutErr := setup.CallMCPTool("mythic_logout", nil)
			requireToolError(t, "mythic_logout", logoutErr, "auth_mode")

			authResult, err := setup.CallMCPTool("mythic_is_authenticated", nil)
			require.NoError(t, err)
			authMeta := requireMetadataMap(t, authResult, "mythic_is_authenticated")
			assert.True(t, mapBool(authMeta, "authenticated"),
				"token-only session must remain authenticated after rejected logout")
			logEvidence(t, "mythic_is_authenticated",
				"auth_mode", e2eAuthModeTokenOnly,
				"after_rejected_logout_authenticated", mapBool(authMeta, "authenticated"))
		})
		return
	}

	t.Run("LoginWithInvalidCredentials", func(t *testing.T) {
		_, err := setup.CallMCPTool("mythic_login", map[string]interface{}{
			"username": "invalid_user",
			"password": "wrong_password",
		})
		require.Error(t, err)
		class := classifyMCPError(err)
		logEvidence(t, "mythic_login", "error_class", class, "error", err.Error())
		require.Contains(t, []string{"auth", "not_authenticated"}, class,
			"invalid login should fail with an authentication error, got: %v", err)
	})

	t.Run("GetCurrentUserWhenNotAuthenticated", func(t *testing.T) {
		// Make sure we're logged out
		_, _ = setup.CallMCPTool("mythic_logout", nil)

		_, err := setup.CallMCPTool("mythic_get_current_user", nil)
		require.Error(t, err)
		class := classifyMCPError(err)
		logEvidence(t, "mythic_get_current_user", "error_class", class, "error", err.Error())
		require.Contains(t, []string{"auth", "not_authenticated"}, class,
			"unauthenticated current-user call should fail with an auth error, got: %v", err)
	})
}
