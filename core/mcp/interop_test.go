package mcp

import (
	"context"
	"testing"
	"time"
)

func TestUnsupportedHandshakeFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c := New("bash", []string{"-c", `read -r _; echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"1900-01-01"}}'; read -r _`}, t.TempDir(), []string{})
	defer c.Stop()
	if err := c.Start(ctx); err == nil {
		t.Fatal("unsupported protocol accepted")
	}
}
