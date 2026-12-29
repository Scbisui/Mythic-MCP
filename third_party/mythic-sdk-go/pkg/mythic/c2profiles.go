package mythic

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// GetC2Profiles retrieves all C2 profiles.
func (c *Client) GetC2Profiles(ctx context.Context) ([]*types.C2Profile, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	var query struct {
		C2Profile []struct {
			ID           int    `graphql:"id"`
			Name         string `graphql:"name"`
			Description  string `graphql:"description"`
			CreationTime string `graphql:"creation_time"`
			Running      bool   `graphql:"running"`
			Deleted      bool   `graphql:"deleted"`
			IsP2P        bool   `graphql:"is_p2p"`
		} `graphql:"c2profile(where: {deleted: {_eq: false}}, order_by: {name: asc})"`
	}

	err := c.executeQuery(ctx, &query, nil)
	if err != nil {
		return nil, WrapError("GetC2Profiles", err, "failed to query C2 profiles")
	}

	profiles := make([]*types.C2Profile, len(query.C2Profile))
	for i, p := range query.C2Profile {
		creationTime, _ := parseTime(p.CreationTime) //nolint:errcheck // Timestamp parse errors not critical
		profiles[i] = &types.C2Profile{
			ID:           p.ID,
			Name:         p.Name,
			Description:  p.Description,
			CreationTime: creationTime,
			Running:      p.Running,
			Deleted:      p.Deleted,
			IsP2P:        p.IsP2P,
		}
	}

	return profiles, nil
}

// GetC2ProfileByID retrieves a specific C2 profile by ID.
func (c *Client) GetC2ProfileByID(ctx context.Context, profileID int) (*types.C2Profile, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if profileID == 0 {
		return nil, WrapError("GetC2ProfileByID", ErrInvalidInput, "profile ID is required")
	}

	var query struct {
		C2Profile []struct {
			ID           int    `graphql:"id"`
			Name         string `graphql:"name"`
			Description  string `graphql:"description"`
			CreationTime string `graphql:"creation_time"`
			Running      bool   `graphql:"running"`
			Deleted      bool   `graphql:"deleted"`
			IsP2P        bool   `graphql:"is_p2p"`
		} `graphql:"c2profile(where: {id: {_eq: $profile_id}})"`
	}

	variables := map[string]interface{}{
		"profile_id": profileID,
	}

	err := c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetC2ProfileByID", err, "failed to query C2 profile")
	}

	if len(query.C2Profile) == 0 {
		return nil, WrapError("GetC2ProfileByID", ErrNotFound, "C2 profile not found")
	}

	p := query.C2Profile[0]
	creationTime, _ := parseTime(p.CreationTime) //nolint:errcheck // Timestamp parse errors not critical
	return &types.C2Profile{
		ID:           p.ID,
		Name:         p.Name,
		Description:  p.Description,
		CreationTime: creationTime,
		Running:      p.Running,
		Deleted:      p.Deleted,
		IsP2P:        p.IsP2P,
	}, nil
}

