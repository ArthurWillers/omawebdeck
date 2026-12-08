package system

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ProcessInfo struct {
	PID  int     `json:"pid"`
	Name string  `json:"name"`
	CPU  float64 `json:"cpu"`
	Mem  float64 `json:"mem"`
}

type GPUState struct {
	Available bool    `json:"available"`
	Name      string  `json:"name,omitempty"`
	Sleeping  bool    `json:"sleeping,omitempty"`
	UtilPct   float64 `json:"util_pct"`
	TempC     float64 `json:"temp_c"`
	MemUsedMB int     `json:"mem_used_mb"`
	MemTotMB  int     `json:"mem_total_mb"`
}

type TelemetrySample struct {
	CPU     float64 `json:"cpu"`
	RAM     float64 `json:"ram"`
	Temp    float64 `json:"temp"`
	NetRx   float64 `json:"net_rx"`
	NetTx   float64 `json:"net_tx"`
	Battery int     `json:"battery"`
}

// Telemetry holds rich real-time host metrics for dashboards and sparklines.
type Telemetry struct {
	OS            string        `json:"os"`
	Hostname      string        `json:"hostname"`
	Kernel        string        `json:"kernel"`
	Uptime        string        `json:"uptime"`
	LoadAvg       string        `json:"load_avg"`
	CPUPercent    float64       `json:"cpu_percent"`
	RAMUsedMB     uint64        `json:"ram_used_mb"`
	RAMTotalMB    uint64        `json:"ram_total_mb"`
	RAMPercent    float64       `json:"ram_percent"`
	DiskUsedGB    float64       `json:"disk_used_gb"`
	DiskTotalGB   float64       `json:"disk_total_gb"`
	DiskPercent   float64       `json:"disk_percent"`
	NetRxKBps     float64       `json:"net_rx_kbps"`
	NetTxKBps     float64       `json:"net_tx_kbps"`
	TempC         float64       `json:"temp_c"`
	BatteryPct    int           `json:"battery_pct"` // -1 if N/A
	BatteryStatus string        `json:"battery_status"`
	GPU           GPUState      `json:"gpu"`
	TopProcs      []ProcessInfo `json:"top_procs"`
	Hyprland      HyprlandState `json:"hyprland"`
	Audio         AudioState    `json:"audio"`
	Media             MediaState    `json:"media"`
	PhoneBattery      PhoneBattery      `json:"phone_battery"`
	ScreensaverActive bool              `json:"screensaver_active"`
	History           []TelemetrySample `json:"history,omitempty"`
}

type Collector struct {
	mu       sync.Mutex
	hostname string
	history  []TelemetrySample
	kernel     string
	prevTotal  uint64
	prevIdle   uint64
	hasPrevCPU bool

	prevRxBytes uint64
	prevTxBytes uint64
	prevNetTime time.Time
	hasPrevNet  bool
}

func NewCollector() *Collector {
	host, _ := os.Hostname()
	c := &Collector{
		hostname: host,
		kernel:   readKernel(),
	}
	c.readCPU()
	c.readNetKBps()
	return c
}

func (c *Collector) Collect() Telemetry {
	usedMB, totalMB, ramPct := readMemory()
	diskUsed, diskTot, diskPct := readDisk("/")
	rxKBps, txKBps := c.readNetKBps()
	batPct, batStatus := readBattery()

	var (
		gpu         GPUState
		procs       []ProcessInfo
		hypr        HyprlandState
		audio       AudioState
		media       MediaState
		phone       PhoneBattery
		screensaver bool
		wg          sync.WaitGroup
	)
	wg.Add(7)
	go func() { defer wg.Done(); gpu = readGPU() }()
	go func() { defer wg.Done(); procs = readTopProcs(5) }()
	go func() { defer wg.Done(); hypr = ReadHyprlandState() }()
	go func() { defer wg.Done(); audio = ReadAudioState() }()
	go func() { defer wg.Done(); media = ReadMediaState() }()
	go func() { defer wg.Done(); phone = ReadPhoneBattery() }()
	go func() { defer wg.Done(); screensaver = ReadScreensaverActive() }()
	wg.Wait()

	cpu := c.readCPU()
	temp := readTempC()

	sample := TelemetrySample{
		CPU:     cpu,
		RAM:     ramPct,
		Temp:    temp,
		NetRx:   rxKBps,
		NetTx:   txKBps,
		Battery: batPct,
	}
	c.mu.Lock()
	c.history = append(c.history, sample)
	if len(c.history) > 60 {
		c.history = c.history[len(c.history)-60:]
	}
	histCopy := make([]TelemetrySample, len(c.history))
	copy(histCopy, c.history)
	c.mu.Unlock()

	return Telemetry{
		OS:                runtime.GOOS,
		Hostname:          c.hostname,
		Kernel:            c.kernel,
		Uptime:            readUptime(),
		LoadAvg:           readLoadAvg(),
		CPUPercent:        cpu,
		RAMUsedMB:         usedMB,
		RAMTotalMB:        totalMB,
		RAMPercent:        ramPct,
		DiskUsedGB:        diskUsed,
		DiskTotalGB:       diskTot,
		DiskPercent:       diskPct,
		NetRxKBps:         rxKBps,
		NetTxKBps:         txKBps,
		TempC:             temp,
		BatteryPct:        batPct,
		BatteryStatus:     batStatus,
		GPU:               gpu,
		TopProcs:          procs,
		Hyprland:          hypr,
		Audio:             audio,
		Media:             media,
		PhoneBattery:      phone,
		ScreensaverActive: screensaver,
		History:           histCopy,
	}
}

