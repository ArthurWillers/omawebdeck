package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	hyprctlOnce sync.Once
	hyprctlPath string
)

func hasHyprctl() bool {
	hyprctlOnce.Do(func() {
		hyprctlPath, _ = exec.LookPath("hyprctl")
	})
	return hyprctlPath != ""
}

type MonitorWS struct {
	Name            string `json:"name"`
	Focused         bool   `json:"focused"`
	ActiveWS        int    `json:"active_ws"`
	Workspaces      []int  `json:"workspaces"`
	EmptyWorkspaces []int  `json:"empty_workspaces,omitempty"`
}

type HyprlandState struct {
	Available       bool        `json:"available"`
	ActiveWorkspace int         `json:"active_workspace"`
	ActiveTitle     string      `json:"active_title"`
	ActiveClass     string      `json:"active_class"`
	Workspaces      []int       `json:"workspaces"`
	Monitors        []MonitorWS `json:"monitors,omitempty"`
}

type hyprWorkspace struct {
	ID      int    `json:"id"`
	Monitor string `json:"monitor"`
	Windows int    `json:"windows"`
}

type hyprMonitor struct {
	Name            string `json:"name"`
	Focused         bool   `json:"focused"`
	ActiveWorkspace struct {
		ID int `json:"id"`
	} `json:"activeWorkspace"`
}

type hyprWindow struct {
	Title string `json:"title"`
	Class string `json:"class"`
}

func ReadHyprlandState() HyprlandState {
	if !hasHyprctl() {
		return HyprlandState{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	var (
		outWS, outWin, outAll, outMon []byte
		errWS, errWin, errAll, errMon error
		wg                            sync.WaitGroup
	)
	wg.Add(4)
	go func() { defer wg.Done(); outWS, errWS = exec.CommandContext(ctx, hyprctlPath, "activeworkspace", "-j").Output() }()
	go func() { defer wg.Done(); outWin, errWin = exec.CommandContext(ctx, hyprctlPath, "activewindow", "-j").Output() }()
	go func() { defer wg.Done(); outAll, errAll = exec.CommandContext(ctx, hyprctlPath, "workspaces", "-j").Output() }()
	go func() { defer wg.Done(); outMon, errMon = exec.CommandContext(ctx, hyprctlPath, "monitors", "-j").Output() }()
	wg.Wait()

	if errWS != nil {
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

	if errWin == nil {
		var w hyprWindow
		if json.Unmarshal(outWin, &w) == nil {
			st.ActiveTitle = truncate(w.Title, 42)
			st.ActiveClass = w.Class
		}
	}

	wsByMon := make(map[string][]hyprWorkspace)
	occupied := make(map[int]bool)
	if errAll == nil {
		var list []hyprWorkspace
		if json.Unmarshal(outAll, &list) == nil {
			for _, ws := range list {
				if ws.ID > 0 {
					if ws.Windows > 0 {
						occupied[ws.ID] = true
						st.Workspaces = append(st.Workspaces, ws.ID)
					}
					wsByMon[ws.Monitor] = append(wsByMon[ws.Monitor], ws)
				}
			}
			sort.Ints(st.Workspaces)
		}
	}

	if errMon == nil {
		var mons []hyprMonitor
		if json.Unmarshal(outMon, &mons) == nil {
			for _, m := range mons {
				seen := make(map[int]bool)
				var list []int
				var emptyList []int

				for _, ws := range wsByMon[m.Name] {
					if ws.Windows > 0 && !seen[ws.ID] {
						seen[ws.ID] = true
						list = append(list, ws.ID)
					}
				}
				if m.ActiveWorkspace.ID > 0 && !seen[m.ActiveWorkspace.ID] {
					seen[m.ActiveWorkspace.ID] = true
					list = append(list, m.ActiveWorkspace.ID)
					if !occupied[m.ActiveWorkspace.ID] {
						emptyList = append(emptyList, m.ActiveWorkspace.ID)
					}
				}

				if len(emptyList) == 0 {
					base := 0
					if m.ActiveWorkspace.ID > 0 {
						base = ((m.ActiveWorkspace.ID - 1) / 10) * 10
					}
					for slot := 1; slot <= 10; slot++ {
						id := base + slot
						if !seen[id] && !occupied[id] {
							seen[id] = true
							list = append(list, id)
							emptyList = append(emptyList, id)
							break
						}
					}
				}

				sort.Ints(list)
				sort.Ints(emptyList)
				st.Monitors = append(st.Monitors, MonitorWS{
					Name:            m.Name,
					Focused:         m.Focused,
					ActiveWS:        m.ActiveWorkspace.ID,
					Workspaces:      list,
					EmptyWorkspaces: emptyList,
				})
			}
		}
	}
	return st
}

// FocusGlobalWorkspace focuses a specific workspace ID, targeting a specific monitor when provided.
func FocusGlobalWorkspace(ws int, monitor string) error {
	monitor = strings.TrimSpace(monitor)
	if monitor != "" {
		monLua := fmt.Sprintf(`hl.dsp.focus({ monitor = %q })`, monitor)
		if err := runHyprctlArgs("dispatch", monLua); err != nil {
			_ = runHyprctlArgs("dispatch", "focusmonitor", monitor)
		}
	}
	wsLua := fmt.Sprintf(`hl.dsp.focus({ workspace = "%d" })`, ws)
	if err := runHyprctlArgs("dispatch", wsLua); err == nil {
		return nil
	}
	return runHyprctlArgs("dispatch", "workspace", fmt.Sprintf("%d", ws))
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

var allowedHyprctlSubcommands = map[string]bool{
	"dispatch":        true,
	"keyword":         true,
	"reload":          true,
	"setcursor":       true,
	"switchxkblayout": true,
	"output":          true,
	"notify":          true,
	"eval":            true,
}

func validateHyprctlInput(raw string) error {
	for _, bad := range []string{";", "|", "$(", "`", ">", "<", "&", "\n", "\r"} {
		if strings.Contains(raw, bad) {
			return fmt.Errorf("hyprctl command contains disallowed sequence %q", bad)
		}
	}
	return nil
}

// RunHyprctl runs a hyprctl command, preserving Lua expressions (hl.dsp.*) as a single argument.
func RunHyprctl(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if err := validateHyprctlInput(raw); err != nil {
		return err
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
	if !allowedHyprctlSubcommands[parts[0]] {
		return fmt.Errorf("hyprctl subcommand %q is not in allowlist", parts[0])
	}
	return runHyprctlArgs(parts...)
}

func runHyprctlArgs(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hyprctl", args...)
	cmd.Env = CleanEnv()
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil || strings.HasPrefix(msg, "error:") || msg == "unknown request" {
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
