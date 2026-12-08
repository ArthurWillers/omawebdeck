package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxAuditBytes = 2 * 1024 * 1024 // 2 MiB

type Logger struct {
	mu   sync.Mutex
	path string
}

func NewLogger(dir string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, "audit.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	return &Logger{path: p}, nil
}

// Log records an action or security event to audit.log (0600) with simple rotation.
// Never pass secrets (tokens, passwords, client_secret, SDP) in target.
func (l *Logger) Log(deviceID, remoteIP, action, target string, ok bool) {
	if l == nil {
		return
	}
	if deviceID == "" {
		deviceID = "-"
	}
	if remoteIP == "" {
		remoteIP = "-"
	}
	target = sanitizeField(target)
	action = sanitizeField(action)

	status := "OK"
	if !ok {
		status = "FAIL"
	}
	line := fmt.Sprintf("%s device=%s ip=%s action=%s target=%q status=%s\n",
		time.Now().UTC().Format(time.RFC3339),
		deviceID, remoteIP, action, target, status,
	)

	l.mu.Lock()
	defer l.mu.Unlock()

	if info, err := os.Stat(l.path); err == nil && info.Size() >= maxAuditBytes {
		_ = os.Rename(l.path, l.path+".1")
		_ = os.Chmod(l.path+".1", 0o600)
	}

	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

func sanitizeField(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}
