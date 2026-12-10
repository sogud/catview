package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestEmptySessionAllowsHistoryFallback(t *testing.T) {
	folder := t.TempDir()
	for _, data := range []string{"null", "[]", "[{}]", "not-json", `[{"root":"relative"}]`} {
		if windows := availableReaderSession([]byte(data)); len(windows) != 0 {
			t.Fatalf("empty session %q suppressed history fallback: %#v", data, windows)
		}
	}
	removed := filepath.Join(folder, "missing")
	data, err := json.Marshal([]savedReaderWindow{{Root: removed}})
	if err != nil {
		t.Fatal(err)
	}
	if windows := availableReaderSession(data); len(windows) != 0 {
		t.Fatal("an unavailable workspace suppressed history fallback")
	}
	if got := mostRecentAvailableFolder([]openedItem{{Path: removed, Folder: true}, {Path: folder, Folder: true}}); got != folder {
		t.Fatalf("recent folder = %q, want %q", got, folder)
	}
}

func TestSessionKeepsValidFoldersAndTabs(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tab := filepath.Join(dir, "reader.md")
	if err := os.WriteFile(tab, []byte("# Synthetic reader"), 0600); err != nil {
		t.Fatal(err)
	}
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	input := []savedReaderWindow{
		{Root: dir, Tabs: []savedReaderTab{{Path: tab, Scope: dir}, {Path: tab, Scope: other}}, Active: tab},
		{Root: other},
		{Root: filepath.Join(dir, "missing"), Tabs: []savedReaderTab{{Path: tab, Scope: dir}}},
	}
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	got := availableReaderSession(data)
	if len(got) != 3 || got[0].Root != dir || got[0].Active != tab || len(got[0].Tabs) != 1 ||
		got[1].Root != other || got[2].Root != "" || len(got[2].Tabs) != 1 {
		t.Fatalf("unexpected session: %#v", got)
	}
}

func TestQuitWithoutWindowsKeepsLastSession(t *testing.T) {
	data := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, data)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	session := filepath.Join(data, "session.json")
	const saved = `[{"root":"/fixture/workspace","tabs":[]}]`
	if err := os.WriteFile(session, []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveReaderSession(); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(session); err != nil || string(after) != saved {
		t.Fatalf("session overwritten on quit without windows: %q (%v)", after, err)
	}
}
