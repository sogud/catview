package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Bound expensive decoders across tabs. Closing a tab cancels queued reads;
// a running system decoder releases its slot when the decode returns.
var previewWorkers = make(chan struct{}, 2)

func (a *application) loadDocument(target *document) {
	if target.loadCancel != nil {
		target.loadCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	target.loadCancel = cancel
	target.loading, target.previewError = true, ""
	path := target.path
	imageIndex := target.imageIndex
	win := a.win
	go func() {
		select {
		case previewWorkers <- struct{}{}:
		case <-ctx.Done():
			return
		}
		// Snapshot before reading so a concurrent write is noticed next time.
		fileInfo, _ := os.Lstat(path)
		d, err := readDocument(ctx, path, imageIndex)
		<-previewWorkers
		if ctx.Err() != nil {
			return
		}
		a.updateUI(win, func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			target.loadCancel = nil
			target.loading = false
			target.fileInfo = fileInfo
			if err == nil && d.picture != nil {
				w, h := ui.ImageSize(d.picture)
				pixels := float64(w) * float64(h)
				for _, tab := range a.tabs {
					if tab != target && tab.picture != nil {
						tw, th := ui.ImageSize(tab.picture)
						pixels += float64(tw) * float64(th)
					}
				}
				if pixels > 64*1024*1024 {
					err = errors.New("已打开图片达到内存预算，请关闭部分图片标签后重试")
				}
			}
			if err != nil {
				target.previewError = err.Error()
			} else {
				// Keep the tab's identity and UI state; markdown.Options owns a
				// sync.Map and must never be copied with the whole document.
				target.kind, target.mode = d.kind, d.mode
				target.source, target.digest = d.source, d.digest
				target.code, target.formatted = d.code, d.formatted
				if target.kind == kindText {
					target.editing = true
				}
				target.picture, target.table = d.picture, d.table
				target.imagePages, target.imageAnimated = d.imagePages, d.imageAnimated
				target.htmlRich, target.officeHTML = d.htmlRich, d.officeHTML
				target.previewHTML = d.previewHTML
				target.officePresentation, target.officeLegacy = d.officePresentation, d.officeLegacy
				target.book = d.book
				a.rememberOpened(target.path, false)
				if target.kind == kindMarkdown {
					target.htmlRich = target.htmlRich || target.fragment != ""
					target.md.LoadImage = localImageLoader(target.path, target.scopeRoot)
				}
			}
			if a.doc == target {
				a.openDocumentPreview(target)
			}
			a.installMenu()
		})
	}()
}

func readPreviewBytes(ctx context.Context, path string, limit int64) ([]byte, error) {
	f, err := openPreviewFile(path, limit)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// The limited reader also catches a file growing after Stat.
	data, err := io.ReadAll(io.LimitReader(&previewReader{ctx: ctx, reader: f}, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("文件超过 %d MiB 预览限制", limit>>20)
	}
	return data, nil
}

func openPreviewFile(path string, limit int64) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("只能预览普通文件")
	}
	entry, err := os.Lstat(path)
	if err != nil || entry.Mode()&os.ModeSymlink != 0 || !os.SameFile(entry, info) {
		return nil, errors.New("文件在读取前已被替换，请重新打开")
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("文件超过 %d MiB 预览限制", limit>>20)
	}
	ok = true
	return f, nil
}

type previewReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *previewReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func bytesWithoutUTF8BOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
}

func checkFileSignature(path, signature string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data := make([]byte, len(signature))
	if _, err := io.ReadFull(f, data); err != nil || string(data) != signature {
		return errors.New("文件内容与扩展名不符，或文件已损坏")
	}
	return nil
}

func (a *application) openDocumentPreview(d *document) {
	if d.loading || d.previewError != "" {
		return
	}
	switch {
	case d.systemPreview:
		a.openNativePreview(d)
	case d.kind == kindMedia || d.kind == kindSystem:
		a.openNativePreview(d)
	case d.kind == kindPDF:
		if err := a.openPDF(d.path); err != nil {
			d.previewError = err.Error()
		}
	case d.kind == kindEPUB:
		a.openEPUB(d)
	case d.kind == kindDocument && !d.showSource, d.kind == kindHTML || d.kind == kindOffice || d.kind == kindSVG || d.imageAnimated || (d.kind == kindMarkdown && d.htmlRich):
		a.openHTMLPreview(d)
	}
}

