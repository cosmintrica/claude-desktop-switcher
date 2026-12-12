//go:build windows

package cmd

import (
	"errors"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Claude Desktop's admin setting "Block auto-updates" also stops the updates
// that restart Claude and close every Claude window, separate ones included.
// It lives under HKLM, so changing it runs reg.exe through Windows'
// administrator prompt.
var (
	claudePolicyRoot = registry.LOCAL_MACHINE
	claudePolicyKey  = `SOFTWARE\Policies\Claude`
)

const (
	claudeUpdatesValue = "disableAutoUpdates"
	claudeUpdatesWait  = 10 * time.Second
)

func claudeUpdatesBlocked() bool {
	key, err := registry.OpenKey(claudePolicyRoot, claudePolicyKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(claudeUpdatesValue)
	return err == nil && value != 0
}

func claudeUpdatesArgs(block bool) string {
	if block {
		return `add "HKLM\` + claudePolicyKey + `" /v ` + claudeUpdatesValue + ` /t REG_DWORD /d 1 /f /reg:64`
	}
	return `delete "HKLM\` + claudePolicyKey + `" /v ` + claudeUpdatesValue + ` /f /reg:64`
}

// setClaudeUpdatesBlocked returns windows.ERROR_CANCELLED when the
// administrator prompt is declined.
func setClaudeUpdatesBlocked(block bool) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(filepath.Join(system, "reg.exe"))
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(claudeUpdatesArgs(block))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, args, nil, windows.SW_HIDE); err != nil {
		return err
	}
	deadline := time.Now().Add(claudeUpdatesWait)
	for claudeUpdatesBlocked() != block {
		if time.Now().After(deadline) {
			return errors.New("the setting did not change")
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

func (s *trayState) handleClaudeUpdates() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.updatesItem.ClickedCh:
			block := !claudeUpdatesBlocked()
			err := setClaudeUpdatesBlocked(block)
			switch {
			case errors.Is(err, windows.ERROR_CANCELLED):
				s.setStatus("Claude updates were not changed")
			case err != nil:
				s.setStatus("Could not change Claude updates: " + err.Error())
				trayWarning("Could not change Claude updates", err.Error())
			case block:
				s.setStatus("Claude updates turned off")
			default:
				s.setStatus("Claude updates turned on")
			}
		case <-ticker.C:
		}
		// An administrator can change it elsewhere while the tray runs.
		if on := !claudeUpdatesBlocked(); on != s.updatesItem.Checked() {
			if on {
				s.updatesItem.Check()
			} else {
				s.updatesItem.Uncheck()
			}
		}
	}
}
