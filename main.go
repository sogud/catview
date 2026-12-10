// CatView is a local-first file reader built with MyGo's native UI.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	translatekit "github.com/sogud/translate-kit"
)

type application struct {
	translator        *translatekit.Client
	translationConfig translationSettings
	translationNotice string
	language          string
	resolvedLanguage  string
	win               *mygo.Window
	settings          *mygo.Window
	historyWindow     *mygo.Window
	menu              *mygo.Menu
	shownStatus       string
	closePrompt       bool
	closeBatch        bool
	updates           *updateController
	fileOperation     bool
	filePrompt        *mygo.Window
	settingsTab       int

	settingsTabSelection *ui.Signal[int]

	colorTheme        string
	preferencesError  string
	root              string
	rootIsFile        bool
	selected          string
	doc               *document
	tabs              []*document
	activeTab         int
	tabRevealDocument *document
	folders           map[string][]fileEntry
	folderErrors      map[string]string
	folderLoading     map[string]bool
	knownFolders      map[string]bool
	expanded          *ui.Set[string]
	treeSelection     *ui.Signal[string]
	uiRevision        *ui.Signal[uint64]
	loadSerial        uint64
	loadEpoch         uint64
	fileRefreshCancel context.CancelFunc
	fileRefreshBusy   bool
	treeVersion       uint64
	sidebarVisible    bool
	sidebarWidth      float32
	themeMode         int // 0 system, 1 light, 2 dark
	accentIndex       int
	fileIconStyle     int // 0 system, 1 Material
	systemIcons       map[string]ui.ImageSource
	fontSize          float32
	readingFont       string
	codeFont          string
	markdownCodeMode  int
	lineHeight        float32
	readingWidth      int
	recentFolders     []string
	status            string
	pdf               *mygo.WebView
	htmlView          *mygo.WebView
	epubView          *mygo.WebView
	epubCancel        func()
	native            *nativePreview
}

func newApplication() *application {
	return &application{
		updates:        &updateController{},
		folders:        make(map[string][]fileEntry),
		folderErrors:   make(map[string]string),
		folderLoading:  make(map[string]bool),
		knownFolders:   make(map[string]bool),
		expanded:       ui.NewSet[string](),
		treeSelection:  ui.NewSignal(""),
		uiRevision:     ui.NewSignal(uint64(0)),
		sidebarVisible: true,
		sidebarWidth:   248,
		colorTheme:     colorThemes[0].id,
		accentIndex:    colorThemes[0].accent,
		fontSize:       defaultReadingFontSize,
		lineHeight:     1.75,
		status:         "本地阅读 · 默认只读",
	}
}

// Accent choices tint selections without coloring the reading surface.
type accentPalette struct {
	name           string
	swatch         string
	lightSelection string
	darkSelection  string
	lightLink      string
	darkLink       string
}

var accentPalettes = [...]accentPalette{
	{"Graphite", "#98989D", "#6C6C70", "#6C6C70", "#59595E", "#C7C7CC"},
	{"Blue", "#007AFF", "#007AFF", "#0A84FF", "#0066CC", "#64B5FF"},
	{"Green", "#34C759", "#248A3D", "#248A3D", "#248A3D", "#6DDE86"},
	{"Purple", "#AF52DE", "#8944AB", "#8944AB", "#8944AB", "#D3A0F2"},
	{"Amber", "#FFCC00", "#FFCC00", "#FFD60A", "#806000", "#FFD60A"},
	{"Teal", "#30B0C7", "#087E8B", "#087E8B", "#087E8B", "#6AD5E8"},
	{"Rose", "#FF2D55", "#D91D46", "#D91D46", "#C8173D", "#FF8FA5"},
	{"Orange", "#FF9500", "#FF9500", "#FF9F0A", "#995000", "#FFB85C"},
}

func (a *application) palette() accentPalette {
	index := max(0, min(a.accentIndex, len(accentPalettes)-1))
	return accentPalettes[index]
}