// CreateC2Instance creates a new C2 profile instance.
func (c *Client) CreateC2Instance(ctx context.Context, req *types.CreateC2InstanceRequest) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if req == nil || req.InstanceName == "" || req.C2Instance == "" {
		return WrapError("CreateC2Instance", ErrInvalidInput, "instance_name and c2_instance are required")
	}

	if req.C2ProfileID <= 0 {
		return WrapError("CreateC2Instance", ErrInvalidInput, "c2profile_id must be positive")
	}

	// C2 instances are created within the active operation; require a resolved
	// operation so an unpinned client fails rather than acting ambiguously.
	operationID, err := c.resolveOperationFor(ctx, "CreateC2Instance", 0)
	if err != nil {
		return err
	}

	var mutation struct {
		CreateC2Instance struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"createC2Instance(c2_instance: $c2_instance, c2profile_id: $c2profile_id, instance_name: $instance_name)"`
	}

	variables := map[string]interface{}{
		"c2_instance":   req.C2Instance,
		"c2profile_id":  req.C2ProfileID,
		"instance_name": req.InstanceName,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("CreateC2Instance", err, "failed to create C2 instance")
	}

	if mutation.CreateC2Instance.Status != "success" {
		return WrapError("CreateC2Instance", ErrOperationFailed, mutation.CreateC2Instance.Error)
	}
	if err := c.verifyC2InstanceOperation(ctx, "CreateC2Instance", req.InstanceName, operationID); err != nil {
		return err
	}

	return nil
}

// ImportC2Instance imports a C2 instance configuration.
// The mutation takes c2_instance (jsonb), c2profile_name (String), and instance_name (String).
func (c *Client) ImportC2Instance(ctx context.Context, req *types.ImportC2InstanceRequest) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if req == nil || req.C2ProfileName == "" || req.InstanceName == "" || req.C2Instance == "" {
		return WrapError("ImportC2Instance", ErrInvalidInput, "c2profile_name, instance_name, and c2_instance are required")
	}

	operationID, err := c.resolveOperationFor(ctx, "ImportC2Instance", 0)
	if err != nil {
		return err
	}

	// Parse the c2_instance JSON string into a map for jsonb param
	var c2InstanceData interface{}
	if err := json.Unmarshal([]byte(req.C2Instance), &c2InstanceData); err != nil {
		return WrapError("ImportC2Instance", ErrInvalidInput, fmt.Sprintf("c2_instance must be valid JSON: %v", err))
	}

	mutation := `mutation ImportC2Instance($c2_instance: jsonb!, $c2profile_name: String!, $instance_name: String!) {
		importC2Instance(c2_instance: $c2_instance, c2profile_name: $c2profile_name, instance_name: $instance_name) {
			status
			error
		}
	}`

	variables := map[string]interface{}{
		"c2_instance":    c2InstanceData,
		"c2profile_name": req.C2ProfileName,
		"instance_name":  req.InstanceName,
	}

	result, err := c.ExecuteRawGraphQL(ctx, mutation, variables)
	if err != nil {
		return WrapError("ImportC2Instance", err, "failed to import C2 instance")
	}

	// Parse the response
	importResult, ok := result["importC2Instance"].(map[string]interface{})
	if !ok {
		return WrapError("ImportC2Instance", ErrOperationFailed, "unexpected response format")
	}

	if status, _ := importResult["status"].(string); status != "success" {
		errMsg, _ := importResult["error"].(string)
		return WrapError("ImportC2Instance", ErrOperationFailed, errMsg)
	}
	if err := c.verifyC2InstanceOperation(ctx, "ImportC2Instance", req.InstanceName, operationID); err != nil {
		return err
	}

	return nil
}

// verifyC2InstanceOperation confirms that a created/imported C2 instance was
// persisted under the client's pinned operation. Mythic v4's createC2Instance
// and importC2Instance actions derive the operation from the token's operation
// claim and accept no operation_id argument, so verifying the resulting
// c2profileparametersinstance rows is how ownership is enforced.
func (c *Client) verifyC2InstanceOperation(ctx context.Context, op, instanceName string, operationID int) error {
	if operationID <= 0 {
		return WrapError(op, ErrNoCurrentOperation, "no operation is pinned for C2 instance ownership verification")
	}
	query := `query VerifyC2Instance($instance_name: String!, $operation_id: Int!) {
		c2profileparametersinstance(where: {instance_name: {_eq: $instance_name}, operation_id: {_eq: $operation_id}}, limit: 1) {
			id
			instance_name
			operation_id
		}
	}`
	result, err := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{
		"instance_name": instanceName,
		"operation_id":  operationID,
	})
	if err != nil {
		return WrapError(op, err, "failed to verify C2 instance operation ownership")
	}
	rows := rawInterfaceSlice(result, "c2profileparametersinstance")
	if len(rows) == 0 {
		return WrapError(op, ErrPermissionDenied,
			fmt.Sprintf("C2 instance %q was not created in the pinned operation %d; refusing to report success", instanceName, operationID))
	}
	rowOpID := rawInt(rawMap(rows[0]), "operation_id")
	if !sameOperationRow(rowOpID, operationID) {
		return WrapError(op, ErrPermissionDenied,
			fmt.Sprintf("C2 instance %q belongs to operation %d, not the pinned operation %d", instanceName, rowOpID, operationID))
	}
	return nil
}

// C2HostFile hosts a file via a C2 profile.
func (c *Client) C2HostFile(ctx context.Context, c2ID int, fileUUID string, hostURL string) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if c2ID == 0 || fileUUID == "" || hostURL == "" {
		return WrapError("C2HostFile", ErrInvalidInput, "C2 profile ID, file UUID, and host URL are required")
	}

	operationID, err := c.resolveOperationFor(ctx, "C2HostFile", 0)
	if err != nil {
		return err
	}

	// The hosted file must belong to the current operation. Mythic's v4
	// webhook enforces this; verify before issuing the mutation as well.
	if err := c.verifyFileOperation(ctx, "C2HostFile", fileUUID, operationID); err != nil {
		return err
	}

	var mutation struct {
		C2HostFile struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"c2HostFile(c2_id: $c2_id, file_uuid: $file_uuid, host_url: $host_url)"`
	}

	variables := map[string]interface{}{
		"c2_id":     c2ID,
		"file_uuid": fileUUID,
		"host_url":  hostURL,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("C2HostFile", err, "failed to host file via C2 profile")
	}

	if mutation.C2HostFile.Status != "success" {
		return WrapError("C2HostFile", ErrOperationFailed, mutation.C2HostFile.Error)
	}

	return nil
}

