package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *application) translationFeedback(d *document) {
	ui.Dynamic(func() {
		a.uiRevision.Get()
		if d != a.doc {
			return
		}
		t := &d.translation
		if t.busy {
			ui.Column().Style(style.Padding(5, 14), style.Gap(3)).Children(func() {
				ui.Text(t.progress+" · "+t.sourceLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				ui.ProgressBar(t.progressValue).Label(a.tr("Translation progress"))
			})
			return
		}
		if t.status != "" {
			ui.Row().Style(style.Padding(5, 14), style.Gap(6), style.Align(style.Center)).Children(func() {
				label := t.status
				if a.hasTranslation(d) {
					label += " · " + t.sourceLabel
				}
				ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
				if a.hasTranslation(d) {
					ui.Button(a.tr("Copy translation")).OnClick(a.copyTranslation)
					ui.Button(a.tr("Export translation…")).OnClick(a.exportTranslation)
				} else if t.status == a.tr("Translation failed. Check provider settings or try again.") {
					ui.Button(a.tr("Try again")).OnClick(a.requestTranslation)
					ui.Button(a.tr("Translation settings…")).OnClick(a.showTranslationSettings)
				}
			})
		}
	})
}

func (a *application) copyTranslation() {
	if d := a.doc; a.hasTranslation(d) {
		mygo.Clipboard.WriteText(d.translation.text)
		d.translation.status = a.tr("Translation copied")
		a.redraw()
	}
}

func (a *application) exportTranslation() {
	d := a.doc
	if !a.hasTranslation(d) || a.fileOperation {
		return
	}
	win, target, translated := a.win, a.translationConfig.Target, d.translation.text
	ext := filepath.Ext(d.path)
	name := strings.TrimSuffix(filepath.Base(d.path), ext) + "." + target + ext
	title := a.tr("Export translation…")
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: title, DefaultPath: name})
		if err == nil && path == "" {
			return
		}
		if err == nil {
			err = writeNewTranslationFile(path, translated)
		}
		win.Update(func() {
			if a.doc != d || !a.hasTranslation(d) || d.translation.text != translated {
				return
			}
			d.translation.status = a.tr("Translation exported")
			if err != nil {
				d.translation.status = a.tr("Could not export. Choose a new filename.")
			}
			a.redraw()
		})
	}()
}

// Export is deliberately create-only, including when a user picks the source
// path or a symlink/alias to it. No existing file can be overwritten.
func writeNewTranslationFile(path, content string) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".translation-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.WriteString(content)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Link(temp.Name(), path)
}