func (a *application) linkColor(dark bool) s.Color {
	p := a.palette()
	if dark {
		return s.Hex(p.darkLink)
	}
	return s.Hex(p.lightLink)
}

func (a *application) theme() *ui.Theme {
	dark := ui.Untrack(ui.Current().Theme).Dark
	if a.themeMode != 0 {
		dark = a.themeMode == 2
	}
	return a.readerTheme(dark)
}

func (a *application) readerTheme(dark bool) *ui.Theme {
	t := *ui.LightTheme()
	if dark {
		t = *ui.DarkTheme()
	}
	p := a.palette()
	var selection s.Color
	if t.Dark {
		selection = s.Hex(p.darkSelection)
	} else {
		selection = s.Hex(p.lightSelection)
	}
	colors := a.colors(t.Dark)
	t.Background = s.Hex(colors.paper)
	t.Surface = s.Hex(colors.surface)
	t.Text = s.Hex(colors.ink)
	t.TextMuted = s.Hex(colors.muted)
	t.Border = s.Hex(colors.border)
	t.SurfaceHover = t.Surface.Mix(t.Text, 0.06)
	t.SurfacePressed = t.Surface.Mix(t.Text, 0.11)
	t.Accent = selection
	t.AccentHover = selection.Mix(t.Text, 0.09)
	t.AccentPressed = selection.Mix(t.Text, 0.17)
	t.AccentText = s.Hex("#FFFFFF")
	if a.accentIndex == 4 || a.accentIndex == 7 {
		t.AccentText = s.Hex("#1D1D1F")
	}
	t.Selection = a.linkColor(t.Dark).Alpha(0.25)
	t.Focus = a.linkColor(t.Dark).Alpha(0.50)
	t.Spacing = 3.5
	return &t
}

var (
	sidebarGlyph = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/></svg>`))
	openGlyph    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10H3z"/><path d="M3 19l3-8h15"/></svg>`))
)

// Run an asynchronous result on the app thread and notify retained views
// after the whole mutation, including error and early-return paths.
func (a *application) updateUI(win *mygo.Window, change func()) {
	win.Update(func() { defer a.redraw(); change() })
}

func (a *application) redraw() {
	a.uiRevision.Set(a.uiRevision.Peek() + 1)
	a.syncMenu()
}

func (a *application) view() {
	c := ui.Current()
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	root.OnFileDrop(func(paths []string) {
		if len(paths) == 0 {
			return
		}
		if info, err := os.Stat(paths[0]); err == nil {
			a.setRoot(paths[0], info.IsDir())
		} else {
			a.status = "无法打开：" + err.Error()
			a.redraw()
		}
	})
	ui.Effect(func() {
		a.uiRevision.Get()
		c.SetThemes(a.readerTheme(false), a.readerTheme(true))
		if a.shownStatus != a.status {
			a.shownStatus = a.status
			if strings.HasPrefix(a.status, "Cannot") || strings.HasPrefix(a.status, "Could not") || strings.HasPrefix(a.status, "無法") || strings.HasPrefix(a.status, "儲存失敗") || strings.HasPrefix(a.status, "无法") || strings.HasPrefix(a.status, "拒绝") ||
				strings.HasPrefix(a.status, "打开失败") || strings.HasPrefix(a.status, "保存失败") || strings.Contains(a.status, "未保存") {
				c.Toast(a.status)
			}
		}
		a.updateNotice(c)
	})
	root.Style(s.Background(func() s.Color {
		a.uiRevision.Get()
		if a.colorTheme == "macos" && c.Vibrancy().Get() {
			return s.Transparent
		}
		return s.Palette.Background
	}))
	visible := ui.NewMemo(func() bool { a.uiRevision.Get(); return a.sidebarVisible })
	width := ui.NewSignal(a.sidebarWidth)
	root.Children(func() {
		ui.DynamicOn(visible.Get, func(show bool) {
			if show {
				pane := ui.Split(width, a.sidebar, a.documentPane).Gap(6)
				pane.Style(s.Grow(1)).OnChange(func() { a.sidebarWidth = width.Peek(); a.storePreferences() })
			} else {
				a.documentPane()
			}
		})
	})
}

