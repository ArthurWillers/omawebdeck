package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

type HyprlandState struct {
	Available       bool   `json:"available"`
	ActiveWorkspace int    `json:"active_workspace"`
	ActiveTitle     string `json:"active_title"`
	ActiveClass     string `json:"active_class"`
	Workspaces      []int  `json:"workspaces"`
}

type hyprWorkspace struct {
	ID int `json:"id"`
}

type hyprWindow struct {
	Title string `json:"title"`
	Class string `json:"class"`
}

func ReadHyprlandState() HyprlandState {
	if _, err := exec.LookPath("hyprctl"); err != nil {
		return HyprlandState{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	outWS, err := exec.CommandContext(ctx, "hyprctl", "activeworkspace", "-j").Output()
	if err != nil {
		return HyprlandState{}
	}
	var active hyprWorkspace
	if err := json.Unmarshal(outWS, &active); err != nil {
		return HyprlandState{}
	}

	st := HyprlandState{
		Available:       true,
		ActiveWorkspace: active.ID,
	}

	if outWin, err := exec.CommandContext(ctx, "hyprctl", "activewindow", "-j").Output(); err == nil {
		var w hyprWindow
		if json.Unmarshal(outWin, &w) == nil {
			st.ActiveTitle = truncate(w.Title, 42)
			st.ActiveClass = w.Class
		}
	}

	if outAll, err := exec.CommandContext(ctx, "hyprctl", "workspaces", "-j").Output(); err == nil {
		var list []hyprWorkspace
		if json.Unmarshal(outAll, &list) == nil {
			for _, ws := range list {
				if ws.ID > 0 {
					st.Workspaces = append(st.Workspaces, ws.ID)
				}
			}
			sort.Ints(st.Workspaces)
		}
	}
	return st
}

// SwitchWorkspace switches workspaces with full Omarchy multi-monitor support:
// - For 1..10 (deck buttons WS 01..10): uses Omarchy's per-monitor `o.workspaces.focus(ws)()`
//   so it switches workspace 1..10 on whichever monitor is currently focused (same as Super+1..0).
// - For >10 (e.g. direct Waybar pills 11, 12, 13 on secondary monitors) or non-Omarchy setups:
//   focuses the exact global workspace ID via Hyprland Lua or classic hyprctl.
func SwitchWorkspace(ws int) error {
	if ws >= 1 && ws <= 10 {
		omarchyExpr := fmt.Sprintf(`if o and o.workspaces and o.workspaces.focus then o.workspaces.focus(%d)() else error("no-omarchy-ws") end`, ws)
		if err := runHyprctlArgs("eval", omarchyExpr); err == nil {
			return nil
		}
	}
	luaExpr := fmt.Sprintf(`hl.dsp.focus({ workspace = "%d" })`, ws)
	if err := runHyprctlArgs("dispatch", luaExpr); err == nil {
		return nil
	}
	return runHyprctlArgs("dispatch", "workspace", fmt.Sprintf("%d", ws))
}

// RunHyprctl runs a hyprctl command, preserving Lua expressions (hl.dsp.*) as a single argument.
func RunHyprctl(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	// Direct Lua dispatcher expression: "hl.dsp.window.close()"
	if strings.HasPrefix(raw, "hl.") {
		return runHyprctlArgs("dispatch", raw)
	}
	// "dispatch hl.dsp...." -> keep Lua expression intact as 2nd arg
	if strings.HasPrefix(raw, "dispatch ") {
		rest := strings.TrimSpace(strings.TrimPrefix(raw, "dispatch "))
		if strings.HasPrefix(rest, "hl.") {
			return runHyprctlArgs("dispatch", rest)
		}
	}
	parts := strings.Fields(raw)
	return runHyprctlArgs(parts...)
}

func runHyprctlArgs(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hyprctl", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("hyprctl: %s", msg)
		}
		return err
	}
	return nil
}

func truncate(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max-1]) + "…"
}
