package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

type savedReaderWindow struct {
	Root           string           `json:"root"`
	Tabs           []savedReaderTab `json:"tabs"`
	Active         string           `json:"active,omitempty"`
	SidebarVisible bool             `json:"sidebar_visible"`
	SidebarWidth   float32          `json:"sidebar_width"`
}
type savedReaderTab struct {
	Path  string `json:"path"`
	Scope string `json:"scope"`
}

// Keep intermediate restore and native quit window teardown out of the snapshot.
var readerSessionReady, readerSessionQuitting bool

func checkpointReaderSession() {
	if !readerSessionReady || readerSessionQuitting {
		return
	}
	if err := saveReaderSession(); err != nil {
		log.Printf("Cannot save window session: %v", err)
	}
}

func sessionPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// Save paths before quit closes any windows. Unsaved text is handled by the
// existing save/discard/cancel prompts; never write document contents here.
func saveReaderSession() error {
	windows := make([]savedReaderWindow, 0, len(readerWindows))
	for _, a := range readerWindows {
		if a.win.IsDestroyed() {
			continue
		}
		w := savedReaderWindow{Root: a.root, SidebarVisible: a.sidebarVisible, SidebarWidth: a.sidebarWidth}
		if a.doc != nil {
			w.Active = a.doc.path
		}
		for _, d := range a.tabs {
			w.Tabs = append(w.Tabs, savedReaderTab{Path: d.path, Scope: d.scopeRoot})
		}
		windows = append(windows, w)
	}
	// The last window may already be closed when the app is asked to quit.
	// A welcome window also must not erase a previously saved workspace.
	if !hasReaderWorkspace(windows) {
		return nil
	}
	data, err := json.Marshal(windows)
	if err != nil {
		return err
	}
	path, err := sessionPath()
	if err != nil {
		return err
	}
	return writePreferences(path, data)
}

func hasReaderWorkspace(windows []savedReaderWindow) bool {
	for _, w := range windows {
		if w.Root != "" || len(w.Tabs) != 0 {
			return true
		}
	}
	return false
}

func availableReaderSession(data []byte) []savedReaderWindow {
	var windows []savedReaderWindow
	if json.Unmarshal(data, &windows) != nil {
		return nil
	}
	for i := range windows {
		w := &windows[i]
		if info, err := os.Stat(w.Root); !filepath.IsAbs(w.Root) || err != nil || !(info.IsDir() || info.Mode().IsRegular()) {
			w.Root = ""
		}
		tabs := w.Tabs[:0]
		for _, tab := range w.Tabs {
			if !filepath.IsAbs(tab.Path) || !filepath.IsAbs(tab.Scope) || !pathInScope(tab.Scope, tab.Path) {
				continue
			}
			if info, err := os.Lstat(tab.Path); err == nil && info.Mode().IsRegular() {
				tabs = append(tabs, tab)
			}
		}
		w.Tabs = tabs
	}
	if !hasReaderWorkspace(windows) {
		return nil
	}
	return windows
}

func mostRecentAvailableFolder(history []openedItem) string {
	for _, item := range history {
		if item.Folder {
			if info, err := os.Stat(item.Path); err == nil && info.IsDir() {
				return item.Path
			}
		}
	}
	return ""
}

func restoreReaderSession() bool {
	path, err := sessionPath()
	if err != nil {
		return false
	}
	data, err := readPreviewBytesNoHistory(path)
	if err != nil {
		return false
	}
	windows := availableReaderSession(data)
	if len(windows) == 0 {
		return false
	}
	for _, w := range windows {
		a := newReaderWindow(w.Root, false)
		// A file root opens its own tab; retain it only if it was in the session.
		for _, d := range append([]*document(nil), a.tabs...) {
			keep := false
			for _, tab := range w.Tabs {
				if tab.Path == d.path {
					keep = true
					break
				}
			}
			if !keep {
				a.removeTab(d)
			}
		}
		a.sidebarVisible = w.SidebarVisible
		if w.SidebarWidth >= 140 && w.SidebarWidth <= 600 {
			a.sidebarWidth = w.SidebarWidth
		}
		for _, tab := range w.Tabs {
			a.openDocumentAt(tab.Path, tab.Scope, "")
		}
		for _, d := range a.tabs {
			if d.path == w.Active {
				a.activateDocument(d)
				break
			}
		}
		a.redraw()
	}
	return true
}
