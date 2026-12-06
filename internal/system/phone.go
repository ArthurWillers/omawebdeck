package system

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type PhoneBattery struct {
	Available bool   `json:"available"`
	Percent   int    `json:"percent"`
	Charging  bool   `json:"charging"`
	Source    string `json:"source,omitempty"` // "usb", "shortcut", "browser"
}

var (
	phoneMu       sync.Mutex
	phoneOverride PhoneBattery
	phoneOverTime time.Time
	phoneUSB      PhoneBattery
	phoneUSBTime  time.Time
)

func SetPhoneBattery(pct int, charging bool, source string) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	phoneMu.Lock()
	phoneOverride = PhoneBattery{
		Available: true,
		Percent:   pct,
		Charging:  charging,
		Source:    source,
	}
	phoneOverTime = time.Now()
	phoneMu.Unlock()
}

// ReadPhoneBattery checks USB-connected iPhone via `ideviceinfo` (cached 10s),
// falling back to any recent browser/Shortcuts report.
func ReadPhoneBattery() PhoneBattery {
	phoneMu.Lock()
	if time.Since(phoneUSBTime) < 10*time.Second && phoneUSB.Available {
		st := phoneUSB
		phoneMu.Unlock()
		return st
	}
	over := phoneOverride
	overValid := over.Available && time.Since(phoneOverTime) < 10*time.Minute
	phoneMu.Unlock()

	if usb, ok := readIPhoneUSBBattery(); ok {
		phoneMu.Lock()
		phoneUSB = usb
		phoneUSBTime = time.Now()
		phoneMu.Unlock()
		return usb
	}

	if overValid {
		return over
	}
	return PhoneBattery{}
}

func readIPhoneUSBBattery() (PhoneBattery, bool) {
	if _, err := exec.LookPath("ideviceinfo"); err != nil {
		return PhoneBattery{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ideviceinfo", "-q", "com.apple.mobile.battery").Output()
	if err != nil {
		return PhoneBattery{}, false
	}
	var pct = -1
	var charging bool
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		switch k {
		case "BatteryCurrentCapacity":
			if n, err := strconv.Atoi(v); err == nil {
				pct = n
			}
		case "BatteryIsCharging":
			charging = strings.EqualFold(v, "true")
		}
	}
	if pct < 0 {
		return PhoneBattery{}, false
	}
	return PhoneBattery{
		Available: true,
		Percent:   pct,
		Charging:  charging,
		Source:    "usb",
	}, true
}
