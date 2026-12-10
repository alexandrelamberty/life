//go:build linux && !android

package main

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

// handOff sends this launch's arguments to the running app and reports
// whether it did, so that the process can exit at once: a hotkey's
// `life-desktop --palette` then does not open the database or start Wails
// first. It speaks Wails' single-instance protocol on Linux (the D-Bus
// name <uniqueID>.SingleInstance, method SendMessage with the JSON of
// SecondInstanceData, unencrypted). On any failure it returns false and
// Wails' own check runs as before.
func handOff(args []string) bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	name := uniqueID + ".SingleInstance"
	var owned bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned); err != nil || !owned {
		return false
	}
	wd, _ := os.Getwd()
	msg, err := json.Marshal(struct {
		Args       []string `json:"args"`
		WorkingDir string   `json:"workingDir"`
	}{args, wd})
	if err != nil {
		return false
	}
	flat := strings.ReplaceAll(uniqueID, "-", "_")
	path := dbus.ObjectPath("/" + strings.ReplaceAll(flat, ".", "/") + "/SingleInstance")
	return conn.Object(name, path).Call(flat+".SingleInstance.SendMessage", 0, string(msg)).Err == nil
}
