package sandboxruntime

import (
	"os"
	"testing"
)

// The SDK posts create metrics to the same server from a background goroutine,
// which lands on the test handlers as a second, unexpected request.
func TestMain(m *testing.M) {
	if err := os.Setenv("OPENSANDBOX_DISABLE_METRICS", "1"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
