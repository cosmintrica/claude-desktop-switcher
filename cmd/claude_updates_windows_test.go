//go:build windows

package cmd

import (
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestClaudeUpdatesArgsSetThePolicyValue(t *testing.T) {
	if got, want := claudeUpdatesArgs(true), `add "HKLM\SOFTWARE\Policies\Claude" /v disableAutoUpdates /t REG_DWORD /d 1 /f /reg:64`; got != want {
		t.Fatalf("block args = %q, want %q", got, want)
	}
	if got, want := claudeUpdatesArgs(false), `delete "HKLM\SOFTWARE\Policies\Claude" /v disableAutoUpdates /f /reg:64`; got != want {
		t.Fatalf("allow args = %q, want %q", got, want)
	}
}

func TestClaudeUpdatesBlockedReadsThePolicyValue(t *testing.T) {
	const parent = `Software\ClaudeDesktopSwitcherTest`
	base := parent + `\` + strconv.FormatInt(time.Now().UnixNano(), 36)
	oldRoot, oldKey := claudePolicyRoot, claudePolicyKey
	claudePolicyRoot, claudePolicyKey = registry.CURRENT_USER, base
	t.Cleanup(func() {
		claudePolicyRoot, claudePolicyKey = oldRoot, oldKey
		_ = registry.DeleteKey(registry.CURRENT_USER, base)
		_ = registry.DeleteKey(registry.CURRENT_USER, parent)
	})

	if claudeUpdatesBlocked() {
		t.Fatal("updates blocked without a policy key")
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, base, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	for _, test := range []struct {
		value uint32
		want  bool
	}{{1, true}, {0, false}} {
		if err := key.SetDWordValue(claudeUpdatesValue, test.value); err != nil {
			t.Fatal(err)
		}
		if got := claudeUpdatesBlocked(); got != test.want {
			t.Fatalf("value %d: blocked = %v, want %v", test.value, got, test.want)
		}
	}
	if err := key.DeleteValue(claudeUpdatesValue); err != nil {
		t.Fatal(err)
	}
	if claudeUpdatesBlocked() {
		t.Fatal("updates blocked after the value was removed")
	}
}
