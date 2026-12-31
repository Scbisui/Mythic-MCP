//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

const e2eCleanupTimeout = 2 * time.Minute

var e2eCleanupUUIDRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

type e2eCleanupStats struct {
	processesStopped       int
	localFilesRemoved      int
	callbacksDeactivated   int
	payloadsSoftDeleted    int
	tagTypesDeleted        int
	tagsDeleted            int
	filesSoftDeleted       int
	credentialsSoftDeleted int
	artifactsResolved      int
	apiTokensDeleted       int
	warnings               int
}

func (s *e2eCleanupStats) warn(format string, args ...interface{}) {
	s.warnings++
	fmt.Fprintf(os.Stderr, "E2E cleanup WARNING: "+format+"\n", args...)
}

func e2eCleanupDisabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("E2E_KEEP_RESOURCES")))
	return v == "1" || v == "true" || v == "yes"
}

func runE2EAutoCleanup() {
	if e2eCleanupDisabled() {
		fmt.Println("E2E cleanup: skipped (E2E_KEEP_RESOURCES=1)")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), e2eCleanupTimeout)
	defer cancel()

	client, release, err := acquireE2ECleanupClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "E2E cleanup: skipped: %v\n", err)
		return
	}
	defer release()

	me, err := client.GetMe(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "E2E cleanup: skipped: failed to resolve current operation: %v\n", err)
		return
	}
	if me.CurrentOperation == nil || me.CurrentOperation.ID <= 0 {
		fmt.Fprintf(os.Stderr, "E2E cleanup: skipped: authenticated user has no current operation\n")
		return
	}
	operationID := me.CurrentOperation.ID
	fmt.Printf("E2E cleanup: starting operation_id=%d operation=%s username=%s\n",
		operationID, me.CurrentOperation.Name, me.Username)

	stats := &e2eCleanupStats{}

	payloads, payloadErr := client.GetPayloads(ctx)
	if payloadErr != nil {
		stats.warn("failed to list payloads: %v", payloadErr)
	}
	callbacks, callbackErr := client.GetAllCallbacks(ctx)
	if callbackErr != nil {
		stats.warn("failed to list callbacks: %v", callbackErr)
	}
	files, fileErr := client.GetFiles(ctx, 1000)
	if fileErr != nil {
		stats.warn("failed to list files: %v", fileErr)
	}

	payloadUUIDs := classifyE2EPayloadUUIDs(payloads, callbacks, operationID)
	e2eCallbacks := classifyE2ECallbacks(callbacks, operationID, payloadUUIDs)
	e2eFiles := classifyE2EFiles(files, operationID)

	stopE2ESeededProcesses(payloadUUIDs, stats)
	removeE2ELocalFiles(payloadUUIDs, stats)

	cleanupE2ETags(ctx, client, operationID, stats)
	cleanupE2EFiles(ctx, client, e2eFiles, stats)
	cleanupE2ECredentials(ctx, client, operationID, stats)
	cleanupE2EArtifacts(ctx, client, operationID, stats)
	cleanupE2EAPITokens(ctx, client, operationID, stats)
	cleanupE2ECallbacks(ctx, client, e2eCallbacks, stats)
	cleanupE2EPayloads(ctx, client, operationID, payloads, payloadUUIDs, stats)

	fmt.Printf("E2E cleanup: complete processes_stopped=%d local_files_removed=%d callbacks_deactivated=%d payloads_soft_deleted=%d tag_types_deleted=%d tags_deleted=%d files_soft_deleted=%d credentials_soft_deleted=%d artifacts_resolved=%d api_tokens_deleted=%d warnings=%d\n",
		stats.processesStopped,
		stats.localFilesRemoved,
		stats.callbacksDeactivated,
		stats.payloadsSoftDeleted,
		stats.tagTypesDeleted,
		stats.tagsDeleted,
		stats.filesSoftDeleted,
		stats.credentialsSoftDeleted,
		stats.artifactsResolved,
		stats.apiTokensDeleted,
		stats.warnings,
	)
}

