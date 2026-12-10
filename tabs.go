package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

var closeTabGlyph = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="m3 3 6 6M9 3 3 9"/></svg>`))

var editTabGlyph = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m12.5 3.5 4 4M3 17l1-5L13.5 2.5a2.8 2.8 0 0 1 4 4L8 16z"/></svg>`))
var finishEditGlyph = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m4 10 4 4 8-9"/></svg>`))

// The reader only remounts when its content or options change. Updating a
// folder, menu, or status notice must not unmount an editor or web preview.
type readerViewKey struct {
	doc                                                               *document
	path, errorText, source, readFont, codeFont, language, colorTheme string
	code, formatted                                                   *editor.State
	native                                                            *nativePreview
	pdf, html, epub                                                   *mygo.WebView
	table                                                             *tablePreview
	fontSize, lineHeight, imageZoom                                   float32
	width, codeTheme, imageIndex, translationMode, accent             int
	translated                                                        string
	flags                                                             uint16
	dark                                                              bool
}

func (a *application) readerKey(c *ui.Context) readerViewKey {
	a.uiRevision.Get()
	k := readerViewKey{doc: a.doc, language: a.language, colorTheme: a.colorTheme, accent: a.accentIndex, dark: c.Theme().Dark}
	d := a.doc
	if a.fileOperation {
		k.flags |= 1
	}
	if d == nil {
		return k
	}
	k.path, k.errorText, k.source = d.path, d.previewError, d.source
	k.code, k.formatted, k.table = d.code, d.formatted, d.table
	k.native, k.pdf, k.html, k.epub = a.native, a.pdf, a.htmlView, a.epubView
	k.fontSize, k.lineHeight, k.readFont, k.codeFont, k.width, k.codeTheme = a.fontSize, a.lineHeight, a.readingFont, a.codeFont, a.readingWidth, a.markdownCodeMode
	k.imageIndex, k.imageZoom = d.imageIndex, d.imageZoom
	k.translationMode, k.translated = d.translation.mode, d.translation.text
	for i, v := range []bool{d.loading, d.editing, d.showSource, d.systemPreview, d.htmlRich, d.imageAnimated} {
		if v {
			k.flags |= 2 << i
		}
	}
	return k
}

func (a *application) documentPane() {
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(s.Palette.Background)).Children(func() {
		type tabsKey struct {
			paths                                    string
			current                                  *document
			sidebar, editing, blocked, canEdit, dark bool
			language                                 string
		}
		ui.DynamicOn(func() tabsKey {
			a.uiRevision.Get()
			var paths strings.Builder
			for _, d := range a.tabs {
				paths.WriteString(d.path)
				paths.WriteByte(0)
			}
			return tabsKey{paths.String(), a.doc, a.sidebarVisible, a.doc != nil && a.doc.editing, a.fileOperation || a.closePrompt || a.closeBatch || a.doc != nil && a.doc.saving, a.doc.canEdit(), c.Theme().Dark, a.language}
		}, func(k tabsKey) {
			if len(a.tabs) > 0 {
				a.tabBar()
			} else if !k.sidebar {
				a.toolbar()
			}
		})
		ui.DynamicOn(func() *document {
			a.uiRevision.Get()
			return a.doc
		}, func(d *document) {
			if d != nil {
				a.translationFeedback(d)
			}
		})
		ui.DynamicOn(func() readerViewKey { return a.readerKey(c) }, func(readerViewKey) { a.reader() })
		ui.Effect(func() {
			a.uiRevision.Get()
			if d := a.doc; d != nil && d.code != nil {
				d.code.Version()
			}
			a.syncMenu()
		})
	})
}