const maxRecentFolders = 8

func (a *application) rememberFolder(path string) {
	a.rememberOpened(path, true)
}

func (a *application) restoreSelectedFileRow() { a.treeSelection.Set(a.selected) }

func (a *application) toggleSidebar() {
	a.sidebarVisible = !a.sidebarVisible
	a.storePreferences()

	a.redraw()
}

func (a *application) toolbar() {
	c := ui.Current()
	background := func() s.Color {
		a.uiRevision.Get()
		if a.sidebarVisible && a.colorTheme == "macos" {
			return s.Transparent
		}
		return windowChromeTheme(c.Theme().Dark).Background
	}

	ui.Row().Style(s.Height(func() float32 { return max(float32(32), c.TitleBar().Get().Height) }), s.Dynamic(func() s.Attr { return s.Padding(0, 12, 0, c.TitleBar().Get().Left+8) }), s.Align(s.Center), s.Background(background)).DragWindow().Children(func() {
		ui.Toolbar(func() {
			ui.Button("").Style(s.Width(28), s.Height(28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center)).Label(a.tr("Show sidebar")).Tooltip(a.tr("Toggle sidebar ⌘B")).Children(func() {
				ui.Icon(sidebarGlyph).Style(s.FontSize(18))
			}).OnClick(func() {
				a.toggleSidebar()
			})
			ui.Button("").Style(s.Width(28), s.Height(28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center)).Label(a.tr("Open folder…")).Tooltip(a.tr("Open folder ⇧⌘O")).Children(func() {
				ui.Icon(openGlyph).Style(s.FontSize(18))
			}).OnClick(func() {
				a.choose(true)
			})
			ui.Spacer()
		}).Style(s.Width(s.Fill))
	})
}

// The native Outline keeps the familiar disclosure arrows and keyboard
// navigation while allowing icons before file names in the same sidebar.
func (a *application) sidebar() {
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(func() s.Color {
		a.uiRevision.Get()
		if a.colorTheme == "macos" && c.Vibrancy().Get() {
			return s.Transparent
		}
		return s.Palette.Surface
	})).Children(func() {
		a.toolbar()
		roots := ui.NewMemo(func() string { a.uiRevision.Get(); return a.root })
		tree := ui.Tree(func() []string {
			if root := roots.Get(); root != "" {
				return []string{root}
			}
			return nil
		},
			func(path string) string { return path }, a.outlineChildren, func(path string, r ui.TreeRow) {
				row := ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(7)).KeepFocus()
				row.Children(func() {
					ui.Dynamic(func() {
						a.uiRevision.Get()
						if icon := a.treeIcon(path, a.knownFolders[path], r.Expanded()); icon != nil {
							ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Contain).Style(s.Width(17), s.Height(17), s.NoShrink(true))
						}
					})
					ui.Text(filepath.Base(path)).Style(s.SingleLine(true), s.Grow(1)).Tooltip(path)
				})
				row.ContextMenu(func(m *ui.Menu) { a.fileContextMenu(m, path) })
				if a.knownFolders[path] {
					row.OnClick(r.Toggle)
				}
			}).Expanded(a.expanded).Select(a.treeSelection).RowLabel(filepath.Base).
			OnActivate(func(path string) {
				if a.knownFolders[path] {
					a.toggleFolder(path)
				} else {
					a.openDocument(path)
				}
			}).
			Style(s.Grow(1), s.Padding(7, 6))
		tree.Element.ContextMenu(func(m *ui.Menu) { a.folderContextMenu(m, a.scopeRoot()) }).OnChange(func() {
			path := a.treeSelection.Peek()
			if path != "" && !a.knownFolders[path] {
				a.openDocument(path)
			}
		})
	})
}

func (a *application) toggleFolder(path string) {
	if a.expanded.Has(path) {
		a.expanded.Set(path, false)
	} else {
		a.expanded.Add(path)
	}
}

