//go:build windows

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TinoA/claude-desktop-switcher/internal/profile"
)

func TestSeparateWindowFolderSitsOutsideTheStorePackage(t *testing.T) {
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	folder, err := separateWindowFolder("Main-account")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(local, "Claude-Accounts", "Main-account"); folder != want {
		t.Fatalf("folder = %q, want %q", folder, want)
	}
}

func TestFolderHoldingGoesByTheWindowsOwnSignIn(t *testing.T) {
	closed, office, private := t.TempDir(), t.TempDir(), t.TempDir()
	for folder, uuid := range map[string]string{closed: "uuid-private", office: "uuid-office", private: "uuid-private"} {
		if err := os.WriteFile(filepath.Join(folder, "config.json"), []byte(`{"lastKnownAccountUuid":"`+uuid+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	folders := []string{closed, office, private}
	open := map[string]bool{normalizedFolder(office): true, normalizedFolder(private): true}
	account := profile.AccountUUIDHash("uuid-private")
	if folder, ok := folderHolding(folders, open, account); !ok || folder != private {
		t.Fatalf("folder = %q, %v, want the open window signed in to the account", folder, ok)
	}
	if folder, ok := folderHolding(folders, open, profile.AccountUUIDHash("uuid-other")); ok {
		t.Fatalf("folder = %q for an account no open window holds", folder)
	}
	if folder, ok := folderHolding(folders, open, ""); ok {
		t.Fatalf("folder = %q for an unknown account", folder)
	}
}

func TestTheMainWindowsAccountOpensInTheMainWindow(t *testing.T) {
	tests := []struct {
		name                   string
		running, active, holds bool
		want                   separateOpen
	}{
		{"another account, main window open", true, false, false, openSeparately},
		{"another account, main window closed", false, false, false, openSeparately},
		{"the active account, main window open", true, true, false, refuseInMain},
		{"its account, main window open but unverified", true, false, true, refuseInMain},
		{"its account, main window closed", false, false, true, openInMain},
	}
	for _, test := range tests {
		if got := separateOpenChoice(test.running, test.active, test.holds); got != test.want {
			t.Errorf("%s: separateOpenChoice = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestSeparateWindowInUsePrompt(t *testing.T) {
	title, message := separateWindowInUsePrompt("private@accounts.test")
	if title != "private@accounts.test is open in a separate window" {
		t.Fatalf("title = %q", title)
	}
	want := "private@accounts.test is already signed in to a separate Claude window. Opening it in the main window too would let both windows change the same sessions.\n\n" +
		"Bring that window to the front?"
	if message != want {
		t.Fatalf("message = %q\nwant %q", message, want)
	}
}

func TestSeparateWindowPrompt(t *testing.T) {
	title, message := separateWindowPrompt("office2@accounts.test")
	if title != "Open office2@accounts.test in a separate window?" {
		t.Fatalf("title = %q", title)
	}
	want := "A second Claude Desktop window opens for office2@accounts.test, next to the main one.\n\n" +
		"The first time it opens signed out: choose “Sign in with code” and sign in as office2@accounts.test. “Continue with Google” cannot finish in a separate window.\n\n" +
		"Connectors that ask you to sign in (GitHub, Google Drive and others) send their last step to the main window. To finish one in this window, copy the address of the browser page that takes you back to the app, then choose “Finish a connector sign-in” under office2@accounts.test in this menu.\n\n" +
		"It uses about 2 GB of memory while it is open."
	if message != want {
		t.Fatalf("message = %q\nwant %q", message, want)
	}
}

const testConnectorServer = "11111111-2222-4333-8444-555555555555"

func TestConnectorSignInLinkKeepsWhatClaudeReads(t *testing.T) {
	state, ticket := strings.Repeat("s", 24), strings.Repeat("t", 32)
	query := "step=finish&state=" + state + "&ticket=" + ticket
	want := "claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?state=" + state + "&step=finish&ticket=" + ticket
	tests := []struct{ name, text, want string }{
		{"the claude link", "claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?" + query, want},
		{"a browser console line", "Launched external handler for 'claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?" + query + "'.", want},
		{"the browser page address", "https://claude.ai/desktop/connected/mcp-auth-callback/" + testConnectorServer + "?_=1&mcp_auth_source=directory&" + query + "#done", want},
		{"a short error name", "claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?" + query + "&error=access_denied",
			"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?error=access_denied&state=" + state + "&step=finish&ticket=" + ticket},
		{"an unusual error name", "claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?" + query + "&error=Access%20Denied",
			"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?error=non_standard&state=" + state + "&step=finish&ticket=" + ticket},
	}
	for _, test := range tests {
		if got, ok := connectorSignInLink(test.text); !ok || got != test.want {
			t.Errorf("%s: connectorSignInLink = %q, %v; want %q", test.name, got, ok, test.want)
		}
	}
}

func TestConnectorSignInLinkRefusesOtherText(t *testing.T) {
	state, ticket := strings.Repeat("s", 24), strings.Repeat("t", 32)
	for _, text := range []string{
		"",
		"https://claude.ai/new",
		"claude://claude.ai/mcp-auth-callback/sdk?code=" + ticket + "&state=" + state,
		"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?step=start&state=" + state + "&ticket=" + ticket,
		"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?step=finish&state=short&ticket=" + ticket,
		"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?step=finish&state=" + state,
		"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "/../settings?step=finish&state=" + state + "&ticket=" + ticket,
		"claude://claude.ai/mcp-auth-callback/" + testConnectorServer + "?step=finish&state=" + state + "&ticket=" + ticket + "%22%20--inspect",
		"claude://claude.ai.example/mcp-auth-callback/" + testConnectorServer + "?step=finish&state=" + state + "&ticket=" + ticket,
		"https://example.com/desktop/connected/mcp-auth-callback/" + testConnectorServer + "?step=finish&state=" + state + "&ticket=" + ticket,
	} {
		if got, ok := connectorSignInLink(text); ok {
			t.Errorf("connectorSignInLink(%q) = %q; want it refused", text, got)
		}
	}
}

func TestConnectorLinkPrompt(t *testing.T) {
	title, message := connectorLinkPrompt("office2@accounts.test")
	if title != "Copy the connector's link first" {
		t.Fatalf("title = %q", title)
	}
	want := "To finish a connector sign-in that the separate window of office2@accounts.test started:\n\n" +
		"1. Sign in to the service in the browser.\n" +
		"2. On the page that says “Taking you back to the desktop app”, copy the address from the address bar. If the browser asks to open Claude, you can choose Cancel.\n" +
		"3. Choose “Finish a connector sign-in” under office2@accounts.test again.\n\n" +
		"The claude://claude.ai/mcp-auth-callback/ link from the browser console (F12) works too."
	if message != want {
		t.Fatalf("message = %q\nwant %q", message, want)
	}
}