func acquireE2ECleanupClient(ctx context.Context) (*mythic.Client, func(), error) {
	sharedE2ESetupMu.Lock()
	var shared *mythic.Client
	if sharedE2ESetup != nil {
		shared = sharedE2ESetup.MythicClient
	}
	sharedE2ESetupMu.Unlock()
	if shared != nil && shared.IsAuthenticated() {
		return shared, func() {}, nil
	}

	mythicURL := getEnvOrDefault("MYTHIC_URL", "https://127.0.0.1:7443")
	apiToken := strings.TrimSpace(os.Getenv("MYTHIC_API_TOKEN"))
	if apiToken != "" {
		client, err := mythic.NewClient(&mythic.Config{
			ServerURL:     mythicURL,
			APIToken:      apiToken,
			SSL:           true,
			SkipTLSVerify: true,
			Timeout:       30 * time.Second,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("create API-token client: %w", err)
		}
		if err := client.EnsureAuthenticated(ctx); err != nil {
			_ = client.Close()
			return nil, nil, fmt.Errorf("validate API token: %w", err)
		}
		return client, func() { client.Logout(); _ = client.Close() }, nil
	}

	username := getEnvOrDefault("MYTHIC_USERNAME", "mythic_admin")
	password := os.Getenv("MYTHIC_PASSWORD")
	if password == "" {
		return nil, nil, errors.New("no MYTHIC_API_TOKEN or MYTHIC_PASSWORD configured")
	}
	client, err := mythic.NewClient(&mythic.Config{
		ServerURL:     mythicURL,
		Username:      username,
		Password:      password,
		SSL:           true,
		SkipTLSVerify: true,
		Timeout:       30 * time.Second,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create password client: %w", err)
	}
	if err := client.Login(ctx); err != nil {
		_ = client.Close()
		return nil, nil, fmt.Errorf("login: %w", err)
	}
	return client, func() { client.Logout(); _ = client.Close() }, nil
}

func isE2EPayloadDescription(description string) bool {
	d := strings.ToLower(strings.TrimSpace(description))
	if d == "" {
		return false
	}
	return strings.HasPrefix(d, "e2e ") ||
		strings.Contains(d, "e2e seed payload") ||
		strings.Contains(d, "updated via e2e test") ||
		d == "workflow test payload" ||
		strings.HasPrefix(d, "rebuilt by ")
}

func isE2ECallbackDescription(description string) bool {
	d := strings.ToLower(strings.TrimSpace(description))
	if d == "" {
		return false
	}
	return strings.Contains(d, "e2e seed payload") ||
		strings.Contains(d, "workflow test callback") ||
		strings.Contains(d, "updated via e2e test") ||
		strings.HasPrefix(d, "e2e ")
}

func isE2ETagTypeName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	for _, prefix := range []string{"e2e test tag", "e2e list tag", "test apply tag", "workflow tag", "multi tag type"} {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

func isE2EFileName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	if strings.HasPrefix(n, "e2e-") ||
		strings.HasPrefix(n, "bulk-test-") ||
		strings.HasPrefix(n, "multi-test-") ||
		strings.Contains(n, "bulkfiledownload") {
		return true
	}
	return n == "workflow-test.txt" || n == "test-tag-file.txt"
}

func isE2ECredential(c *types.Credential) bool {
	if c == nil || c.Deleted {
		return false
	}
	comment := strings.ToLower(strings.TrimSpace(c.Comment))
	account := strings.ToLower(strings.TrimSpace(c.Account))
	realm := strings.ToLower(strings.TrimSpace(c.Realm))
	if strings.Contains(comment, "e2e") || strings.Contains(comment, "workflow test") {
		return true
	}
	if strings.HasPrefix(account, "test-user-") ||
		strings.HasPrefix(account, "list-user-") ||
		strings.HasPrefix(account, "workflow-user-") {
		return true
	}
	return realm == "test.example.com" || realm == "list.example.com" || realm == "workflow.test"
}

func isE2EArtifact(a *types.Artifact) bool {
	if a == nil {
		return false
	}
	base := strings.ToLower(strings.TrimSpace(a.BaseArtifact))
	text := strings.ToLower(strings.TrimSpace(a.Artifact))
	host := strings.ToLower(strings.TrimSpace(a.Host))
	return strings.Contains(base, "e2e") ||
		strings.Contains(text, "e2e") ||
		strings.HasPrefix(host, "e2e-filter-host-") ||
		host == "test-host.local" ||
		host == "updated-host.local" ||
		host == "list-host.local" ||
		host == "type-host.local" ||
		host == "workflow-host" ||
		host == "workflow-host-updated" ||
		host == "task-artifact-host"
}

func isE2EAPITokenName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(n, "e2e-test-token-") || strings.HasPrefix(n, "e2e-token-only-")
}

func classifyE2EPayloadUUIDs(payloads []*types.Payload, callbacks []*types.Callback, operationID int) map[string]bool {
	uuids := map[string]bool{}
	for _, p := range payloads {
		if p == nil || p.OperationID != operationID || p.UUID == "" {
			continue
		}
		if isE2EPayloadDescription(p.Description) {
			uuids[strings.ToLower(p.UUID)] = true
		}
	}
	for _, cb := range callbacks {
		if cb == nil || cb.OperationID != operationID || cb.Payload == nil {
			continue
		}
		uuid := strings.ToLower(strings.TrimSpace(cb.Payload.UUID))
		if uuid != "" && isE2EPayloadDescription(cb.Payload.Description) {
			uuids[uuid] = true
		}
	}
	return uuids
}

func classifyE2ECallbacks(callbacks []*types.Callback, operationID int, payloadUUIDs map[string]bool) []*types.Callback {
	out := make([]*types.Callback, 0)
	for _, cb := range callbacks {
		if cb == nil || cb.OperationID != operationID {
			continue
		}
		if cb.Payload != nil {
			uuid := strings.ToLower(strings.TrimSpace(cb.Payload.UUID))
			if payloadUUIDs[uuid] || isE2EPayloadDescription(cb.Payload.Description) {
				out = append(out, cb)
			}
			continue
		}
		if isE2ECallbackDescription(cb.Description) {
			out = append(out, cb)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DisplayID < out[j].DisplayID })
	return out
}

func classifyE2EFiles(files []*mythic.FileMeta, operationID int) []*mythic.FileMeta {
	out := make([]*mythic.FileMeta, 0)
	for _, f := range files {
		if f == nil || f.OperationID != operationID || f.Deleted || f.AgentFileID == "" {
			continue
		}
		if isE2EFileName(f.Filename) {
			out = append(out, f)
		}
	}
	return out
}

func cleanupE2ETags(ctx context.Context, client *mythic.Client, operationID int, stats *e2eCleanupStats) {
	tagTypes, err := client.GetTagTypes(ctx)
	if err != nil {
		stats.warn("failed to list tag types: %v", err)
		return
	}
	e2eTypeIDs := map[int]bool{}
	for _, tt := range tagTypes {
		if tt == nil || tt.OperationID != operationID || tt.ID == 0 {
			continue
		}
		if isE2ETagTypeName(tt.Name) {
			e2eTypeIDs[tt.ID] = true
		}
	}
	if len(e2eTypeIDs) == 0 {
		return
	}

	tags, err := client.GetTagsByOperation(ctx, operationID)
	if err != nil {
		stats.warn("failed to list tags: %v", err)
	} else {
		for _, tag := range tags {
			if tag == nil || tag.OperationID != operationID || !e2eTypeIDs[tag.TagTypeID] {
				continue
			}
			if err := client.DeleteTag(ctx, tag.ID); err != nil {
				if !isCleanupNotFound(err) {
					stats.warn("failed to delete tag %d: %v", tag.ID, err)
				}
				continue
			}
			stats.tagsDeleted++
		}
	}

	ids := make([]int, 0, len(e2eTypeIDs))
	for id := range e2eTypeIDs {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		if err := client.DeleteTagType(ctx, id); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to delete tag type %d: %v", id, err)
			}
			continue
		}
		stats.tagTypesDeleted++
	}
}