func (a *application) tabBar() {
	c := ui.Current()
	t := windowChromeTheme(ui.Untrack(c.Theme).Dark)
	revealActive := a.tabRevealDocument != a.doc
	a.tabRevealDocument = a.doc
	height := max(float32(32), c.TitleBar().Peek().Height)

	ui.Row().Style(s.Height(func() float32 { return max(float32(32), c.TitleBar().Get().Height) }), s.Width(s.Fill), s.Background(t.Background)).DragWindow().Children(func() {
		if !a.sidebarVisible {
			ui.Row().Style(s.Width(c.TitleBar().Peek().Left+46), s.Height(height), s.Padding(0, 4, 0, c.TitleBar().Peek().Left+8), s.Align(s.Center)).Children(func() {
				ui.Button("").Style(s.Width(28), s.Height(28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center)).Label(a.tr("Show sidebar")).Children(func() { ui.Icon(sidebarGlyph).Style(s.FontSize(18)) }).OnClick(func() {
					a.toggleSidebar()
				})
			})
		}

		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(height), s.Grow(1)).Children(func() {
			selected := ui.NewSignal(a.activeTab)
			tabs := ui.TabsBase(selected)

			tabs.List.Style(s.Gap(0)).Children(func() {
				for _, d := range a.tabs {
					tab := ui.Row().Key(d.path).Style(s.Width(190), s.Height(height), s.Padding(0, 8), s.Gap(4), s.Align(s.Center))
					if d == a.doc {
						tab.Style(s.Background(t.Background))
						if revealActive {
							c.Post(func() { tab.ScrollIntoView(ui.ScrollIntoViewOptions{}) })
						}
					} else {
						tab.Style(s.Background(t.Surface))
					}
					tab.ContextMenu(func(m *ui.Menu) { a.tabContextMenu(m, d) })
					tab.Children(func() {
						tabs.Tab().Style(s.Grow(1), s.MinWidth(0), s.Height(height), s.Padding(0, 2), s.Align(s.Center)).Label(filepath.Base(d.path)).Tooltip(d.path).Children(func() {
							ui.Text(func() string {
								a.uiRevision.Get()
								if d.code != nil {
									d.code.Version()
								}
								name := filepath.Base(d.path)
								if documentModified(d) {
									return "• " + name
								}
								return name
							}).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						})
						// A sibling button remains independently accessible and cannot
						// select a tab when the user only means to close it.
						close := ui.ButtonBase().Style(s.Width(22), s.Height(22), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).
							Label(a.tr("Close tab") + " " + filepath.Base(d.path)).Tooltip(a.tr("Close tab"))

						close.Style(s.Hover(s.Background(t.SurfaceHover)))
						close.Children(func() { ui.Icon(closeTabGlyph).Style(s.FontSize(12)) })

						close.OnClick(func() {
							a.requestCloseTab(d, false)
						})
					})
				}
			})

			tabs.List.OnChange(func() {
				i := selected.Peek()
				if i >= 0 && i < len(a.tabs) {
					a.loadSerial++
					a.activateDocument(a.tabs[i])
				}
			})
		})

		if d := a.doc; d.canToggleEditing() {
			ui.Row().Style(s.NoShrink(true), s.Height(height), s.Padding(0, 8), s.Gap(4), s.Align(s.Center)).Children(func() {
				a.translationTabButton(d, t.SurfaceHover)
				label, glyph := a.tr("Edit file"), editTabGlyph
				if d.editing {
					label, glyph = a.tr("Finish editing"), finishEditGlyph
				}
				button := ui.ButtonBase().Style(s.Width(26), s.Height(26), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).Label(label).Disabled(d.saving || a.fileOperation || a.closePrompt || a.closeBatch).Tooltip(label + " (⌘E)")
				button.Style(s.Hover(s.Background(t.SurfaceHover)))
				button.Children(func() { ui.Icon(glyph).Style(s.FontSize(16)) })
				button.OnClick(a.toggleEditing)
			})
		}

	})
}

func (a *application) translationTabButton(d *document, hover s.Color) {
	if !supportsDocumentTranslation(d) {
		return
	}
	type control struct {
		label   string
		enabled bool
		editing bool
	}
	ui.DynamicOn(func() control {
		a.uiRevision.Get()
		if d.code != nil {
			d.code.Version()
		}
		available := control{a.tr("Translate document"), a.doc == d && a.canStartDocumentTranslation(), d.editing}
		switch {
		case d.translation.busy:
			available.label, available.enabled = a.tr("Cancel translation"), a.doc == d
		case a.hasTranslation(d) && d.translation.mode != translationOriginal:
			available.label = a.tr("Show original")
		case a.hasTranslation(d):
			available.label = a.tr("Show translation")
		}
		return available
	}, func(state control) {
		tooltip := state.label
		if state.editing {
			tooltip = a.tr("Finish editing")
		}
		button := ui.ButtonBase().Style(s.Height(26), s.Padding(0, 7), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).
			Label(state.label).Disabled(!state.enabled).Tooltip(tooltip)
		button.Style(s.Hover(s.Background(hover)))
		text := state.label
		if text == a.tr("Translate document") {
			text = a.tr("Translation")
		}
		button.Children(func() { ui.Text(text).Style(s.FontSize(12)) })
		button.OnClick(a.useTranslationControl)
	})

}

func documentModified(d *document) bool {
	return d != nil && d.code != nil && d.code.Buffer.Modified()
}

func (a *application) activateDocument(d *document) {
	for i, tab := range a.tabs {
		if tab == d {
			a.activeTab = i
			break
		}
	}
	if a.doc == d {
		return
	}
	a.closeEPUB()
	a.closeHTMLPreview()
	a.closeNativePreview()
	if a.pdf != nil {
		a.pdf.Destroy()
		a.pdf = nil
	}
	a.doc = d
	a.selected = ""
	if d == nil {
		a.win.SetTitle("CatView")
		a.win.SetRepresentedFile("")
	} else {
		a.selected = d.path
		a.status = "已打开 " + filepath.Base(d.path)
		a.win.SetTitle(filepath.Base(d.path))
		a.win.SetRepresentedFile(d.path)
		a.openDocumentPreview(d)
	}
	a.restoreSelectedFileRow()
	a.installMenu()
	checkpointReaderSession()

	a.redraw()
}