func (c *Collector) readCPU() float64 {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0
	}
	var total, idle uint64
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		if i == 4 || i == 5 {
			idle += v
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasPrevCPU {
		c.prevTotal = total
		c.prevIdle = idle
		c.hasPrevCPU = true
		return 0
	}
	dTotal := total - c.prevTotal
	dIdle := idle - c.prevIdle
	c.prevTotal = total
	c.prevIdle = idle
	if dTotal == 0 {
		return 0
	}
	pct := (float64(dTotal-dIdle) / float64(dTotal)) * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return float64(int(pct*10)) / 10
}

func (c *Collector) readNetKBps() (rxKBps, txKBps float64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()

	var rx, tx uint64
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		if lineNo <= 2 {
			continue
		}
		parts := strings.SplitN(sc.Text(), ":", 2)
		if len(parts) != 2 {
			continue
		}
		iface := strings.TrimSpace(parts[0])
		if iface == "lo" || strings.HasPrefix(iface, "docker") || strings.HasPrefix(iface, "veth") || strings.HasPrefix(iface, "br-") {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(fields[0], 10, 64)
		t, _ := strconv.ParseUint(fields[8], 10, 64)
		rx += r
		tx += t
	}

	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasPrevNet {
		c.prevRxBytes = rx
		c.prevTxBytes = tx
		c.prevNetTime = now
		c.hasPrevNet = true
		return 0, 0
	}
	dt := now.Sub(c.prevNetTime).Seconds()
	if dt <= 0.1 {
		return 0, 0
	}
	var dRx, dTx uint64
	if rx >= c.prevRxBytes {
		dRx = rx - c.prevRxBytes
	}
	if tx >= c.prevTxBytes {
		dTx = tx - c.prevTxBytes
	}
	c.prevRxBytes = rx
	c.prevTxBytes = tx
	c.prevNetTime = now

	rxKBps = float64(int((float64(dRx)/1024.0/dt)*10)) / 10
	txKBps = float64(int((float64(dTx)/1024.0/dt)*10)) / 10
	return rxKBps, txKBps
}

func readMemory() (usedMB, totalMB uint64, pct float64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, 0
	}
	defer f.Close()

	var totalKB, availKB uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				totalKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		} else if strings.HasPrefix(line, "MemAvailable:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				availKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
		if totalKB > 0 && availKB > 0 {
			break
		}
	}
	if totalKB == 0 {
		return 0, 0, 0
	}
	usedKB := totalKB - availKB
	usedMB = usedKB / 1024
	totalMB = totalKB / 1024
	pct = float64(int((float64(usedKB)/float64(totalKB))*1000)) / 10
	return usedMB, totalMB, pct
}

