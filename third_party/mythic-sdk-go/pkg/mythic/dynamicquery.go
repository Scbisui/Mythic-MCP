package mythic

import (
	"context"
	"encoding/json"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

func dynamicQueryChoices(output map[string]interface{}) []interface{} {
	if arr, ok := output["choices"].([]interface{}); ok && len(arr) > 0 {
		return arr
	}
	if strings := rawStringSlice(output, "choices"); len(strings) > 0 {
		out := make([]interface{}, 0, len(strings))
		for _, s := range strings {
			out = append(out, s)
		}
		return out
	}
	if complex := rawInterfaceSlice(output, "complex_choices"); len(complex) > 0 {
		out := make([]interface{}, 0, len(complex))
		for _, choice := range complex {
			if m := rawMap(choice); m != nil {
				out = append(out, m)
			} else {
				out = append(out, choice)
			}
		}
		return out
	}
	return []interface{}{}
}

func rawJSONArrayField(output map[string]interface{}, key string) []interface{} {
	if output == nil {
		return []interface{}{}
	}
	switch v := output[key].(type) {
	case []interface{}:
		return v
	case []string:
		out := make([]interface{}, 0, len(v))
		for _, s := range v {
			out = append(out, s)
		}
		return out
	case string:
		if v == "" {
			return []interface{}{}
		}
		var out []interface{}
		if err := json.Unmarshal([]byte(v), &out); err == nil {
			return out
		}
	}
	return []interface{}{}
}

// DynamicQueryFunction executes a dynamic query function for a command parameter.
func (c *Client) DynamicQueryFunction(ctx context.Context, command, parameterName, payloadType string, callbackDisplayID int, otherParameters map[string]interface{}) (*types.DynamicQueryResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if command == "" {
		return nil, WrapError("DynamicQueryFunction", ErrInvalidInput, "command name cannot be empty")
	}
	if parameterName == "" {
		return nil, WrapError("DynamicQueryFunction", ErrInvalidInput, "parameter name cannot be empty")
	}
	if payloadType == "" {
		return nil, WrapError("DynamicQueryFunction", ErrInvalidInput, "payload type cannot be empty")
	}
	if callbackDisplayID <= 0 {
		return nil, WrapError("DynamicQueryFunction", ErrInvalidInput, "callback display ID must be positive")
	}
	if otherParameters == nil {
		otherParameters = map[string]interface{}{}
	}

	operationID, err := c.resolveOperationFor(ctx, "DynamicQueryFunction", 0)
	if err != nil {
		return nil, err
	}
	if err := c.verifyCallbackDisplayIDs(ctx, "DynamicQueryFunction", []int{callbackDisplayID}, operationID); err != nil {
		return nil, err
	}

	mutation := `mutation DynamicQueryFunction(
		$command: String!,
		$parameter_name: String!,
		$payload_type: String!,
		$callback_display_id: Int!,
		$other_parameters: jsonb
	) {
		dynamicQueryFunction(
			command: $command,
			parameter_name: $parameter_name,
			payload_type: $payload_type,
			callback_display_id: $callback_display_id,
			other_parameters: $other_parameters
		) {
			status
			parameter_name
			error
			choices
			complex_choices {
				display_value
				value
			}
		}
	}`

	variables := map[string]interface{}{
		"command":             command,
		"parameter_name":      parameterName,
		"payload_type":        payloadType,
		"callback_display_id": callbackDisplayID,
		"other_parameters":    otherParameters,
	}

	result, err := c.ExecuteRawGraphQL(ctx, mutation, variables)
	if err != nil {
		return nil, WrapError("DynamicQueryFunction", err, "failed to execute dynamic query")
	}
	output, ok := result["dynamicQueryFunction"].(map[string]interface{})
	if !ok {
		return nil, WrapError("DynamicQueryFunction", ErrInvalidResponse, "unexpected response format")
	}

	response := &types.DynamicQueryResponse{
		Status:  rawString(output, "status"),
		Choices: dynamicQueryChoices(output),
		Error:   rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("DynamicQueryFunction", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// DynamicBuildParameter queries dynamic choices for a payload build parameter.
func (c *Client) DynamicBuildParameter(ctx context.Context, payloadType, parameter, selectedOS string, otherParameters map[string]interface{}) (*types.DynamicBuildParameterResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if payloadType == "" {
		return nil, WrapError("DynamicBuildParameter", ErrInvalidInput, "payload type cannot be empty")
	}
	if parameter == "" {
		return nil, WrapError("DynamicBuildParameter", ErrInvalidInput, "parameter name cannot be empty")
	}
	if otherParameters == nil {
		otherParameters = map[string]interface{}{}
	}

	mutation := `mutation DynamicBuildParameter(
		$parameter_name: String!,
		$payload_type: String!,
		$selected_os: String!,
		$other_parameters: jsonb
	) {
		dynamicQueryBuildParameterFunction(
			parameter_name: $parameter_name,
			payload_type: $payload_type,
			selected_os: $selected_os,
			other_parameters: $other_parameters
		) {
			status
			parameter_name
			error
			choices
			complex_choices {
				display_value
				value
			}
		}
	}`

	variables := map[string]interface{}{
		"parameter_name":   parameter,
		"payload_type":     payloadType,
		"selected_os":      selectedOS,
		"other_parameters": otherParameters,
	}

	result, err := c.ExecuteRawGraphQL(ctx, mutation, variables)
	if err != nil {
		return nil, WrapError("DynamicBuildParameter", err, "failed to query build parameter")
	}
	output, ok := result["dynamicQueryBuildParameterFunction"].(map[string]interface{})
	if !ok {
		return nil, WrapError("DynamicBuildParameter", ErrInvalidResponse, "unexpected response format")
	}

	response := &types.DynamicBuildParameterResponse{
		Status:  rawString(output, "status"),
		Choices: dynamicQueryChoices(output),
		Error:   rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("DynamicBuildParameter", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// TypedArrayParseFunction parses a typed array string into structured elements.
func (c *Client) TypedArrayParseFunction(ctx context.Context, command, parameterName, payloadType string, callbackDisplayID int, inputArray string) (*types.TypedArrayParseResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if inputArray == "" {
		return nil, WrapError("TypedArrayParseFunction", ErrInvalidInput, "input array cannot be empty")
	}
	if command == "" {
		return nil, WrapError("TypedArrayParseFunction", ErrInvalidInput, "command name cannot be empty")
	}
	if parameterName == "" {
		return nil, WrapError("TypedArrayParseFunction", ErrInvalidInput, "parameter name cannot be empty")
	}
	if payloadType == "" {
		return nil, WrapError("TypedArrayParseFunction", ErrInvalidInput, "payload type cannot be empty")
	}
	if callbackDisplayID <= 0 {
		return nil, WrapError("TypedArrayParseFunction", ErrInvalidInput, "callback display ID must be positive")
	}

	operationID, err := c.resolveOperationFor(ctx, "TypedArrayParseFunction", 0)
	if err != nil {
		return nil, err
	}
	if err := c.verifyCallbackDisplayIDs(ctx, "TypedArrayParseFunction", []int{callbackDisplayID}, operationID); err != nil {
		return nil, err
	}

	mutation := `mutation TypedArrayParseFunction(
		$command: String!,
		$parameter_name: String!,
		$payload_type: String!,
		$callback_display_id: Int!,
		$input_array: [String!]!
	) {
		typedarrayParseFunction(
			command: $command,
			parameter_name: $parameter_name,
			payload_type: $payload_type,
			callback_display_id: $callback_display_id,
			input_array: $input_array
		) {
			status
			error
			typed_array
		}
	}`

	variables := map[string]interface{}{
		"command":             command,
		"parameter_name":      parameterName,
		"payload_type":        payloadType,
		"callback_display_id": callbackDisplayID,
		"input_array":         []string{inputArray},
	}

	result, err := c.ExecuteRawGraphQL(ctx, mutation, variables)
	if err != nil {
		return nil, WrapError("TypedArrayParseFunction", err, "failed to parse typed array")
	}
	output, ok := result["typedarrayParseFunction"].(map[string]interface{})
	if !ok {
		return nil, WrapError("TypedArrayParseFunction", ErrInvalidResponse, "unexpected response format")
	}

	response := &types.TypedArrayParseResponse{
		Status:      rawString(output, "status"),
		ParsedArray: rawJSONArrayField(output, "typed_array"),
		Error:       rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("TypedArrayParseFunction", ErrOperationFailed, response.Error)
	}
	return response, nil
}
