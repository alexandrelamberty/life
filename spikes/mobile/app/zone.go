package main

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// zoneReport is the M6 phase A time-zone check: Go on Android keeps
// time.Local at UTC, so the app must read the device zone itself.
func zoneReport() string {
	out, err := exec.Command("/system/bin/getprop", "persist.sys.timezone").Output()
	name := strings.TrimSpace(string(out))
	if err != nil {
		return fmt.Sprintf("zone: time.Local=%s, getprop failed: %v", time.Local, err)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return fmt.Sprintf("zone: time.Local=%s, getprop %q, LoadLocation failed: %v", time.Local, name, err)
	}
	return fmt.Sprintf("zone: time.Local=%s, getprop %q, now there %s", time.Local, name,
		time.Now().In(loc).Format("15:04 MST"))
}