func readDisk(path string) (usedGB, totalGB, pct float64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil || st.Blocks == 0 {
		return 0, 0, 0
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	avail := float64(st.Bavail) * float64(st.Bsize)
	used := total - avail
	gb := 1024.0 * 1024.0 * 1024.0
	usedGB = float64(int((used/gb)*10)) / 10
	totalGB = float64(int((total/gb)*10)) / 10
	pct = float64(int((used/total)*1000)) / 10
	return usedGB, totalGB, pct
}

func readTempC() float64 {
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	var fallback float64
	for _, z := range zones {
		typeBytes, err := os.ReadFile(filepath.Join(z, "type"))
		if err != nil {
			continue
		}
		tempBytes, err := os.ReadFile(filepath.Join(z, "temp"))
		if err != nil {
			continue
		}
		milliC, err := strconv.ParseFloat(strings.TrimSpace(string(tempBytes)), 64)
		if err != nil || milliC <= 0 {
			continue
		}
		c := float64(int(milliC/100)) / 10
		t := strings.ToLower(strings.TrimSpace(string(typeBytes)))
		if strings.Contains(t, "pkg") || strings.Contains(t, "cpu") || strings.Contains(t, "tctl") {
			return c
		}
		if fallback == 0 {
			fallback = c
		}
	}
	return fallback
}

func readBattery() (int, string) {
	bats, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	if len(bats) == 0 {
		return -1, ""
	}
	capBytes, err := os.ReadFile(filepath.Join(bats[0], "capacity"))
	if err != nil {
		return -1, ""
	}
	pct, err := strconv.Atoi(strings.TrimSpace(string(capBytes)))
	if err != nil {
		return -1, ""
	}
	statusBytes, _ := os.ReadFile(filepath.Join(bats[0], "status"))
	return pct, strings.TrimSpace(string(statusBytes))
}

func readKernel() string {
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readLoadAvg() string {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(b))
	if len(fields) >= 3 {
		return strings.Join(fields[:3], " ")
	}
	return ""
}

func readUptime() string {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return ""
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return ""
	}
	totalMin := int(secs) / 60
	days := totalMin / (60 * 24)
	hours := (totalMin % (60 * 24)) / 60
	mins := totalMin % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	return fmt.Sprintf("%dh %dm", hours, mins)
}

var (
	gpuInitOnce   sync.Once
	nvidiaSmiPath string
	nvidiaPMPaths []string
)

func initGPUProbe() {
	gpuInitOnce.Do(func() {
		nvidiaSmiPath, _ = exec.LookPath("nvidia-smi")
		if nvidiaSmiPath == "" {
			return
		}
		devs, _ := filepath.Glob("/sys/bus/pci/devices/*/vendor")
		for _, vPath := range devs {
			vendor, err := os.ReadFile(vPath)
			if err != nil || strings.TrimSpace(string(vendor)) != "0x10de" {
				continue
			}
			nvidiaPMPaths = append(nvidiaPMPaths, filepath.Join(filepath.Dir(vPath), "power", "runtime_status"))
		}
	})
}

func readGPU() GPUState {
	initGPUProbe()
	if nvidiaSmiPath == "" {
		return GPUState{}
	}
	// Never wake a suspended hybrid laptop dGPU (D3cold) just to poll metrics.
	for _, pmPath := range nvidiaPMPaths {
		st, err := os.ReadFile(pmPath)
		if err == nil && strings.TrimSpace(string(st)) == "suspended" {
			return GPUState{Available: true, Name: "NVIDIA dGPU", Sleeping: true}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, nvidiaSmiPath,
		"--query-gpu=name,utilization.gpu,temperature.gpu,memory.used,memory.total",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return GPUState{}
	}
	line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	parts := strings.Split(line, ",")
	if len(parts) < 5 {
		return GPUState{}
	}
	util, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	temp, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	memU, _ := strconv.Atoi(strings.TrimSpace(parts[3]))
	memT, _ := strconv.Atoi(strings.TrimSpace(parts[4]))
	return GPUState{
		Available: true,
		Name:      strings.TrimSpace(parts[0]),
		UtilPct:   util,
		TempC:     temp,
		MemUsedMB: memU,
		MemTotMB:  memT,
	}
}

func readTopProcs(limit int) []ProcessInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-eo", "pid,comm,%cpu,%mem", "--sort=-%cpu", "--no-headers").Output()
	if err != nil {
		return nil
	}
	var list []ProcessInfo
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() && len(list) < limit {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		pid, _ := strconv.Atoi(fields[0])
		cpu, _ := strconv.ParseFloat(fields[2], 64)
		mem, _ := strconv.ParseFloat(fields[3], 64)
		list = append(list, ProcessInfo{
			PID:  pid,
			Name: fields[1],
			CPU:  cpu,
			Mem:  mem,
		})
	}
	return list
}
