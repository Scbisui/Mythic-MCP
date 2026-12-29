package mythic

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// GenerateReport generates an operation report with optional MITRE coverage and
// filters.
//
// Mythic v4's generateReport mutation is asynchronous (it creates a report file
// and returns only status/error) and accepts flat camelCase arguments. The
// operation is the current operation selected in the client; OperationID is
// still validated for API compatibility.
func (c *Client) GenerateReport(ctx context.Context, req *types.GenerateReportRequest) (*types.GenerateReportResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil || req.OperationID == 0 {
		return nil, WrapError("GenerateReport", ErrInvalidInput, "operation ID is required")
	}

	if _, err := c.resolveOperationFor(ctx, "GenerateReport", req.OperationID); err != nil {
		return nil, err
	}

	outputFormat := req.OutputFormat
	if outputFormat == "" {
		outputFormat = "json"
	}

	includeMITREPerTask := req.IncludeMITRE
	if req.IncludeMITREPerTask != nil {
		includeMITREPerTask = *req.IncludeMITREPerTask
	}
	includeMITREOverall := req.IncludeMITRE
	if req.IncludeMITREOverall != nil {
		includeMITREOverall = *req.IncludeMITREOverall
	}
	includeOutput := false
	if req.IncludeOutput != nil {
		includeOutput = *req.IncludeOutput
	}

	mutation := `mutation GenerateReport(
		$outputFormat: String!,
		$includeMITREPerTask: Boolean!,
		$includeMITREOverall: Boolean!,
		$excludedUsers: String!,
		$excludedHosts: String!,
		$excludedIDs: String!,
		$includeOutput: Boolean!
	) {
		generateReport(
			outputFormat: $outputFormat,
			includeMITREPerTask: $includeMITREPerTask,
			includeMITREOverall: $includeMITREOverall,
			excludedUsers: $excludedUsers,
			excludedHosts: $excludedHosts,
			excludedIDs: $excludedIDs,
			includeOutput: $includeOutput
		) {
			status
			error
		}
	}`

	variables := map[string]interface{}{
		"outputFormat":        outputFormat,
		"includeMITREPerTask": includeMITREPerTask,
		"includeMITREOverall": includeMITREOverall,
		"excludedUsers":       req.ExcludedUsers,
		"excludedHosts":       req.ExcludedHosts,
		"excludedIDs":         req.ExcludedIDs,
		"includeOutput":       includeOutput,
	}

	result, err := c.ExecuteRawGraphQL(ctx, mutation, variables)
	if err != nil {
		return nil, WrapError("GenerateReport", err, "failed to generate report")
	}

	output, ok := result["generateReport"].(map[string]interface{})
	if !ok {
		return nil, WrapError("GenerateReport", ErrInvalidResponse, "unexpected response format")
	}

	response := &types.GenerateReportResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if response.Status != "success" {
		return nil, WrapError("GenerateReport", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// GetRedirectRules retrieves C2 redirect rules for a payload.
//
// Mythic v4 returns a single formatted text (or JSON) blob in the output
// field. The SDK parses that blob into RedirectRule entries for compatibility
// with the previous structured response.
func (c *Client) GetRedirectRules(ctx context.Context, payloadUUID string) ([]*types.RedirectRule, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if payloadUUID == "" {
		return nil, WrapError("GetRedirectRules", ErrInvalidInput, "payload UUID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetRedirectRules", 0)
	if err != nil {
		return nil, err
	}
	var payloadQuery struct {
		Payload []struct {
			UUID        string `graphql:"uuid"`
			OperationID int    `graphql:"operation_id"`
		} `graphql:"payload(where: {uuid: {_eq: $uuid}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &payloadQuery, map[string]interface{}{
		"uuid":         payloadUUID,
		"operation_id": operationID,
	}); err != nil {
		return nil, WrapError("GetRedirectRules", err, "failed to verify payload operation")
	}
	if len(payloadQuery.Payload) == 0 {
		return nil, WrapError("GetRedirectRules", ErrNotFound, "payload not found in the current operation")
	}
	if err := rejectCrossOperationRow("GetRedirectRules", payloadQuery.Payload[0].OperationID, operationID, "payload"); err != nil {
		return nil, err
	}

	query := `query GetRedirectRules($uuid: String!) {
		redirectRules(uuid: $uuid) {
			status
			error
			output
		}
	}`

	result, err := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{"uuid": payloadUUID})
	if err != nil {
		return nil, WrapError("GetRedirectRules", err, "failed to query redirect rules")
	}

	output, ok := result["redirectRules"].(map[string]interface{})
	if !ok {
		return nil, WrapError("GetRedirectRules", ErrInvalidResponse, "unexpected response format")
	}
	if status := rawString(output, "status"); status != "success" {
		return nil, WrapError("GetRedirectRules", ErrOperationFailed, rawString(output, "error"))
	}

	return parseRedirectRulesOutput(rawString(output, "output")), nil
}

func parseRedirectRulesOutput(text string) []*types.RedirectRule {
	rules := make([]*types.RedirectRule, 0)
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return rules
	}

	// Prefer structured JSON if the C2 profile or a future server returns it.
	if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
		var raw []map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &raw); err == nil {
			for i, entry := range raw {
				rules = append(rules, &types.RedirectRule{
					ID:           i + 1,
					PayloadType:  rawString(entry, "payload_type"),
					C2Profile:    rawString(entry, "c2_profile"),
					RedirectType: rawString(entry, "redirect_type"),
					Rule:         rawString(entry, "rule"),
					Description:  rawString(entry, "description"),
				})
			}
			return rules
		}
		var wrapper struct {
			Rules []map[string]interface{} `json:"rules"`
		}
		if err := json.Unmarshal([]byte(trimmed), &wrapper); err == nil && len(wrapper.Rules) > 0 {
			for i, entry := range wrapper.Rules {
				rules = append(rules, &types.RedirectRule{
					ID:           i + 1,
					PayloadType:  rawString(entry, "payload_type"),
					C2Profile:    rawString(entry, "c2_profile"),
					RedirectType: rawString(entry, "redirect_type"),
					Rule:         rawString(entry, "rule"),
					Description:  rawString(entry, "description"),
				})
			}
			return rules
		}
	}

	// Parse the v4 text format:
	//   #Redirect Rules Check for <profile>
	//   <body>
	//   #Failed Redirect Rules Check for <profile>
	//   #<error>
	//   #Failed Redirect Rules for <profile>
	//   #<error>
	lines := strings.Split(text, "\n")
	var current *types.RedirectRule
	var body []string
	flush := func() {
		if current == nil {
			return
		}
		current.Rule = strings.TrimSpace(strings.Join(body, "\n"))
		if current.Rule == "" {
			current.Rule = current.C2Profile
		}
		current.ID = len(rules) + 1
		rules = append(rules, current)
		current = nil
		body = nil
	}

	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		profile := ""
		switch {
		case strings.HasPrefix(trimmedLine, "#Redirect Rules Check for "):
			profile = strings.TrimSpace(strings.TrimPrefix(trimmedLine, "#Redirect Rules Check for "))
		case strings.HasPrefix(trimmedLine, "#Failed Redirect Rules Check for "):
			profile = strings.TrimSpace(strings.TrimPrefix(trimmedLine, "#Failed Redirect Rules Check for "))
		case strings.HasPrefix(trimmedLine, "#Failed Redirect Rules for "):
			profile = strings.TrimSpace(strings.TrimPrefix(trimmedLine, "#Failed Redirect Rules for "))
		}
		if profile != "" {
			flush()
			current = &types.RedirectRule{C2Profile: profile}
			continue
		}
		if trimmedLine == "" && current == nil {
			continue
		}
		if current != nil {
			body = append(body, line)
		}
	}
	flush()

	return rules
}
