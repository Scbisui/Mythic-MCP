package mythic

import (
	"context"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// parseTimestamp parses Mythic's timestamp format (RFC3339 without timezone)
func parseTimestamp(ts string) (time.Time, error) {
	// Try multiple formats that Mythic might use
	formats := []string{
		"2006-01-02T15:04:05.999999", // Microseconds, no timezone
		"2006-01-02T15:04:05",        // No fractional seconds
		time.RFC3339,                 // With timezone
		time.RFC3339Nano,             // With nanoseconds and timezone
	}

	var lastErr error
	for _, format := range formats {
		t, err := time.Parse(format, ts)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}

	return time.Time{}, lastErr
}

// GetArtifacts retrieves all artifacts (IOCs) for the current operation.
func (c *Client) GetArtifacts(ctx context.Context) ([]*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	// Use current operation if set
	operationID, err := c.resolveOperationFor(ctx, "GetArtifacts", 0)
	if err != nil {
		return nil, err
	}

	return c.GetArtifactsByOperation(ctx, operationID)
}

// GetArtifactsByOperation retrieves all artifacts for a specific operation.
// A nonzero operationID must match the client's pinned/current operation.
func (c *Client) GetArtifactsByOperation(ctx context.Context, operationID int) ([]*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetArtifactsByOperation", operationID)
	if err != nil {
		return nil, err
	}

	var query struct {
		TaskArtifact []struct {
			ID           int    `graphql:"id"`
			Artifact     string `graphql:"artifact_text"`
			BaseArtifact string `graphql:"base_artifact"`
			Host         string `graphql:"host"`
			OperationID  int    `graphql:"operation_id"`
			TaskID       *int   `graphql:"task_id"`
			Timestamp    string `graphql:"timestamp"`
		} `graphql:"taskartifact(where: {operation_id: {_eq: $operation_id}}, order_by: {timestamp: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetArtifactsByOperation", err, "failed to query artifacts")
	}

	artifacts := make([]*types.Artifact, 0, len(query.TaskArtifact))
	for _, a := range query.TaskArtifact {
		if !sameOperationRow(a.OperationID, operationID) {
			continue
		}
		ts, err := parseTimestamp(a.Timestamp)
		if err != nil {
			return nil, WrapError("GetArtifactsByOperation", err, "failed to parse timestamp")
		}

		artifacts = append(artifacts, &types.Artifact{
			ID:           a.ID,
			Artifact:     a.Artifact,
			BaseArtifact: a.BaseArtifact,
			Host:         a.Host,
			OperationID:  a.OperationID,
			TaskID:       a.TaskID,
			Timestamp:    ts,
		})
	}

	return artifacts, nil
}

// CreateArtifact creates a new artifact (IOC) entry.
func (c *Client) CreateArtifact(ctx context.Context, req *types.CreateArtifactRequest) (*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil || req.Artifact == "" {
		return nil, WrapError("CreateArtifact", ErrInvalidInput, "artifact value is required")
	}

	// Creation is scoped to the pinned/current operation.
	operationID, err := c.resolveOperationFor(ctx, "CreateArtifact", 0)
	if err != nil {
		return nil, err
	}
	if req.TaskID != nil && *req.TaskID > 0 {
		if err := c.verifyTaskDisplayOperation(ctx, "CreateArtifact", *req.TaskID, operationID); err != nil {
			return nil, err
		}
	}

	var mutation struct {
		CreateArtifact struct {
			Status     string `graphql:"status"`
			Error      string `graphql:"error"`
			ArtifactID int    `graphql:"id"`
		} `graphql:"createArtifact(artifact: $artifact, base_artifact: $base_artifact, host: $host, task_display_id: $task_display_id)"`
	}

	// Default base_artifact to artifact value if not provided
	baseArtifact := req.Artifact
	if req.BaseArtifact != nil && *req.BaseArtifact != "" {
		baseArtifact = *req.BaseArtifact
	}

	host := ""
	if req.Host != nil {
		host = *req.Host
	}

	var taskID *int
	if req.TaskID != nil {
		taskID = req.TaskID
	}

	variables := map[string]interface{}{
		"artifact":        req.Artifact,
		"base_artifact":   baseArtifact,
		"host":            host,
		"task_display_id": taskID,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return nil, WrapError("CreateArtifact", err, "failed to create artifact")
	}

	if mutation.CreateArtifact.Status != "success" {
		return nil, WrapError("CreateArtifact", ErrOperationFailed, mutation.CreateArtifact.Error)
	}

	// Fetch the created artifact
	return c.GetArtifactByID(ctx, mutation.CreateArtifact.ArtifactID)
}

// GetArtifactByID retrieves a specific artifact by ID within the current
// operation.
func (c *Client) GetArtifactByID(ctx context.Context, artifactID int) (*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if artifactID == 0 {
		return nil, WrapError("GetArtifactByID", ErrInvalidInput, "artifact ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetArtifactByID", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		TaskArtifact []struct {
			ID           int    `graphql:"id"`
			Artifact     string `graphql:"artifact_text"`
			BaseArtifact string `graphql:"base_artifact"`
			Host         string `graphql:"host"`
			OperationID  int    `graphql:"operation_id"`
			TaskID       *int   `graphql:"task_id"`
			Timestamp    string `graphql:"timestamp"`
		} `graphql:"taskartifact(where: {id: {_eq: $artifact_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}

	variables := map[string]interface{}{
		"artifact_id":  artifactID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetArtifactByID", err, "failed to query artifact")
	}

	if len(query.TaskArtifact) == 0 {
		return nil, WrapError("GetArtifactByID", ErrNotFound, "artifact not found")
	}

	a := query.TaskArtifact[0]
	if err := rejectCrossOperationRow("GetArtifactByID", a.OperationID, operationID, "artifact"); err != nil {
		return nil, err
	}
	ts, err := parseTimestamp(a.Timestamp)
	if err != nil {
		return nil, WrapError("GetArtifactByID", err, "failed to parse timestamp")
	}

	return &types.Artifact{
		ID:           a.ID,
		Artifact:     a.Artifact,
		BaseArtifact: a.BaseArtifact,
		Host:         a.Host,
		OperationID:  a.OperationID,
		TaskID:       a.TaskID,
		Timestamp:    ts,
	}, nil
}

// UpdateArtifact updates an artifact's properties.
func (c *Client) UpdateArtifact(ctx context.Context, req *types.UpdateArtifactRequest) (*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil || req.ID == 0 {
		return nil, WrapError("UpdateArtifact", ErrInvalidInput, "artifact ID is required")
	}

	if req.Host == nil {
		return nil, WrapError("UpdateArtifact", ErrInvalidInput, "no fields to update")
	}

	// Verify the artifact belongs to the pinned/current operation before
	// mutating it.
	operationID, err := c.resolveOperationFor(ctx, "UpdateArtifact", 0)
	if err != nil {
		return nil, err
	}
	if _, err := c.GetArtifactByID(ctx, req.ID); err != nil {
		return nil, WrapError("UpdateArtifact", err, "failed to verify artifact operation")
	}

	var mutation struct {
		UpdateTaskArtifact struct {
			Affected int `graphql:"affected_rows"`
		} `graphql:"update_taskartifact(where: {id: {_eq: $artifact_id}, operation_id: {_eq: $operation_id}}, _set: {host: $host})"`
	}

	variables := map[string]interface{}{
		"artifact_id":  req.ID,
		"operation_id": operationID,
		"host":         *req.Host,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return nil, WrapError("UpdateArtifact", err, "failed to update artifact")
	}

	if mutation.UpdateTaskArtifact.Affected == 0 {
		return nil, WrapError("UpdateArtifact", ErrNotFound, "artifact not found or not updated")
	}

	// Fetch the updated artifact
	return c.GetArtifactByID(ctx, req.ID)
}

// DeleteArtifact soft-deletes an artifact by marking it as resolved.
// Mythic does not support hard deletion of artifacts, so this marks
// the artifact as resolved (cleaned up) instead.
func (c *Client) DeleteArtifact(ctx context.Context, artifactID int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if artifactID == 0 {
		return WrapError("DeleteArtifact", ErrInvalidInput, "artifact ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "DeleteArtifact", 0)
	if err != nil {
		return err
	}
	if _, err := c.GetArtifactByID(ctx, artifactID); err != nil {
		return WrapError("DeleteArtifact", err, "failed to verify artifact operation")
	}

	// Soft delete: mark artifact as resolved (cleaned up)
	result, err := c.ExecuteRawGraphQL(ctx, `
		mutation DeleteArtifact($artifact_id: Int!, $operation_id: Int!) {
			update_taskartifact(where: {id: {_eq: $artifact_id}, operation_id: {_eq: $operation_id}}, _set: {resolved: true, needs_cleanup: false}) {
				affected_rows
			}
		}
	`, map[string]interface{}{
		"artifact_id":  artifactID,
		"operation_id": operationID,
	})
	if err != nil {
		return WrapError("DeleteArtifact", err, "failed to delete artifact")
	}

	// Check affected rows
	if updateResult, ok := result["update_taskartifact"].(map[string]interface{}); ok {
		if affected, ok := updateResult["affected_rows"].(float64); ok && affected == 0 {
			return WrapError("DeleteArtifact", ErrNotFound, "artifact not found")
		}
	}

	return nil
}

// GetArtifactsByHost retrieves artifacts for a specific host.
func (c *Client) GetArtifactsByHost(ctx context.Context, host string) ([]*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if host == "" {
		return nil, WrapError("GetArtifactsByHost", ErrInvalidInput, "host is required")
	}

	// Use current operation
	operationID, err := c.resolveOperationFor(ctx, "GetArtifactsByHost", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		TaskArtifact []struct {
			ID           int    `graphql:"id"`
			Artifact     string `graphql:"artifact_text"`
			BaseArtifact string `graphql:"base_artifact"`
			Host         string `graphql:"host"`
			OperationID  int    `graphql:"operation_id"`
			TaskID       *int   `graphql:"task_id"`
			Timestamp    string `graphql:"timestamp"`
		} `graphql:"taskartifact(where: {operation_id: {_eq: $operation_id}, host: {_eq: $host}}, order_by: {timestamp: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
		"host":         host,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetArtifactsByHost", err, "failed to query artifacts")
	}

	artifacts := make([]*types.Artifact, 0, len(query.TaskArtifact))
	for _, a := range query.TaskArtifact {
		if !sameOperationRow(a.OperationID, operationID) {
			continue
		}
		ts, err := parseTimestamp(a.Timestamp)
		if err != nil {
			return nil, WrapError("GetArtifactsByHost", err, "failed to parse timestamp")
		}

		artifacts = append(artifacts, &types.Artifact{
			ID:           a.ID,
			Artifact:     a.Artifact,
			BaseArtifact: a.BaseArtifact,
			Host:         a.Host,
			OperationID:  a.OperationID,
			TaskID:       a.TaskID,
			Timestamp:    ts,
		})
	}

	return artifacts, nil
}

// GetArtifactsByType retrieves artifacts filtered by their base_artifact (type) field.
// Uses case-insensitive partial matching (SQL ILIKE) so "Process" matches "ProcessCreate", etc.
func (c *Client) GetArtifactsByType(ctx context.Context, artifactType string) ([]*types.Artifact, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if artifactType == "" {
		return nil, WrapError("GetArtifactsByType", ErrInvalidInput, "artifact type is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetArtifactsByType", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		TaskArtifact []struct {
			ID           int    `graphql:"id"`
			Artifact     string `graphql:"artifact_text"`
			BaseArtifact string `graphql:"base_artifact"`
			Host         string `graphql:"host"`
			OperationID  int    `graphql:"operation_id"`
			TaskID       *int   `graphql:"task_id"`
			Timestamp    string `graphql:"timestamp"`
		} `graphql:"taskartifact(where: {operation_id: {_eq: $operation_id}, base_artifact: {_ilike: $base_artifact}}, order_by: {timestamp: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id":  operationID,
		"base_artifact": "%" + artifactType + "%",
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetArtifactsByType", err, "failed to query artifacts by type")
	}

	artifacts := make([]*types.Artifact, 0, len(query.TaskArtifact))
	for _, a := range query.TaskArtifact {
		if !sameOperationRow(a.OperationID, operationID) {
			continue
		}
		ts, err := parseTimestamp(a.Timestamp)
		if err != nil {
			return nil, WrapError("GetArtifactsByType", err, "failed to parse timestamp")
		}

		artifacts = append(artifacts, &types.Artifact{
			ID:           a.ID,
			Artifact:     a.Artifact,
			BaseArtifact: a.BaseArtifact,
			Host:         a.Host,
			OperationID:  a.OperationID,
			TaskID:       a.TaskID,
			Timestamp:    ts,
		})
	}

	return artifacts, nil
}