// Return a non-nil slice for a directory, even when it is collapsed,
// so Outline shows the disclosure arrow without loading every subfolder.
func (a *application) outlineChildren(path string) []string {
	a.uiRevision.Get()
	if !a.knownFolders[path] {
		return nil
	}
	rows, loaded := a.folders[path]
	if !loaded {
		if a.expanded.Has(path) && !a.folderLoading[path] {
			if _, failed := a.folderErrors[path]; !failed {
				a.loadDirectory(path)
			}
		}
		return []string{}
	}
	children := make([]string, 0, len(rows))
	for _, entry := range rows {
		if entry.name == "" {
			continue
		}
		children = append(children, filepath.Join(path, entry.name))
	}
	return children
}

func (a *application) reader() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().Key(a.selected).Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(s.Palette.Background)).Children(func() {
		d := a.doc
		if d == nil {
			a.welcomeView()
			return
		}
		if a.previewMessage(d) {
			return
		}
		if d.systemPreview {
			a.nativePreviewView()
			return
		}
		if a.translationReader(d) {
			return
		}

		switch d.kind {
		case kindMarkdown:
			if d.editing {
				a.codeView(d)
			} else if d.htmlRich {
				if a.htmlView != nil {
					ui.WebView(a.htmlView).Style(s.Grow(1))
				}
			} else {
				codeTheme := a.markdownCodeTheme(t)
				d.md.Theme = &markdown.Theme{
					Font: a.readingFont, CodeFont: a.codeFont, FontSize: a.fontSize, LineHeight: a.lineHeight,
					Link: a.linkColor(t.Dark), BlockSpacing: 1.1,
					CodeSize: 1, CodeBlockBackground: codeTheme.Background,
					CodeBlockBorder: codeTheme.Border, CodeColors: a.nativeMarkdownCodeColors(),
				}
				ui.ScrollView().Style(s.Grow(1), s.Padding(30, 38)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(a.preferredTextWidth()), s.AlignSelf(s.Center)).Children(func() {
						markdown.View(d.source, &d.md)
					})
				})
			}
		case kindText:
			a.codeView(d)
		case kindHTML:
			if d.editing {
				a.codeView(d)
			} else if a.htmlView != nil {
				ui.WebView(a.htmlView).Style(s.Grow(1))
			}
		case kindOffice:
			if a.htmlView != nil {
				ui.WebView(a.htmlView).Style(s.Grow(1))
			}
		case kindDocument:
			if d.showSource && d.code != nil {
				a.codeView(d)
			} else if a.htmlView != nil {
				ui.WebView(a.htmlView).Style(s.Grow(1))
			}
		case kindSVG:
			if a.htmlView != nil {
				ui.WebView(a.htmlView).Style(s.Grow(1))
			}
		case kindTable, kindArchive:
			a.tableView(d)
		case kindMedia, kindSystem:
			a.nativePreviewView()
		case kindImage:
			if d.imageAnimated && a.htmlView != nil {
				ui.WebView(a.htmlView).Style(s.Grow(1))
			} else {
				a.imageView(d)
			}
		case kindPDF:
			if a.pdf != nil {
				ui.WebView(a.pdf).Style(s.Grow(1))
			} else {
				a.infoView(a.tr("Opening PDF…"), a.tr("Using the system PDF viewer."))
			}
		case kindEPUB:
			if a.epubView != nil {
				ui.WebView(a.epubView).Style(s.Grow(1))
			} else {
				a.infoView(a.tr("EPUB preview unavailable"), a.tr("Try another EPUB file."))
			}
		default:
			a.infoView(a.tr("Preview unavailable"), a.tr("Open with another app in Finder."))
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Button(a.tr("Show in Finder")).OnClick(func() {
					mygo.Shell.ShowItemInFolder(d.path)
				})
			})
		}
	})
}

