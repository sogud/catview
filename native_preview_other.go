//go:build !darwin

package main

type nativePreview struct{}

func (a *application) openNativePreview(d *document) {
	d.previewError = "System preview requires macOS."
}
func (a *application) nativePreviewView()  {}
func (a *application) closeNativePreview() {}
