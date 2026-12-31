//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

func TestE2ECleanupMarkerMatching(t *testing.T) {
	payloadDescriptions := []struct {
		description string
		want        bool
	}{
		{"E2E seed payload", true},
		{"E2E create payload 123", true},
		{"E2E delete payload 456", true},
		{"E2E probe payload delete me", true},
		{"Updated via E2E test 789", true},
		{"Workflow test payload", true},
		{"Rebuilt by claude/goad_lab-bot at 2026", true},
		{"Created by mythic_admin for baseline", false},
		{"", false},
	}
	for _, tc := range payloadDescriptions {
		if got := isE2EPayloadDescription(tc.description); got != tc.want {
			t.Errorf("isE2EPayloadDescription(%q) = %v, want %v", tc.description, got, tc.want)
		}
	}

	callbackDescriptions := []struct {
		description string
		want        bool
	}{
		{"E2E seed payload", true},
		{"Workflow test callback", true},
		{"Updated via E2E test 123", true},
		{"operator callback", false},
		{"", false},
	}
	for _, tc := range callbackDescriptions {
		if got := isE2ECallbackDescription(tc.description); got != tc.want {
			t.Errorf("isE2ECallbackDescription(%q) = %v, want %v", tc.description, got, tc.want)
		}
	}

	tagTypeNames := []struct {
		name string
		want bool
	}{
		{"E2E Test Tag-123", true},
		{"E2E Test Tag-123-updated", true},
		{"E2E List Tag-123", true},
		{"Test Apply Tag-123", true},
		{"Workflow Tag-123", true},
		{"Multi Tag Type-123-A", true},
		{"FileDownloaded", false},
		{"FilePreviewed", false},
	}
	for _, tc := range tagTypeNames {
		if got := isE2ETagTypeName(tc.name); got != tc.want {
			t.Errorf("isE2ETagTypeName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}

	fileNames := []struct {
		name string
		want bool
	}{
		{"e2e-file-123.txt", true},
		{"e2e-hosted.txt", true},
		{"bulk-test-1-123.txt", true},
		{"multi-test-1-123.txt", true},
		{"BulkFileDownload.zip", true},
		{"workflow-test.txt", true},
		{"test-tag-file.txt", true},
		{"artex-agent.exe", false},
		{"test.txt", false},
	}
	for _, tc := range fileNames {
		if got := isE2EFileName(tc.name); got != tc.want {
			t.Errorf("isE2EFileName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}

	if !isE2ECredential(&types.Credential{Account: "test-user-1"}) ||
		!isE2ECredential(&types.Credential{Realm: "workflow.test"}) ||
		!isE2ECredential(&types.Credential{Comment: "Updated E2E test credential"}) {
		t.Errorf("expected E2E credentials to be classified")
	}
	if isE2ECredential(&types.Credential{Account: "baseline", Comment: "operator credential"}) ||
		isE2ECredential(&types.Credential{Account: "test-user-1", Deleted: true}) {
		t.Errorf("unexpected E2E credential classification")
	}

	if !isE2EArtifact(&types.Artifact{BaseArtifact: "E2ECreateArtifact"}) ||
		!isE2EArtifact(&types.Artifact{Artifact: `C:\Temp\e2e-workflow-1.exe`}) ||
		!isE2EArtifact(&types.Artifact{Host: "e2e-filter-host-1"}) {
		t.Errorf("expected E2E artifacts to be classified")
	}
	if isE2EArtifact(&types.Artifact{Artifact: "8.8.8.8", Host: "baseline-host"}) {
		t.Errorf("unexpected E2E artifact classification")
	}

	if !isE2EAPITokenName("e2e-test-token-123") || !isE2EAPITokenName("e2e-token-only-123") || isE2EAPITokenName("operator-token") {
		t.Errorf("unexpected E2E API token classification")
	}
}

func TestE2ECleanupClassifiesLinkedResources(t *testing.T) {
	const opID = 10
	payloads := []*types.Payload{
		{ID: 1, UUID: "11111111-1111-1111-1111-111111111111", OperationID: opID, Description: "E2E seed payload"},
		{ID: 2, UUID: "22222222-2222-2222-2222-222222222222", OperationID: opID, Description: "Updated via E2E test 1"},
		{ID: 3, UUID: "33333333-3333-3333-3333-333333333333", OperationID: opID, Description: "baseline payload"},
		{ID: 4, UUID: "44444444-4444-4444-4444-444444444444", OperationID: opID + 1, Description: "E2E seed payload"},
	}
	callbacks := []*types.Callback{
		{DisplayID: 1, OperationID: opID, Description: "E2E seed payload", Active: true, Payload: &types.CallbackPayload{UUID: payloads[0].UUID}},
		{DisplayID: 2, OperationID: opID, Description: "operator", Active: true, Payload: &types.CallbackPayload{UUID: payloads[1].UUID}},
		{DisplayID: 3, OperationID: opID, Description: "Workflow test callback", Active: true, Payload: &types.CallbackPayload{UUID: payloads[2].UUID, Description: payloads[2].Description}},
	}
	uuids := classifyE2EPayloadUUIDs(payloads, callbacks, opID)
	if !uuids[payloads[0].UUID] || !uuids[payloads[1].UUID] {
		t.Fatalf("expected E2E payload UUIDs, got %v", uuids)
	}
	if uuids[payloads[2].UUID] || uuids[payloads[3].UUID] {
		t.Fatalf("unexpected payload UUIDs classified as E2E: %v", uuids)
	}
	classified := classifyE2ECallbacks(callbacks, opID, uuids)
	if len(classified) != 2 || classified[0].DisplayID != 1 || classified[1].DisplayID != 2 {
		t.Fatalf("classifyE2ECallbacks returned %+v, want display IDs 1 and 2", classified)
	}

	files := []*mythic.FileMeta{
		{OperationID: opID, AgentFileID: "a", Filename: "e2e-file-1.txt"},
		{OperationID: opID, AgentFileID: "b", Filename: "baseline.txt"},
		{OperationID: opID, AgentFileID: "c", Filename: "e2e-file-2.txt", Deleted: true},
	}
	e2eFiles := classifyE2EFiles(files, opID)
	if len(e2eFiles) != 1 || e2eFiles[0].AgentFileID != "a" {
		t.Fatalf("classifyE2EFiles returned %+v, want file a", e2eFiles)
	}
}

func TestE2ECleanupTempPayloadPathMatching(t *testing.T) {
	uuid := "0a3e1211-0cb6-4366-81c6-6bf3a8786d7c"
	uuids := map[string]bool{uuid: true}
	temp := filepath.Clean(os.TempDir())

	cases := []struct {
		path string
		want bool
	}{
		{filepath.Join(temp, "poseidon-"+uuid), true},
		{filepath.Join(temp, "e2e-seed-poseidon-"+uuid), true},
		{filepath.Join(temp, "poseidon-"+uuid) + " (deleted)", true},
		{filepath.Join(temp, "poseidon-00000000-0000-0000-0000-000000000000"), false},
		{filepath.Join(temp, "operator-tool"), false},
		{filepath.Join("/var/tmp", "poseidon-"+uuid), false},
	}
	for _, tc := range cases {
		if got := e2eTempPayloadPathMatches(tc.path, uuids); got != tc.want {
			t.Errorf("e2eTempPayloadPathMatches(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestE2ECleanupStopsMatchingSeededProcess(t *testing.T) {
	if _, err := os.Stat("/proc/self/exe"); err != nil {
		t.Skip("requires /proc")
	}
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep binary not available")
	}
	bin, err := os.ReadFile(sleepPath)
	if err != nil {
		t.Skipf("cannot read sleep binary: %v", err)
	}
	uuid := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	exePath := filepath.Join(os.TempDir(), "poseidon-"+uuid)
	if err := os.WriteFile(exePath, bin, 0o755); err != nil {
		t.Fatalf("write temp payload binary: %v", err)
	}
	defer os.Remove(exePath)

	cmd := exec.Command(exePath, "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start temp payload process: %v", err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	procs := findE2ESeededProcesses(map[string]bool{uuid: true})
	found := false
	for _, p := range procs {
		if p.PID == cmd.Process.Pid {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("findE2ESeededProcesses(%v) did not include pid %d", procs, cmd.Process.Pid)
	}
	if err := terminateE2EProcess(cmd.Process.Pid); err != nil {
		t.Fatalf("terminateE2EProcess: %v", err)
	}
	if e2eProcessAlive(cmd.Process.Pid) {
		t.Fatalf("process %d is still alive after terminate", cmd.Process.Pid)
	}
	_, _ = cmd.Process.Wait()
	waited = true
}