func cleanupE2EFiles(ctx context.Context, client *mythic.Client, files []*mythic.FileMeta, stats *e2eCleanupStats) {
	for _, f := range files {
		if err := client.DeleteFile(ctx, f.AgentFileID); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to soft-delete file %s: %v", f.AgentFileID, err)
			}
			continue
		}
		stats.filesSoftDeleted++
	}
}

func cleanupE2ECredentials(ctx context.Context, client *mythic.Client, operationID int, stats *e2eCleanupStats) {
	creds, err := client.GetCredentials(ctx)
	if err != nil {
		stats.warn("failed to list credentials: %v", err)
		return
	}
	for _, cred := range creds {
		if cred == nil || cred.OperationID != operationID || !isE2ECredential(cred) {
			continue
		}
		if err := client.DeleteCredential(ctx, cred.ID); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to soft-delete credential %d: %v", cred.ID, err)
			}
			continue
		}
		stats.credentialsSoftDeleted++
	}
}

func cleanupE2EArtifacts(ctx context.Context, client *mythic.Client, operationID int, stats *e2eCleanupStats) {
	const query = `query E2EUnresolvedArtifacts($operation_id: Int!) {
		taskartifact(where: {operation_id: {_eq: $operation_id}, resolved: {_eq: false}}, order_by: {id: asc}) {
			id
			artifact_text
			base_artifact
			host
			operation_id
		}
	}`
	res, err := client.ExecuteRawGraphQL(ctx, query, map[string]interface{}{"operation_id": operationID})
	if err != nil {
		stats.warn("failed to list unresolved artifacts: %v", err)
		return
	}
	rows, _ := res["taskartifact"].([]interface{})
	for _, raw := range rows {
		m, _ := raw.(map[string]interface{})
		a := &types.Artifact{
			ID:           mapInt(m, "id"),
			Artifact:     mapString(m, "artifact_text"),
			BaseArtifact: mapString(m, "base_artifact"),
			Host:         mapString(m, "host"),
			OperationID:  mapInt(m, "operation_id"),
		}
		if a.ID == 0 || a.OperationID != operationID || !isE2EArtifact(a) {
			continue
		}
		if err := client.DeleteArtifact(ctx, a.ID); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to resolve artifact %d: %v", a.ID, err)
			}
			continue
		}
		stats.artifactsResolved++
	}
}

