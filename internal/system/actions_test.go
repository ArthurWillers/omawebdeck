package system

import (
	"testing"
	"time"

	"github.com/avw/omawebdeck/internal/config"
)

func TestHyprctlValidation(t *testing.T) {
	bad := []string{
		"dispatch killactive; rm -rf /",
		"dispatch exec $(whoami)",
		"dispatch exec `id`",
		"dispatch exec foo | bar",
		"unknownsubcmd foo",
	}
	for _, cmd := range bad {
		if err := RunHyprctl(cmd); err == nil {
			t.Fatalf("expected RunHyprctl(%q) to be rejected", cmd)
		}
	}
}

func TestShellDisabledAndTimeout(t *testing.T) {
	cfg := config.Default()
	cfg.Server.AllowShellExec = false
	err := ExecuteButton(cfg, config.Button{Kind: "shell", Command: "echo hi"})
	if err == nil {
		t.Fatal("expected shell execution to fail when AllowShellExec=false")
	}

	// Verify runCommandGroup kills timed-out process group promptly
	start := time.Now()
	err = runCommandGroup(150*time.Millisecond, "sh", "-c", "sleep 5")
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout took too long: %v", time.Since(start))
	}
}
