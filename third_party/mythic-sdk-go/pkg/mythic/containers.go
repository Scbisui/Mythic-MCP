package mythic

import (
	"context"
	"encoding/base64"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// ContainerListFiles lists files and folders in a Docker container directory.
// This is useful for browsing payload type and C2 profile container filesystems
// during development and debugging.
//
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - containerName: Name of the Docker container (e.g., "mythic_athena", "http")
//   - path: Path within the container to list (e.g., "/Mythic", "/srv")
//
// Returns:
//   - []*types.ContainerFileInfo: List of files and directories
//   - error: Error if the operation fails
func (c *Client) ContainerListFiles(ctx context.Context, containerName, path string) ([]*types.ContainerFileInfo, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	// Validate input
	if containerName == "" {
		return nil, WrapError("ContainerListFiles", ErrInvalidInput, "container name cannot be empty")
	}
	if path == "" {
		return nil, WrapError("ContainerListFiles", ErrInvalidInput, "path cannot be empty")
	}

	var query struct {
		Response struct {
			Status  string   `graphql:"status"`
			Error   string   `graphql:"error"`
			Files   []string `graphql:"files"`
			Folders []string `graphql:"folders"`
		} `graphql:"containerListFiles(container_name: $container_name, path: $path)"`
	}

	variables := map[string]interface{}{
		"container_name": containerName,
		"path":           path,
	}

	if err := c.executeQuery(ctx, &query, variables); err != nil {
		return nil, WrapError("ContainerListFiles", err, "failed to list container files")
	}

	if query.Response.Status != "success" {
		return nil, WrapError("ContainerListFiles", ErrOperationFailed, query.Response.Error)
	}

	files := make([]*types.ContainerFileInfo, 0, len(query.Response.Files)+len(query.Response.Folders))
	for _, name := range query.Response.Files {
		files = append(files, &types.ContainerFileInfo{
			Name:  name,
			IsDir: false,
		})
	}
	for _, name := range query.Response.Folders {
		files = append(files, &types.ContainerFileInfo{
			Name:  name,
			IsDir: true,
		})
	}

	return files, nil
}

// ContainerDownloadFile downloads a file from a Docker container.
//
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - containerName: Name of the Docker container
//   - filename: Path or filename of the file within the container
//
// Returns:
//   - []byte: File content
//   - error: Error if the operation fails
func (c *Client) ContainerDownloadFile(ctx context.Context, containerName, filename string) ([]byte, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	// Validate input
	if containerName == "" {
		return nil, WrapError("ContainerDownloadFile", ErrInvalidInput, "container name cannot be empty")
	}
	if filename == "" {
		return nil, WrapError("ContainerDownloadFile", ErrInvalidInput, "path cannot be empty")
	}

	var query struct {
		Response struct {
			Status   string `graphql:"status"`
			Error    string `graphql:"error"`
			Content  string `graphql:"data"`
			Filename string `graphql:"filename"`
			Version  string `graphql:"version"`
		} `graphql:"containerDownloadFile(container_name: $container_name, filename: $filename)"`
	}

	variables := map[string]interface{}{
		"container_name": containerName,
		"filename":       filename,
	}

	if err := c.executeQuery(ctx, &query, variables); err != nil {
		return nil, WrapError("ContainerDownloadFile", err, "failed to download container file")
	}

	if query.Response.Status != "success" {
		return nil, WrapError("ContainerDownloadFile", ErrOperationFailed, query.Response.Error)
	}

	content, err := base64.StdEncoding.DecodeString(query.Response.Content)
	if err != nil {
		return nil, WrapError("ContainerDownloadFile", err, "failed to decode file content")
	}

	return content, nil
}

// ContainerWriteFile writes a file to a Docker container.
//
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - containerName: Name of the Docker container
//   - filePath: Path where the file should be written in the container
//   - content: File content as bytes
//
// Returns:
//   - error: Error if the operation fails
func (c *Client) ContainerWriteFile(ctx context.Context, containerName, filePath string, content []byte) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	// Validate input
	if containerName == "" {
		return WrapError("ContainerWriteFile", ErrInvalidInput, "container name cannot be empty")
	}
	if filePath == "" {
		return WrapError("ContainerWriteFile", ErrInvalidInput, "path cannot be empty")
	}

	encodedContent := base64.StdEncoding.EncodeToString(content)

	var mutation struct {
		Response struct {
			Status   string `graphql:"status"`
			Error    string `graphql:"error"`
			Filename string `graphql:"filename"`
			Version  string `graphql:"version"`
		} `graphql:"containerWriteFile(container_name: $container_name, file_path: $file_path, data: $data)"`
	}

	variables := map[string]interface{}{
		"container_name": containerName,
		"file_path":      filePath,
		"data":           encodedContent,
	}

	if err := c.executeMutation(ctx, &mutation, variables); err != nil {
		return WrapError("ContainerWriteFile", err, "failed to write container file")
	}

	if mutation.Response.Status != "success" {
		return WrapError("ContainerWriteFile", ErrOperationFailed, mutation.Response.Error)
	}

	return nil
}

// ContainerRemoveFile removes a file from a Docker container.
//
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - containerName: Name of the Docker container
//   - filename: Path or filename of the file to remove in the container
//
// Returns:
//   - error: Error if the operation fails
func (c *Client) ContainerRemoveFile(ctx context.Context, containerName, filename string) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	// Validate input
	if containerName == "" {
		return WrapError("ContainerRemoveFile", ErrInvalidInput, "container name cannot be empty")
	}
	if filename == "" {
		return WrapError("ContainerRemoveFile", ErrInvalidInput, "path cannot be empty")
	}

	var mutation struct {
		Response struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"containerRemoveFile(container_name: $container_name, filename: $filename)"`
	}

	variables := map[string]interface{}{
		"container_name": containerName,
		"filename":       filename,
	}

	if err := c.executeMutation(ctx, &mutation, variables); err != nil {
		return WrapError("ContainerRemoveFile", err, "failed to remove container file")
	}

	if mutation.Response.Status != "success" {
		return WrapError("ContainerRemoveFile", ErrOperationFailed, mutation.Response.Error)
	}

	return nil
}
