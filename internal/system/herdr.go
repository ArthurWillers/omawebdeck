package system

import (
	"context"
	"encoding/json"
	"os/exec"
	"sync"
	"time"
)

type HerdrAgent struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type HerdrTodo struct {
	Text     string `json:"text"`
	Priority string `json:"priority,omitempty"`
}

type HerdrState struct {
	Available bool         `json:"available"`
	Project   string       `json:"project,omitempty"`
	Agents    []HerdrAgent `json:"agents,omitempty"`
	Todos     []HerdrTodo  `json:"todos,omitempty"`
}

var (
	herdrMu       sync.Mutex
	herdrCached   HerdrState
	herdrLastPoll time.Time
)

// ReadHerdrState caches `jh --agent context` for 5s so telemetry stays fast.
func ReadHerdrState() HerdrState {
	herdrMu.Lock()
	if time.Since(herdrLastPoll) < 5*time.Second {
		st := herdrCached
		herdrMu.Unlock()
		return st
	}
	herdrLastPoll = time.Now()
	herdrMu.Unlock()

	if _, err := exec.LookPath("jh"); err != nil {
		return HerdrState{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "jh", "--agent", "context").Output()
	if err != nil {
		return HerdrState{}
	}

	var parsed struct {
		OK   bool `json:"ok"`
		Data struct {
			Project struct {
				Name string `json:"name"`
			} `json:"project"`
			Agents []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"agents"`
			Todos struct {
				Local []struct {
					Text     string `json:"text"`
					Done     bool   `json:"done"`
					Priority string `json:"priority"`
				} `json:"local"`
				Global []struct {
					Text     string `json:"text"`
					Done     bool   `json:"done"`
					Priority string `json:"priority"`
				} `json:"global"`
			} `json:"todos"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || !parsed.OK {
		return HerdrState{}
	}

	st := HerdrState{
		Available: true,
		Project:   parsed.Data.Project.Name,
	}
	for _, a := range parsed.Data.Agents {
		if len(st.Agents) >= 6 {
			break
		}
		st.Agents = append(st.Agents, HerdrAgent{Name: a.Name, Status: a.Status})
	}
	for _, t := range parsed.Data.Todos.Local {
		if t.Done || len(st.Todos) >= 5 {
			continue
		}
		st.Todos = append(st.Todos, HerdrTodo{Text: truncate(t.Text, 38), Priority: t.Priority})
	}
	for _, t := range parsed.Data.Todos.Global {
		if t.Done || len(st.Todos) >= 5 {
			break
		}
		st.Todos = append(st.Todos, HerdrTodo{Text: truncate(t.Text, 38), Priority: t.Priority})
	}

	herdrMu.Lock()
	herdrCached = st
	herdrMu.Unlock()
	return st
}