func (a *application) codeView(d *document) {
	if d.code == nil {
		return
	}
	state := d.visibleCode()
	state.ReadOnly = !d.editing || a.fileOperation
	state.Font.Size = a.fontSize
	state.Font.Family = a.codeFont
	if state.Font.Family == "" {
		state.Font.Family = "monospace"
	}
	state.LineHeight = a.lineHeight
	view := editor.View(state).Style(s.Grow(1), s.Width(s.Fill))
	if d.focusEditor && d.editing {
		view.AutoFocus()
		d.focusEditor = false
	}
}

func (a *application) infoView(heading, detail string) {
	ui.Column().Style(s.Padding(24), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(heading).Style(s.FontSize(19), s.FontWeight(s.Bold))
		ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted))
	})
}

func (a *application) choose(directory bool) {
	if a.fileOperation {
		return
	}
	win := a.win
	go func() {
		title := a.tr("Choose a file")
		if directory {
			title = a.tr("Choose a folder")
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Directory: directory})
		if err != nil {
			a.updateUI(win, func() { a.status = "无法打开选择器：" + err.Error() })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.updateUI(win, func() { a.setRoot(paths[0], directory) })
	}()
}

func (a *application) toggleEditing() {
	if a.fileOperation {
		return
	}
	d := a.doc
	if !d.canToggleEditing() {
		return
	}
	if d.editing {
		a.cancelEditing()
	} else {
		clearTranslation(d)
		d.editing = true
		d.focusEditor = true
	}

	a.redraw()
}

func (a *application) refreshTree() {
	a.treeSelection.Set("")
	a.treeVersion++
	a.folders = make(map[string][]fileEntry)
	a.folderErrors = make(map[string]string)
	a.folderLoading = make(map[string]bool)
	a.knownFolders = make(map[string]bool)
	a.systemIcons = nil
	if a.root != "" && !a.rootIsFile {
		a.knownFolders[a.root] = true
	}

	a.redraw()
}

const (
	defaultReadingFontSize float32 = 15
	minReadingFontSize     float32 = 12
	maxReadingFontSize     float32 = 48
)

func (a *application) adjustFont(delta float32) {
	a.fontSize = max(minReadingFontSize, min(maxReadingFontSize, a.fontSize+delta))
	a.settingsChanged()
	if a.settings != nil {
		a.settings.Invalidate()
	}
}

func (a *application) resetContentSize() {
	if a.doc != nil && (a.doc.kind == kindImage || a.doc.kind == kindSVG) {
		a.zoomImage(0)
		return
	}
	a.adjustFont(defaultReadingFontSize - a.fontSize)
}

func (a *application) setAppearance(mode int) {
	a.themeMode = mode
	a.applySystemAppearance()
	a.epubSetTheme()
	a.storePreferences()

	a.redraw()
}

func (a *application) setAccent(index int) {
	a.accentIndex = index
	a.storePreferences()

	a.redraw()
}

func (a *application) syncMenu() {
	if a.menu == nil || a.win == nil {
		return
	}
	a.syncTranslationMenu()
	d := a.doc
	canEdit := d != nil && d.canEdit()
	editing := canEdit && d.editing
	dirty := canEdit && d.code != nil && d.code.Buffer.Modified()
	for _, state := range []struct {
		id      string
		enabled bool
	}{
		{"edit", d.canToggleEditing()},
		{"save", editing && dirty && !a.fileOperation},
		{"reveal", d != nil},
		{"refresh", a.root != "" && !a.rootIsFile},
		{"find", d != nil && !d.systemPreview && d.code != nil && (d.kind == kindText || d.editing || d.showSource)},
		{"image-fit", d != nil},
		{"image-size", d != nil && (d.kind == kindImage || d.kind == kindSVG)},
		{"preview-source", d != nil && !d.systemPreview && !d.loading && (d.kind == kindTable || d.kind == kindDocument || d.formatted != nil) && !d.editing && d.code != nil},
		{"system-preview", canUseSystemPreview(d)},
	} {
		item := a.menu.ItemByID(state.id)
		if item != nil && item.IsEnabled() != state.enabled {
			item.SetEnabled(state.enabled)
		}
	}
	edit := a.menu.ItemByID("edit")
	if item := a.menu.ItemByID("preview-source"); item != nil {
		item.SetChecked(d != nil && d.showSource)
	}
	if item := a.menu.ItemByID("system-preview"); item != nil {
		item.SetChecked(d != nil && d.systemPreview)
	}
	if edit != nil {
		label := a.tr("Edit file")
		if editing {
			label = a.tr("Finish editing")
		}
		if edit.Label != label {
			edit.SetLabel(label)
		}
	}
	if a.menu.ItemByID("sidebar") != nil && a.menu.ItemByID("sidebar").IsChecked() != a.sidebarVisible {
		a.menu.ItemByID("sidebar").SetChecked(a.sidebarVisible)
	}
	if a.win.IsDocumentEdited() != dirty {
		a.win.SetDocumentEdited(dirty)
	}
}