// resolveC2PayloadUUID resolves an identifier accepted by C2SampleMessage and
// C2GetIOC to a payload UUID. Mythic v4's c2SampleMessage and c2GetIOC actions
// look up a payload by uuid (WHERE payload.uuid=$1), not a C2 profile name.
// If identifier is already a payload UUID it is returned as-is. Otherwise it
// is treated as a C2 profile name and the most recent payload using that
// profile is selected. profileFound reports whether the profile exists.
func (c *Client) resolveC2PayloadUUID(ctx context.Context, identifier string, operationID int) (payloadUUID string, profileFound bool, err error) {
	query := `query VerifyC2Payload($uuid: String!, $operation_id: Int!) {
		payload(where: {uuid: {_eq: $uuid}, operation_id: {_eq: $operation_id}}, limit: 1) {
			uuid
			operation_id
		}
	}`
	if _, parseErr := uuid.Parse(identifier); parseErr == nil {
		result, verifyErr := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{
			"uuid":         identifier,
			"operation_id": operationID,
		})
		if verifyErr != nil {
			return "", false, verifyErr
		}
		payloads := rawInterfaceSlice(result, "payload")
		if len(payloads) == 0 {
			return "", false, ErrNotFound
		}
		if !sameOperationRow(rawInt(rawMap(payloads[0]), "operation_id"), operationID) {
			return "", false, ErrPermissionDenied
		}
		return identifier, true, nil
	}

	resolveQuery := `query ResolveC2ProfilePayload($name: String!, $operation_id: Int!) {
		c2profile(where: {name: {_eq: $name}, deleted: {_eq: false}}, limit: 1) {
			name
			payloadc2profiles(where: {payload: {operation_id: {_eq: $operation_id}}}, order_by: {payload_id: desc}, limit: 1) {
				payload {
					uuid
					operation_id
				}
			}
		}
	}`

	result, err := c.ExecuteRawGraphQL(ctx, resolveQuery, map[string]interface{}{
		"name":         identifier,
		"operation_id": operationID,
	})
	if err != nil {
		return "", false, err
	}

	profiles, _ := result["c2profile"].([]interface{})
	if len(profiles) == 0 {
		return "", false, nil
	}
	profile := rawMap(profiles[0])
	payloadLinks := rawInterfaceSlice(profile, "payloadc2profiles")
	if len(payloadLinks) > 0 {
		link := rawMap(payloadLinks[0])
		payload := rawMap(link["payload"])
		if !sameOperationRow(rawInt(payload, "operation_id"), operationID) {
			return "", true, ErrPermissionDenied
		}
		if id := rawString(payload, "uuid"); id != "" {
			return id, true, nil
		}
	}
	return "", true, nil
}

