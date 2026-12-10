package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	translatekit "github.com/sogud/translate-kit"
)

type documentTranslation struct {
	cancel        context.CancelFunc
	serial        uint64
	confirming    bool
	busy          bool
	progress      string
	status        string
	progressValue float32
	sourceLabel   string
	bilingual     string
	paired        bool
	lastMode      int
	configuration uint64

	text     string
	revision string
	mode     int // 0 original, 1 translated, 2 bilingual
	md       markdown.Options
}

func plainTranslationText(d *document) bool {
	if d == nil || d.kind != kindText {
		return false
	}
	ext := strings.ToLower(filepath.Ext(d.path))
	return ext == ".txt" || ext == ".text"
}

func supportsDocumentTranslation(d *document) bool {
	return d.canEdit() && (d.kind == kindMarkdown || plainTranslationText(d))
}

func canTranslate(d *document) bool {
	return supportsDocumentTranslation(d) && !d.editing && !d.saving && !documentModified(d)
}

func (a *application) canStartDocumentTranslation() bool {
	d := a.doc
	return canTranslate(d) && !d.translation.busy && !d.translation.confirming && !a.fileOperation && !a.closePrompt && !a.closeBatch
}
func translationRevision(d *document) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(d.source)))
}
func cancelTranslation(d *document) {
	if d == nil {
		return
	}
	t := &d.translation
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	t.serial++
	t.confirming = false
	t.busy = false
	t.progress = ""
}
func clearTranslation(d *document) {
	cancelTranslation(d)
	d.translation.text = ""
	d.translation.revision = ""
	d.translation.mode = translationOriginal
	d.translation.lastMode = translationOriginal
	d.translation.bilingual = ""
	d.translation.paired = false
	d.translation.status = ""
}
func (a *application) translationCurrent(d *document, serial uint64, revision string) bool {
	if a.win == nil || a.win.IsDestroyed() || d.translation.serial != serial || d.editing || translationRevision(d) != revision {
		return false
	}
	for _, tab := range a.tabs {
		if tab == d {
			return true
		}
	}
	return false
}
func (a *application) hasTranslation(d *document) bool {
	return canTranslate(d) && d.translation.text != "" && d.translation.revision == translationRevision(d) &&
		d.translation.configuration == translationSettingsRevision
}

func (a *application) useTranslationControl() {
	d := a.doc
	if d == nil || d.translation.confirming {
		return
	}
	if d.translation.busy {
		cancelTranslation(d)
		d.translation.status = a.tr("Translation canceled")
		a.redraw()
		return
	}
	if !a.canStartDocumentTranslation() {
		return
	}
	if a.hasTranslation(d) {
		if d.translation.mode == translationOriginal {
			mode := d.translation.lastMode
			if mode == translationOriginal {
				mode = a.translationConfig.displayMode()
			}
			d.translation.mode = mode
		} else {
			d.translation.lastMode = d.translation.mode
			d.translation.mode = translationOriginal
		}
		a.redraw()
		return
	}
	a.requestTranslation()
}

