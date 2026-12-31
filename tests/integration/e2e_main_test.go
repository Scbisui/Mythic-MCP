//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()
	cleanupSharedE2ESetup()
	os.Exit(code)
}