// C2SampleMessage generates a sample C2 message for testing.
// The v4 c2SampleMessage action requires a payload UUID; profileName may be
// either a payload UUID or a C2 profile name (resolved to a recent payload
// configured with that profile).
func (c *Client) C2SampleMessage(ctx context.Context, profileName string) (*types.C2SampleMessage, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if profileName == "" {
		return nil, WrapError("C2SampleMessage", ErrInvalidInput, "profile name is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "C2SampleMessage", 0)
	if err != nil {
		return nil, err
	}

	payloadUUID, profileFound, err := c.resolveC2PayloadUUID(ctx, profileName, operationID)
	if err != nil {
		return nil, WrapError("C2SampleMessage", err, "failed to resolve payload for C2 profile")
	}
	if payloadUUID == "" {
		if profileFound {
			// Profile exists but is not configured on any payload; the action
			// would iterate zero C2 profiles and return an empty successful output.
			return &types.C2SampleMessage{Message: ""}, nil
		}
		return nil, WrapError("C2SampleMessage", ErrNotFound, fmt.Sprintf("no payload or C2 profile %q found", profileName))
	}

	query := `query C2SampleMessage($uuid: String!) {
		c2SampleMessage(uuid: $uuid) {
			status
			error
			output
		}
	}`

	variables := map[string]interface{}{
		"uuid": payloadUUID,
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return nil, WrapError("C2SampleMessage", err, "failed to generate sample C2 message")
	}

	sampleResult, ok := result["c2SampleMessage"].(map[string]interface{})
	if !ok {
		return nil, WrapError("C2SampleMessage", ErrInvalidResponse, "unexpected response format")
	}

	if status := rawString(sampleResult, "status"); status != "success" {
		return nil, WrapError("C2SampleMessage", ErrOperationFailed, rawString(sampleResult, "error"))
	}

	return &types.C2SampleMessage{
		Message: rawString(sampleResult, "output"),
	}, nil
}

// C2GetIOC retrieves indicators of compromise for a C2 profile.
// The v4 c2GetIOC action requires a payload UUID; profileName may be either a
// payload UUID or a C2 profile name (resolved to a recent payload configured
// with that profile).
func (c *Client) C2GetIOC(ctx context.Context, profileName string) (*types.C2IOC, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if profileName == "" {
		return nil, WrapError("C2GetIOC", ErrInvalidInput, "profile name is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "C2GetIOC", 0)
	if err != nil {
		return nil, err
	}

	payloadUUID, profileFound, err := c.resolveC2PayloadUUID(ctx, profileName, operationID)
	if err != nil {
		return nil, WrapError("C2GetIOC", err, "failed to resolve payload for C2 profile")
	}
	if payloadUUID == "" {
		if profileFound {
			return &types.C2IOC{ProfileName: profileName, Output: ""}, nil
		}
		return nil, WrapError("C2GetIOC", ErrNotFound, fmt.Sprintf("no payload or C2 profile %q found", profileName))
	}

	query := `query C2GetIOC($uuid: String!) {
		c2GetIOC(uuid: $uuid) {
			status
			error
			output
		}
	}`

	variables := map[string]interface{}{
		"uuid": payloadUUID,
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return nil, WrapError("C2GetIOC", err, "failed to get C2 IOCs")
	}

	iocResult, ok := result["c2GetIOC"].(map[string]interface{})
	if !ok {
		return nil, WrapError("C2GetIOC", ErrInvalidResponse, "unexpected response format")
	}

	if status := rawString(iocResult, "status"); status != "success" {
		return nil, WrapError("C2GetIOC", ErrOperationFailed, rawString(iocResult, "error"))
	}

	return &types.C2IOC{
		ProfileName: profileName,
		Output:      rawString(iocResult, "output"),
	}, nil
}

// GetC2ProfileParameters retrieves all configuration parameters for a specific C2 profile.
// These define what options are available when configuring this C2 profile for a payload
// (e.g., callback_host, callback_port, callback_interval, etc.).
func (c *Client) GetC2ProfileParameters(ctx context.Context, profileID int) ([]*types.C2ProfileParameter, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if profileID == 0 {
		return nil, WrapError("GetC2ProfileParameters", ErrInvalidInput, "profile ID is required")
	}

	var query struct {
		C2ProfileParameters []struct {
			ID            int             `graphql:"id"`
			C2ProfileID   int             `graphql:"c2_profile_id"`
			Name          string          `graphql:"name"`
			Description   string          `graphql:"description"`
			DefaultValue  string          `graphql:"default_value"`
			ParameterType string          `graphql:"parameter_type"`
			Required      bool            `graphql:"required"`
			Randomize     bool            `graphql:"randomize"`
			FormatString  string          `graphql:"format_string"`
			VerifierRegex string          `graphql:"verifier_regex"`
			IsCryptoType  bool            `graphql:"crypto_type"`
			Deleted       bool            `graphql:"deleted"`
			Choices       json.RawMessage `graphql:"choices"`
		} `graphql:"c2profileparameters(where: {c2_profile_id: {_eq: $profile_id}, deleted: {_eq: false}}, order_by: {name: asc})"`
	}

	variables := map[string]interface{}{
		"profile_id": profileID,
	}

	err := c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetC2ProfileParameters", err, "failed to query C2 profile parameters")
	}

	parameters := make([]*types.C2ProfileParameter, len(query.C2ProfileParameters))
	for i, p := range query.C2ProfileParameters {
		parameters[i] = &types.C2ProfileParameter{
			ID:            p.ID,
			C2ProfileID:   p.C2ProfileID,
			Name:          p.Name,
			Description:   p.Description,
			DefaultValue:  p.DefaultValue,
			ParameterType: p.ParameterType,
			Required:      p.Required,
			Randomize:     p.Randomize,
			FormatString:  p.FormatString,
			VerifierRegex: p.VerifierRegex,
			IsCryptoType:  p.IsCryptoType,
			Deleted:       p.Deleted,
			Choices:       formatRawJSON(p.Choices),
		}
	}

	return parameters, nil
}