func (a *application) installMenu() {
	action := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()

			a.redraw()
		}
	}
	readingItems := a.epubReadMenuItems()
	readingHidden := a.doc == nil || a.doc.kind != kindEPUB
	if a.doc != nil && a.doc.imagePages > 1 {
		readingItems = a.imageReadMenuItems()
		readingHidden = false
	}
	a.menu = mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, mygo.Separator(),
			{Label: a.tr("Settings"), Accelerator: "CmdOrCtrl+,", Click: action(a.showSettings)},
			{ID: "updates", Label: a.tr("Check for updates…"), Click: action(a.checkForUpdates)},
			mygo.Separator(), {Role: mygo.RoleServices},
			mygo.Separator(), {Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
			mygo.Separator(), {Role: mygo.RoleQuit},
		}},
		{Label: a.tr("File"), Submenu: []*mygo.MenuItem{
			{Label: a.tr("New window"), Accelerator: "CmdOrCtrl+N", Click: action(func() { newReaderWindow("", false) })},
			{Label: a.tr("Open folder in new window…"), Click: action(a.chooseFolderInNewWindow)},
			{Label: a.tr("Open file…"), Accelerator: "CmdOrCtrl+O", Click: action(func() { a.choose(false) })},
			{Label: a.tr("Open folder…"), Accelerator: "CmdOrCtrl+Shift+O", Click: action(func() { a.choose(true) })},
			{Label: a.tr("Recent items"), Submenu: a.recentMenuItems()},
			{Label: a.tr("Open history…"), Click: action(a.showHistory)},
			mygo.Separator(),
			{ID: "edit", Label: a.tr("Edit file"), Accelerator: "CmdOrCtrl+E", Disabled: true, Click: action(a.toggleEditing)},
			{ID: "save", Label: a.tr("Save"), Accelerator: "CmdOrCtrl+S", Disabled: true, Click: action(a.saveDocument)},
			{ID: "reveal", Label: a.tr("Show in Finder"), Disabled: true, Click: action(func() {
				if a.doc != nil {
					mygo.Shell.ShowItemInFolder(a.doc.path)
				}
			})},
			mygo.Separator(),
			{Label: a.tr("Close tab"), Accelerator: "CmdOrCtrl+W", Click: func(_ *mygo.MenuItem, window *mygo.Window) {
				if window != nil && window != a.win {
					window.Close()
				} else if a.doc != nil {
					a.requestCloseTab(a.doc, false)
				} else {
					a.win.Close()
				}
			}},
			{Label: a.tr("Close window"), Accelerator: "CmdOrCtrl+Shift+W", Click: action(func() { a.win.Close() })},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: a.tr("View"), Submenu: []*mygo.MenuItem{
			{ID: "sidebar", Label: a.tr("Show sidebar"), Type: mygo.MenuItemCheckbox,
				Checked: true, Accelerator: "CmdOrCtrl+B", Click: action(a.toggleSidebar)},
			{ID: "refresh", Label: a.tr("Refresh folders"), Accelerator: "CmdOrCtrl+R", Disabled: true, Click: action(a.refreshTree)},
			{ID: "find", Label: a.tr("Find"), Accelerator: "CmdOrCtrl+F", Disabled: true, Click: action(func() {
				if a.doc != nil && a.doc.code != nil {
					a.doc.visibleCode().Find("")
				}
			})},
			mygo.Separator(),
			{Label: a.tr("Zoom in / increase text size"), Accelerator: "CmdOrCtrl+Plus", Click: action(func() { a.adjustContentSize(1) })},
			{Label: a.tr("Zoom out / decrease text size"), Accelerator: "CmdOrCtrl+-", Click: action(func() { a.adjustContentSize(-1) })},
			{ID: "image-fit", Label: a.tr("Reset text size / fit image"), Accelerator: "CmdOrCtrl+0", Click: action(a.resetContentSize)},
			{ID: "image-size", Label: a.tr("Image at 100%"), Accelerator: "CmdOrCtrl+1", Click: action(func() { a.zoomImage(1) })},
			{ID: "preview-source", Label: a.tr("Show source"), Type: mygo.MenuItemCheckbox, Click: action(a.togglePreviewSource)},
			{ID: "system-preview", Label: a.tr("System preview"), Type: mygo.MenuItemCheckbox, Click: action(a.toggleSystemPreview)},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Label: a.tr("Reading"), Hidden: readingHidden, Submenu: readingItems},
		{Label: a.tr("Translation"), Submenu: a.translationMenuItems()},
		{Role: mygo.RoleWindowMenu},
	})
	if activeReader == a || activeReader == nil {
		mygo.App.SetMenu(a.menu)
		updateDockHistory()
	}
}

