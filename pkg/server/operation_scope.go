package server

import (
	"fmt"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// validateReturnedOperation rejects a single row when no current operation is
// known, when the row has no valid operation_id (0), or when the row's
// operation_id does not match the authenticated session's current operation.
func (s *Server) validateReturnedOperation(what string, rowID, rowOpID int) error {
	opID := s.scopedOperationID()
	if opID <= 0 {
		return fmt.Errorf("permission denied: no current operation is available for this session; refusing access to %s %d", what, rowID)
	}
	if rowOpID <= 0 {
		return fmt.Errorf("permission denied: %s %d has no valid operation_id; refusing access to operation-owned data", what, rowID)
	}
	if rowOpID != opID {
		return fmt.Errorf(
			"permission denied: %s %d belongs to operation %d, not the current operation %d; cross-operation access is not allowed",
			what, rowID, rowOpID, opID,
		)
	}
	return nil
}

func (s *Server) validateCallbackOperation(cb *types.Callback) error {
	if cb == nil {
		return nil
	}
	return s.validateReturnedOperation("callback", cb.DisplayID, cb.OperationID)
}

func (s *Server) validateCredentialOperation(cred *types.Credential) error {
	if cred == nil {
		return nil
	}
	return s.validateReturnedOperation("credential", cred.ID, cred.OperationID)
}

func (s *Server) validateArtifactOperation(artifact *types.Artifact) error {
	if artifact == nil {
		return nil
	}
	return s.validateReturnedOperation("artifact", artifact.ID, artifact.OperationID)
}

func (s *Server) validatePayloadOperation(payload *types.Payload) error {
	if payload == nil {
		return nil
	}
	return s.validateReturnedOperation("payload", payload.ID, payload.OperationID)
}

func (s *Server) validateTaskOperation(task *mythic.Task) error {
	if task == nil {
		return nil
	}
	return s.validateReturnedOperation("task", task.DisplayID, task.OperationID)
}