func (a *application) requestTranslation() {
	d := a.doc
	if !a.canStartDocumentTranslation() {
		return
	}
	settings := a.translationConfig // Includes key only in memory; never log this value.
	if err := translatekit.Validate(settings.config()); err != nil {
		a.translationNotice = err.Error()
		a.showTranslationSettings()
		return
	}
	if len(d.source) > 1024*1024 {
		a.translationMessage(a.tr("Translate a document smaller than 1 MiB"))
		return
	}
	cancelTranslation(d)
	d.translation.confirming = true
	a.redraw()
	serial := d.translation.serial
	configuration := translationSettingsRevision
	revision := translationRevision(d)
	body, markdownDocument := d.source, d.kind == kindMarkdown
	win := a.win
	message := a.tr("Send this document to the selected translation provider?") + "\n" + settings.label() + "\n" + a.tr("The original file will not change.")
	sendLabel, cancelLabel := a.tr("Translate document"), a.tr("Cancel")
	go func() {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageWarning, Message: message, Buttons: []string{sendLabel, cancelLabel}, DefaultButton: 1, CancelButton: 1})
		win.Update(func() {
			if d.translation.serial != serial {
				return
			}
			d.translation.confirming = false
			if err != nil || result.Button != 0 || a.doc != d || !a.canStartDocumentTranslation() || !a.translationCurrent(d, serial, revision) {
				a.redraw()
				return
			}
			ctx, cancel := context.WithCancel(context.Background())
			d.translation.cancel = cancel
			d.translation.busy = true
			d.translation.status = ""
			d.translation.sourceLabel = settings.label()
			d.translation.progress = a.tr("Preparing translation…")
			d.translation.progressValue = -1
			if a.translator == nil {
				a.translator = translatekit.New(translatekit.Options{})
			}
			client := a.translator
			go func() {
				defer cancel()
				translated, err := client.Translate(ctx, translatekit.Request{Config: settings.config(), APIKey: settings.Key, Text: body, Revision: revision}, func(p translatekit.Progress) {
					win.Update(func() {
						if a.translationCurrent(d, serial, revision) {
							if p.Total > 0 {
								d.translation.progressValue = float32(p.Completed) / float32(p.Total)
								d.translation.progress = fmt.Sprintf(a.tr("Translating %d / %d sections"), p.Completed, p.Total)
								if p.Completed == p.Total {
									d.translation.progress = a.tr("Checking the complete translation…")
								}
							}
							a.redraw()
						}
					})
				})
				var pairedText string
				var paired bool
				if err == nil && markdownDocument {
					pairedText, paired = bilingualMarkdown(body, translated.Text)
				}
				win.Update(func() {
					if !a.translationCurrent(d, serial, revision) || configuration != translationSettingsRevision {
						return
					}
					d.translation.cancel = nil
					d.translation.busy = false
					d.translation.progress = ""
					if err != nil {
						// Core redacts provider errors; the UI deliberately uses a generic message.
						if ctx.Err() == nil {
							d.translation.status = a.tr("Translation failed. Check provider settings or try again.")
						}
						a.redraw()
						return
					}
					if translated.Revision != revision {
						return
					}
					d.translation.text = translated.Text
					d.translation.revision = revision
					d.translation.configuration = configuration
					d.translation.bilingual, d.translation.paired = pairedText, paired
					d.translation.mode = a.translationConfig.displayMode()
					d.translation.lastMode = d.translation.mode
					d.translation.status = a.tr("Translation complete")
					if translated.Sections == 0 {
						d.translation.status = a.tr("No prose to translate")
					}
					a.redraw()
				})
			}()
			a.redraw()
		})
	}()
}
func (a *application) translationMessage(message string) {
	win := a.win
	go func() {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageWarning, Message: message, Buttons: []string{"OK"}})
	}()
}
func (a *application) translationMenuItems() []*mygo.MenuItem {
	action := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()

			a.redraw()
		}
	}
	items := []*mygo.MenuItem{
		{ID: "translate", Label: a.tr("Translate document"), Click: action(a.useTranslationControl)},
		{ID: "translation-cancel", Label: a.tr("Cancel translation"), Click: action(a.useTranslationControl)},
		{ID: "translation-again", Label: a.tr("Translate again"), Click: action(a.requestTranslation)},
		{ID: "translation-copy", Label: a.tr("Copy translation"), Click: action(a.copyTranslation)},
		{ID: "translation-export", Label: a.tr("Export translation…"), Click: action(a.exportTranslation)},
		mygo.Separator(),
	}
	for mode, key := range []string{"Original", "Translated", "Bilingual"} {
		value := mode
		items = append(items, &mygo.MenuItem{ID: fmt.Sprintf("translation-mode-%d", mode), Label: a.tr(key), Type: mygo.MenuItemCheckbox, Click: action(func() {
			if a.hasTranslation(a.doc) {
				a.doc.translation.mode = value
				if value != translationOriginal {
					a.doc.translation.lastMode = value
				}
			}
		})})
	}
	items = append(items, mygo.Separator())
	if a.translationConfig.Provider == "ai" {
		var models []*mygo.MenuItem
		for _, model := range translationModels(strings.Join(a.translationConfig.Models, "\n"), a.translationConfig.Model) {
			models = append(models, &mygo.MenuItem{Label: model, Type: mygo.MenuItemCheckbox, Checked: a.translationConfig.Model == model, Click: action(func() {
				settings := a.translationConfig
				if settings.Model != model {
					settings.Model = model
					a.saveTranslationSettings(settings)
				}
			})})
		}
		if len(models) > 1 {
			items = append(items, &mygo.MenuItem{Label: a.tr("Translation model"), Submenu: models})
		}
	}
	items = append(items, &mygo.MenuItem{Label: a.tr("Translation settings…"), Click: action(a.showTranslationSettings)})
	return items
}
func (a *application) syncTranslationMenu() {
	if a.menu == nil {
		return
	}
	d := a.doc
	busy := d != nil && d.translation.busy
	hasResult := a.hasTranslation(d)
	ready := a.canStartDocumentTranslation()
	for id, enabled := range map[string]bool{
		"translate": ready, "translation-cancel": busy, "translation-again": hasResult && ready,
		"translation-copy": hasResult, "translation-export": hasResult,
	} {
		if item := a.menu.ItemByID(id); item != nil && item.IsEnabled() != enabled {
			item.SetEnabled(enabled)
		}
	}
	for mode := 0; mode < 3; mode++ {
		if item := a.menu.ItemByID(fmt.Sprintf("translation-mode-%d", mode)); item != nil {
			enabled := d != nil && (mode == 0 || hasResult)
			if item.IsEnabled() != enabled {
				item.SetEnabled(enabled)
			}
			checked := d != nil && d.translation.mode == mode
			if item.IsChecked() != checked {
				item.SetChecked(checked)
			}
		}
	}
}
func (a *application) translationReader(d *document) bool {
	c := ui.Current()
	state := &d.translation

	if state.mode == translationOriginal || !a.hasTranslation(d) {
		return false
	}
	state.md.LoadImage = d.md.LoadImage
	state.md.Theme = &markdown.Theme{FontSize: a.fontSize, LineHeight: a.lineHeight, Link: a.linkColor(ui.Untrack(c.Theme).Dark), BlockSpacing: 1.1, CodeSize: 1, CodeBlockBackground: style.Palette.Background}
	ui.ScrollView().Style(style.Grow(1), style.Padding(30, 38)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(a.preferredTextWidth()), style.AlignSelf(style.Center), style.Gap(20)).Children(func() {
			if state.mode == translationParallel && state.paired {
				markdown.View(state.bilingual, &state.md)
				return
			}
			if state.mode == translationParallel {
				ui.Text(a.tr("Original")).Style(style.FontWeight(style.Bold))
				// Separate options prevent original and translated render state collision.
				if d.kind == kindMarkdown {
					d.md.Theme = state.md.Theme
					markdown.View(d.source, &d.md)
				} else {
					ui.Text(d.source)
				}
				ui.Divider()
				ui.Text(a.tr("Translated")).Style(style.FontWeight(style.Bold))
			}

			if d.kind == kindMarkdown {
				markdown.View(state.text, &state.md)
			} else {
				ui.Text(state.text)
			}
		})
	})
	return true
}