func cleanupE2EAPITokens(ctx context.Context, client *mythic.Client, operationID int, stats *e2eCleanupStats) {
	tokens, err := client.GetAPITokens(ctx)
	if err != nil {
		stats.warn("failed to list API tokens: %v", err)
		return
	}
	configuredToken := strings.TrimSpace(os.Getenv("MYTHIC_API_TOKEN"))
	for _, token := range tokens {
		if token == nil || token.Deleted || !isE2EAPITokenName(token.Name) {
			continue
		}
		if token.OperationID != nil && *token.OperationID != operationID {
			continue
		}
		if configuredToken != "" && token.TokenValue == configuredToken {
			continue
		}
		if err := client.DeleteAPIToken(ctx, token.ID); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to delete API token %d: %v", token.ID, err)
			}
			continue
		}
		stats.apiTokensDeleted++
	}
}

func cleanupE2ECallbacks(ctx context.Context, client *mythic.Client, callbacks []*types.Callback, stats *e2eCleanupStats) {
	for _, cb := range callbacks {
		if cb == nil || !cb.Active {
			continue
		}
		active := false
		if err := client.UpdateCallback(ctx, &types.CallbackUpdateRequest{
			CallbackDisplayID: cb.DisplayID,
			Active:            &active,
		}); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to deactivate callback %d: %v", cb.DisplayID, err)
			}
			continue
		}
		stats.callbacksDeactivated++
	}
}

func cleanupE2EPayloads(ctx context.Context, client *mythic.Client, operationID int, payloads []*types.Payload, payloadUUIDs map[string]bool, stats *e2eCleanupStats) {
	seen := map[string]bool{}
	for _, p := range payloads {
		if p == nil || p.OperationID != operationID || p.UUID == "" || p.Deleted {
			continue
		}
		uuid := strings.ToLower(strings.TrimSpace(p.UUID))
		if !payloadUUIDs[uuid] || seen[uuid] {
			continue
		}
		seen[uuid] = true
		if err := client.DeletePayload(ctx, p.UUID); err != nil {
			if !isCleanupNotFound(err) {
				stats.warn("failed to soft-delete payload %s: %v", p.UUID, err)
			}
			continue
		}
		stats.payloadsSoftDeleted++
	}
}

func isCleanupNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "no rows in result set")
}

func stopE2ESeededProcesses(payloadUUIDs map[string]bool, stats *e2eCleanupStats) {
	for _, proc := range findE2ESeededProcesses(payloadUUIDs) {
		if err := terminateE2EProcess(proc.PID); err != nil {
			stats.warn("failed to stop seeded process pid=%d path=%s: %v", proc.PID, proc.Exe, err)
			continue
		}
		stats.processesStopped++
		fmt.Printf("E2E cleanup: stopped seeded process pid=%d path=%s\n", proc.PID, proc.Exe)
	}
}

type e2eProcessInfo struct {
	PID int
	Exe string
}

func findE2ESeededProcesses(payloadUUIDs map[string]bool) []e2eProcessInfo {
	if len(payloadUUIDs) == 0 {
		return nil
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	self := os.Getpid()
	uid := os.Getuid()
	out := make([]e2eProcessInfo, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || pid == self {
			continue
		}
		if info, err := os.Stat(filepath.Join("/proc", entry.Name())); err == nil {
			if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uid {
				continue
			}
		}
		exe, err := os.Readlink(filepath.Join("/proc", entry.Name(), "exe"))
		if err != nil {
			continue
		}
		exe = strings.TrimSuffix(exe, " (deleted)")
		if e2eTempPayloadPathMatches(exe, payloadUUIDs) {
			out = append(out, e2eProcessInfo{PID: pid, Exe: exe})
		}
	}
	return out
}

func e2eTempPayloadPathMatches(exePath string, payloadUUIDs map[string]bool) bool {
	if exePath == "" || len(payloadUUIDs) == 0 {
		return false
	}
	cleaned := filepath.Clean(strings.TrimSuffix(exePath, " (deleted)"))
	if filepath.Dir(cleaned) != filepath.Clean(os.TempDir()) {
		return false
	}
	base := filepath.Base(cleaned)
	matches := e2eCleanupUUIDRe.FindString(base)
	if matches == "" {
		return false
	}
	uuid := strings.ToLower(matches)
	if !payloadUUIDs[uuid] {
		return false
	}
	lowerBase := strings.ToLower(base)
	return strings.HasSuffix(lowerBase, "-"+uuid) || lowerBase == uuid
}

func terminateE2EProcess(pid int) error {
	if pid <= 1 {
		return nil
	}
	signal := func(sig syscall.Signal) error {
		pgid, err := syscall.Getpgid(pid)
		if err == nil && pgid == pid {
			err = syscall.Kill(-pid, sig)
		} else {
			err = syscall.Kill(pid, sig)
		}
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	}
	if err := signal(syscall.SIGTERM); err != nil {
		return err
	}
	if waitForE2EProcessExit(pid, 2*time.Second) {
		return nil
	}
	if err := signal(syscall.SIGKILL); err != nil {
		return err
	}
	if waitForE2EProcessExit(pid, time.Second) {
		return nil
	}
	return fmt.Errorf("process %d still alive after SIGKILL", pid)
}

func waitForE2EProcessExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !e2eProcessAlive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func e2eProcessAlive(pid int) bool {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	s := string(data)
	idx := strings.LastIndexByte(s, ')')
	if idx < 0 || idx+2 >= len(s) {
		return false
	}
	state := s[idx+2]
	return state != 'Z' && state != 'X'
}

func removeE2ELocalFiles(payloadUUIDs map[string]bool, stats *e2eCleanupStats) {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		stats.warn("failed to read temp directory: %v", err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		match := strings.HasPrefix(lower, "e2e-seed-") && strings.HasSuffix(lower, ".log")
		if !match && len(payloadUUIDs) > 0 {
			matches := e2eCleanupUUIDRe.FindString(name)
			if matches != "" && payloadUUIDs[strings.ToLower(matches)] {
				match = strings.HasSuffix(lower, "-"+strings.ToLower(matches)) || lower == strings.ToLower(matches)
			}
		}
		if !match {
			continue
		}
		path := filepath.Join(os.TempDir(), name)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			stats.warn("failed to remove local E2E file %s: %v", path, err)
			continue
		}
		stats.localFilesRemoved++
	}
}