type savedPreferences struct {
	ColorTheme       string   `json:"color_theme,omitempty"`
	Language         string   `json:"language,omitempty"`
	SidebarVisible   bool     `json:"sidebar_visible"`
	SidebarWidth     float32  `json:"sidebar_width"`
	ThemeMode        int      `json:"theme_mode"`
	AccentIndex      int      `json:"accent_index"`
	FileIconStyle    int      `json:"file_icon_style"`
	ReadingFont      string   `json:"reading_font,omitempty"`
	CodeFont         string   `json:"code_font,omitempty"`
	MarkdownCodeMode int      `json:"markdown_code_mode,omitempty"`
	FontSize         float32  `json:"font_size"`
	LineHeight       float32  `json:"line_height"`
	ReadingWidth     int      `json:"reading_width"`
	RecentFolders    []string `json:"recent_folders,omitempty"`
}

func (a *application) preferencesPath() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "appearance.json")
}

func (a *application) loadPreferences() {
	path := a.preferencesPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var p savedPreferences
	if json.Unmarshal(data, &p) != nil {
		return
	}
	a.language = p.Language
	a.colorTheme = p.ColorTheme
	a.colorTheme = a.selectedTheme().id
	a.sidebarVisible = p.SidebarVisible
	if p.SidebarWidth >= 160 && p.SidebarWidth <= 440 {
		a.sidebarWidth = p.SidebarWidth
	}
	if p.ThemeMode >= 0 && p.ThemeMode < 3 {
		a.themeMode = p.ThemeMode
	}
	if p.FileIconStyle == 0 || p.FileIconStyle == 1 {
		a.fileIconStyle = p.FileIconStyle
	}
	if p.AccentIndex >= 0 && p.AccentIndex < len(accentPalettes) {
		a.accentIndex = p.AccentIndex
	}
	a.readingFont, a.codeFont = p.ReadingFont, p.CodeFont
	if p.MarkdownCodeMode >= 0 && p.MarkdownCodeMode <= 2 {
		a.markdownCodeMode = p.MarkdownCodeMode
	}
	if p.FontSize >= minReadingFontSize && p.FontSize <= maxReadingFontSize {
		a.fontSize = p.FontSize
	}
	if p.LineHeight >= 1.4 && p.LineHeight <= 2 {
		a.lineHeight = p.LineHeight
	}
	if p.ReadingWidth == 0 || p.ReadingWidth == 1 {
		a.readingWidth = p.ReadingWidth
	}
	a.recentFolders = nil
	seen := make(map[string]bool)
	for _, folder := range p.RecentFolders {
		if seen[folder] {
			continue
		}
		info, err := os.Stat(folder)
		if err != nil || !info.IsDir() {
			continue
		}
		a.recentFolders = append(a.recentFolders, folder)
		seen[folder] = true
		if len(a.recentFolders) == maxRecentFolders {
			break
		}
	}
}

