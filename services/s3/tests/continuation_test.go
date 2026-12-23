package tests

import (
	"os"
	"testing"

	"github.com/rgglez/go-storage/v5/tests"
)

func TestResumeListing(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skip("integration disabled")
	}
	tests.TestResumeListing(t, setupTest(t))
}