func (a *application) removeTab(d *document) {
	if d.loadCancel != nil {
		d.loadCancel()
	}
	cancelTranslation(d)
	for i, tab := range a.tabs {
		if tab != d {
			continue
		}
		a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
		if len(a.tabs) == 0 {
			a.loadEpoch++ // Closing all documents also cancels pending opens.
		}
		if a.doc == d {
			a.loadSerial++
			var next *document
			if len(a.tabs) > 0 {
				next = a.tabs[min(i, len(a.tabs)-1)]
			}
			a.activateDocument(next)
		} else {
			for index, current := range a.tabs {
				if current == a.doc {
					a.activeTab = index
					break
				}
			}
			checkpointReaderSession()
		}

		a.redraw()
		return
	}
}

func (a *application) requestCloseTab(d *document, closeWindow bool) {
	if a.closeBatch {
		return
	}
	a.closeTabThen(d, func(closed bool) {
		if closed && closeWindow {
			a.win.Close()
		}
	})
}

func (a *application) closeTabThen(d *document, done func(bool)) {
	if d == nil || a.closePrompt || a.fileOperation {
		done(false)
		return
	}
	if d.saving {
		a.status = a.tr("Cannot close while saving. Please try again.")
		done(false)
		return
	}
	if !documentModified(d) {
		a.removeTab(d)
		done(true)
		return
	}
	a.closePrompt = true
	a.loadSerial++
	d.saving = true
	a.activateDocument(d)
	win := a.win
	content := d.code.Buffer.String()
	version := d.code.Buffer.Version()
	digest, mode := d.digest, d.mode
	tr := a.translatorForUI()
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageWarning,
			Message: fmt.Sprintf(tr("Save changes to %s?"), filepath.Base(d.path)),
			Buttons: []string{tr("Save"), tr("Don’t Save"), tr("Cancel")}, DefaultButton: 0, CancelButton: 2,
		})
		newDigest := digest
		if err == nil && res.Button == 0 {
			newDigest, err = safeSaveText(d.path, digest, mode, content)
		}
		a.updateUI(win, func() {
			a.closePrompt = false
			d.saving = false
			if err != nil {
				a.status = a.tr("Cannot close: ") + a.tr(err.Error())
				done(false)
				return
			}
			if res.Button == 2 {
				done(false)
				return
			}
			if res.Button == 0 {
				d.digest = newDigest
				d.source = content
				if d.kind == kindMarkdown {
					d.htmlRich = requiresHTMLRendering(content)
				}
			}
			// A newer edit must never disappear after the save finishes.
			if res.Button == 0 && d.code.Buffer.Version() != version {
				a.status = a.tr("Cannot close: new edits appeared while saving. Save again.")
				done(false)
				return
			}
			a.removeTab(d)
			done(true)
		})
	}()
}

func (a *application) tabContextMenu(m *ui.Menu, target *document) {
	index := -1
	for i, d := range a.tabs {
		if d == target {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	disabled := a.fileOperation || a.closePrompt || a.closeBatch
	m.Item(a.tr("Close tab")).Disabled(disabled).OnClick(func() {
		a.requestCloseTab(target, false)
	})
	for _, op := range []struct {
		label       string
		mode        int
		unavailable bool
	}{
		{"Close other tabs", 0, len(a.tabs) < 2}, {"Close tabs to the left", 1, index == 0}, {"Close tabs to the right", 2, index == len(a.tabs)-1}, {"Close all tabs", 3, false},
	} {
		m.Item(a.tr(op.label)).Disabled(disabled || op.unavailable).OnClick(func() {
			var closing []*document
			for i, d := range a.tabs {
				if op.mode == 3 || op.mode == 0 && d != target || op.mode == 1 && i < index || op.mode == 2 && i > index {
					closing = append(closing, d)
				}
			}
			a.closeTabs(closing)
		})
	}
	m.Separator()
	m.Item(a.tr("Copy path")).OnClick(func() {
		mygo.Clipboard.WriteText(target.path)
	})
	m.Item(a.tr("Show in Finder")).OnClick(func() {
		mygo.Shell.ShowItemInFolder(target.path)
	})
}

func (a *application) closeTabs(documents []*document) {
	if a.closeBatch || a.closePrompt || a.fileOperation {
		return
	}
	a.closeBatch = true
	var next func(bool)
	next = func(proceed bool) {
		if !proceed || len(documents) == 0 || a.win.IsDestroyed() {
			a.closeBatch = false
			return
		}
		d := documents[0]
		documents = documents[1:]
		a.closeTabThen(d, next)
	}
	next(true)
}