func (a *application) storePreferences() {
	path := a.preferencesPath()
	if path == "" {
		return
	}
	p := savedPreferences{Language: a.language, ColorTheme: a.colorTheme,
		SidebarVisible: a.sidebarVisible, SidebarWidth: a.sidebarWidth,
		ReadingFont: a.readingFont, CodeFont: a.codeFont, MarkdownCodeMode: a.markdownCodeMode,
		ThemeMode: a.themeMode, AccentIndex: a.accentIndex, FontSize: a.fontSize,
		LineHeight: a.lineHeight, ReadingWidth: a.readingWidth,
		RecentFolders: recentHistoryFolders(), FileIconStyle: a.fileIconStyle,
	}
	a.preferencesError = ""
	data, err := json.Marshal(p)
	if err == nil {
		err = writePreferences(path, data)
	}
	if err != nil {
		a.preferencesError = a.tr("Could not save settings") + ": " + err.Error()
	} else {
		a.shareReadingPreferences()
	}
}

func writePreferences(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".appearance-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (a *application) guardClose() {
	a.win.OnClose(func(ev *mygo.CloseEvent) {
		if a.fileOperation {
			ev.PreventDefault()
			if a.filePrompt != nil {
				a.filePrompt.Focus()
			}
			return
		}
		for _, d := range a.tabs {
			if documentModified(d) || d.saving {
				ev.PreventDefault()
				a.requestCloseTab(d, true)
				return
			}
		}
	})
}

func main() {
	if runCatViewUpdateHelper() {
		return
	}
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		readerSessionQuitting = true
		if err := saveReaderSession(); err != nil {
			e.PreventDefault()
			log.Printf("Cannot save window session: %v", err)
			if activeReader != nil {
				activeReader.status = activeReader.tr("Cannot save window session") + ": " + err.Error()

				activeReader.redraw()
			}
		}
	})
	mygo.App.OnQuitCanceled(func() { readerSessionQuitting = false })
	var pendingPaths []string
	ready := false
	mygo.App.OnOpenFile(func(path string) {
		if !ready {
			pendingPaths = append(pendingPaths, path)
			return
		}
		if info, err := os.Stat(path); err == nil {
			if info.IsDir() || activeReader == nil {
				newReaderWindow(path, false)
			} else {
				activeReader.setRoot(path, false)
				activeReader.win.Focus()
			}
		}
	})
	mygo.App.SetVersion(releaseVersion)
	mygo.App.WhenReady(func() {
		defer acknowledgeCatViewUpdateHealth()
		defer func() { readerSessionReady = true; checkpointReaderSession() }()
		ready = true
		if len(pendingPaths) == 0 && len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
			pendingPaths = append(pendingPaths, os.Args[1:]...)
		}
		if len(pendingPaths) == 0 && restoreReaderSession() {
			return
		}
		first := ""
		if len(pendingPaths) > 0 {
			first = pendingPaths[0]
		}
		app := newReaderWindow(first, first == "")
		for i, path := range pendingPaths {
			if i == 0 {
				continue
			}
			if info, err := os.Stat(path); err == nil {
				if info.IsDir() {
					newReaderWindow(path, false)
				} else {
					app.setRoot(path, false)
				}
			}
		}
		pendingPaths = nil
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *application) nativeMarkdownCodeColors() *markdown.CodeColors {
	theme := a.markdownCodeColors()
	if theme == nil {
		return nil
	}
	colors := &markdown.CodeColors{Text: theme.Text}
	for i, token := range theme.Tokens {
		if i < len(colors.Tokens) {
			colors.Tokens[i] = markdown.TokenStyle{Color: token.Color, Italic: token.Italic, Bold: token.Bold}
		}
	}
	return colors
}
