package main

import (
	_ "embed"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/mark.svg
var welcomeMarkSource string

// Reuse the app's existing cat mark as a quiet monochrome watermark.
var welcomeMark = ui.MustParseSVG([]byte(strings.NewReplacer(
	"#E7D4BD", "currentColor", "#F1CDBD", "currentColor", "#252C39", "currentColor",
).Replace(welcomeMarkSource)))

func (a *application) welcomeView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(28)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(320), s.Align(s.Center), s.Gap(28)).Children(func() {
			ui.Icon(welcomeMark).Style(s.FontSize(154), s.TextColor(s.Palette.TextMuted), s.Opacity(0.28))
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				a.welcomeAction(a.tr("Open file…"), []string{"⌘", "O"}, false)
				a.welcomeAction(a.tr("Open folder…"), []string{"⇧", "⌘", "O"}, true)
			})
		})
	})
}

func (a *application) welcomeAction(label string, shortcut []string, folder bool) {
	button := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(42), s.Padding(8, 12), s.Radius(7)).Label(label).Disabled(a.fileOperation)
	text := s.Palette.TextMuted
	button.Style(s.Hover(s.Background(s.Palette.SurfaceHover)), s.FocusVisible(s.Background(s.Palette.SurfaceHover)))
	button.Children(func() {
		ui.Text(label).Style(s.FontSize(14), s.TextColor(text), s.Grow(1), s.SingleLine(true))
		ui.Row().Style(s.Gap(4)).Children(func() {
			for _, key := range shortcut {
				ui.Box().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Text(key).Style(s.FontSize(12), s.TextColor(text))
				})
			}
		})
	})
	button.OnClick(func() {
		a.choose(folder)
	})
}