func (a *application) previewMessage(d *document) bool {
	if d.loading {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
			ui.Text(a.tr("Opening preview…")).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(filepath.Base(d.path)).Style(s.SingleLine(true))
		})
		return true
	}
	if d.previewError == "" {
		return false
	}
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(28)).Children(func() {
		ui.Text(a.tr("Preview unavailable")).Style(s.FontSize(19), s.FontWeight(s.Bold))
		ui.Text(d.previewError).Style(s.MaxWidth(520), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(a.tr("Try again")).OnClick(func() {
				a.closeNativePreview()
				a.closeHTMLPreview()
				d.imageIndex = 0
				if d.systemPreview {
					d.previewError = ""
					a.openNativePreview(d)
				} else {
					a.loadDocument(d)
				}
			})
			ui.Button(a.tr("Open in default app")).OnClick(func() {
				go func() {
					if err := mygo.Shell.OpenPath(d.path); err != nil {
						a.updateUI(a.win, func() { a.status = "无法打开：" + err.Error() })
					}
				}()
			})
			ui.Button(a.tr("Show in Finder")).OnClick(func() {
				mygo.Shell.ShowItemInFolder(d.path)
			})
		})
	})
	return true
}

func (a *application) imageView(d *document) {
	if d.picture == nil {
		return
	}

	if d.imageZoom == 0 {
		ui.Image(func() ui.ImageSource { return d.picture }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(22))
		return
	}
	w, h := ui.ImageSize(d.picture)
	ui.ScrollView().Style(s.Overflow(s.ScrollBoth), s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(&d.imageScroll).Children(func() {
		ui.Image(func() ui.ImageSource { return d.picture }).Fit(ui.Contain).Style(s.Width(w*d.imageZoom), s.Height(h*d.imageZoom), s.MinWidth(w*d.imageZoom), s.MinHeight(h*d.imageZoom))
	})
}

func (a *application) zoomImage(scale float32) {
	d := a.doc
	if d == nil || (d.kind != kindImage && d.kind != kindSVG) {
		return
	}
	d.imageZoom = scale
	if (d.kind == kindSVG || d.imageAnimated) && a.htmlView != nil {
		page := a.htmlView.Page()
		go page.Eval(fmt.Sprintf("window.catviewImageZoom && window.catviewImageZoom(%g)", scale))
	}

	a.redraw()
}

func (a *application) adjustContentSize(delta float32) {
	d := a.doc
	if d == nil || (d.kind != kindImage && d.kind != kindSVG) {
		a.adjustFont(delta)
		return
	}
	scale := d.imageZoom
	if scale == 0 {
		scale = 1
	}
	if delta > 0 {
		scale *= 1.25
	} else {
		scale /= 1.25
	}
	a.zoomImage(max(float32(0.1), min(float32(8), scale)))
}

// Check only the visible document, off the UI thread. Watching the path rather
// than an open descriptor also catches editors that save by atomic replacement.
func (a *application) startFileRefresh() {
	ctx, cancel := context.WithCancel(context.Background())
	a.fileRefreshCancel = cancel
	win := a.win
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				a.updateUI(win, func() {
					if ctx.Err() == nil {
						a.checkCurrentFile(ctx)
					}
				})
			}
		}
	}()
}

func (a *application) checkCurrentFile(ctx context.Context) {
	d := a.doc
	if a.fileRefreshBusy || a.fileOperation || a.closePrompt || a.closeBatch || d == nil || d.fileInfo == nil || d.loading || (d.editing && d.kind != kindText) || d.saving || documentModified(d) {
		return
	}
	a.fileRefreshBusy = true
	path, previous := d.path, d.fileInfo
	win := a.win
	go func() {
		current, err := os.Lstat(path)
		a.updateUI(win, func() {
			a.fileRefreshBusy = false
			if ctx.Err() != nil || a.doc != d || d.path != path || d.fileInfo != previous || d.loading || (d.editing && d.kind != kindText) || d.saving || documentModified(d) || a.fileOperation || a.closePrompt || a.closeBatch {
				return
			}
			// Preserve the last readable document during delete/rename-save gaps.
			if err != nil || !current.Mode().IsRegular() || !pathInScope(d.scopeRoot, path) {
				return
			}
			if os.SameFile(previous, current) && previous.Size() == current.Size() && previous.ModTime().Equal(current.ModTime()) {
				return
			}
			cancelTranslation(d)
			d.translation = documentTranslation{}
			a.closeNativePreview()
			a.closeEPUB()
			a.closeHTMLPreview()
			if a.pdf != nil {
				a.pdf.Destroy()
				a.pdf = nil
			}
			a.loadDocument(d)

			a.redraw()
		})
	}()
}
