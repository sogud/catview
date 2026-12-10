package main

import (
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Settings uses a separate native macOS window. The reading window remains
// unchanged: one file tree and one content surface.
func (a *application) showSettings() {
	if a.settings != nil && !a.settings.IsDestroyed() {
		a.settings.Show()
		a.settings.Focus()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: a.tr("Settings"), Width: 620, Height: 520,
		TitleBarStyle: mygo.TitleBarHidden,
		MinWidth:      540, MinHeight: 480,
		StateKey: "settings",
		Content:  ui.View(a.settingsView),
	})
	a.settings = win
	win.OnFocus(func() { activeReader = a; a.installMenu() })
	win.OnClosed(func() {
		if a.settings == win {
			a.settings = nil
			a.settingsTabSelection = nil
		}
	})
}

func (a *application) showTranslationSettings() {
	a.settingsTab = 2
	if a.settingsTabSelection != nil {
		a.settingsTabSelection.Set(2)
	}
	a.showSettings()
}

func (a *application) settingsChanged() {
	a.storePreferences()
	a.refreshAppearance()
}

func (a *application) refreshAppearance() {
	a.applySystemAppearance()
	if a.win != nil {
		a.win.SetVibrancy(a.sidebarMaterial())

		a.redraw()
	}
	a.epubSetFont()
	a.epubSetFamilies()
	a.epubSetTheme()
	a.epubSetLayout()
	a.epubSetAccent()
	a.updateHTMLPreview()
	for _, view := range []*mygo.WebView{a.htmlView, a.epubView, a.pdf} {
		if view != nil {
			_ = view.SetBackgroundColor(a.webBackground())
		}
	}
}

func settingsWindowTheme(dark bool) *ui.Theme {
	t := *ui.LightTheme()
	if dark {
		t = *ui.DarkTheme()
	}
	t.Spacing = 3
	if t.Dark {
		t.Background, t.Surface = s.Hex("#252525"), s.Hex("#303030")
		t.Border, t.Accent = s.Hex("#474747"), s.Hex("#0A84FF")
	} else {
		t.Background, t.Surface = s.Hex("#F5F5F5"), s.Hex("#FFFFFF")
		t.Border, t.Accent = s.Hex("#DCDCDC"), s.Hex("#007AFF")
	}
	return &t

}

func (a *application) settingsView() {
	c := ui.Current()
	c.SetThemes(settingsWindowTheme(false), settingsWindowTheme(true))

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Height(func() float32 { return max(float32(28), c.TitleBar().Get().Height) }), s.Width(s.Fill)).DragWindow()
		selectedTab := ui.NewSignal(a.settingsTab)
		a.settingsTabSelection = selectedTab
		ui.DynamicOn(func() string { a.uiRevision.Get(); return a.language }, func(string) { a.settingsNavigation(selectedTab) })
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(620), s.AlignSelf(s.Center), s.Padding(24, 32), s.Gap(24)).Children(func() {
				type page struct {
					tab                                         int
					language, colorTheme, readingFont, codeFont string
					mode, accent, icons, codeTheme, width       int
					dark                                        bool
				}
				ui.DynamicOn(func() page {
					a.uiRevision.Get()
					p := page{tab: selectedTab.Get(), language: a.language, dark: c.Theme().Dark}
					if p.tab == 0 {
						p.colorTheme, p.mode, p.accent, p.icons = a.colorTheme, a.themeMode, a.accentIndex, a.fileIconStyle
					}
					if p.tab == 1 {
						p.readingFont, p.codeFont, p.codeTheme, p.width = a.readingFont, a.codeFont, a.markdownCodeMode, a.readingWidth
					}
					return p
				}, func(p page) {
					switch p.tab {
					case 0:
						a.appearanceSettings()
					case 1:
						a.readingSettings()
					case 2:
						a.translationSettingsView()
					case 3:
						ui.Dynamic(func() { a.uiRevision.Get(); a.updateSettings() })
					}

					if a.preferencesError != "" {
						ui.Text(a.preferencesError).Style(s.TextColor(s.Palette.Danger))
					}
				})
			})
		})
	})
}

var settingsGlyphs = []*ui.SVG{
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8"/><path d="M12 4v16"/><path d="M12 4a8 8 0 0 1 0 16z" fill="currentColor" stroke="none"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5h12M9 5v15M5 20h8M15 11h7M18.5 11v9M16 20h5"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18M5 6h14M5 18h14"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 7a9 9 0 0 0-15-2L2 8m0-5v5h5M4 17a9 9 0 0 0 15 2l3-3m0 5v-5h-5"/></svg>`)),
}

func (a *application) settingsNavigation(selected *ui.Signal[int]) {
	ui.Row().Style(s.Padding(8, 24, 12, 24), s.Justify(s.Center)).Children(func() {
		labels := []string{a.tr("Appearance"), a.tr("Reading"), a.tr("Translation"), a.tr("Updates")}

		tabs := ui.TabsBase(selected)

		tabs.List.Style(s.Gap(6)).Label(a.tr("Settings")).OnChange(func() { a.settingsTab = selected.Peek() }).Children(func() {
			for i, label := range labels {
				tab := tabs.Tab().Style(s.MinWidth(72), s.Height(62), s.Padding(6, 12), s.Radius(8),
					s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
						if i == selected.Get() {
							return s.Of(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
						}
						return s.Background(s.Transparent)
					})).Label(label)
				color := func() s.Color {
					if i == selected.Get() {
						return s.Palette.Accent
					}
					return s.Palette.TextMuted
				}
				tab.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
						ui.Icon(settingsGlyphs[i]).Style(s.FontSize(26), s.TextColor(color))
						ui.Text(label).Style(s.FontSize(12), s.TextColor(color))
					})
				})
			}
		})
	})
}

func (a *application) appearanceSettings() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Form(func() {
		ui.Field(a.tr("Appearance"), func() {
			choice := ui.NewSignal(a.themeMode)
			ui.Segmented(choice, a.tr("System"), a.tr("Light"), a.tr("Dark")).Style(s.AlignSelf(s.Start)).Label(a.tr("Appearance")).OnChange(func() {
				a.themeMode = choice.Peek()
				a.settingsChanged()
			})
		})
		ui.Field(a.tr("Color theme"), func() {
			selected := a.tr(a.selectedTheme().name)
			var names []string
			for _, theme := range colorThemes {
				names = append(names, a.tr(theme.name))
			}

			choice := ui.NewSignal(selected)
			ui.Select(choice, names).Style(s.Width(240), s.AlignSelf(s.Start)).Label(a.tr("Color theme")).OnChange(func() {
				selected = choice.Peek()
				for _, theme := range colorThemes {
					if a.tr(theme.name) == selected {
						a.colorTheme = theme.id
						a.accentIndex = theme.accent
						break
					}
				}
				a.settingsChanged()
			})
		})
		ui.Field(a.tr("Accent color"), func() {
			accent := ui.NewSignal(a.accentIndex)
			picker := ui.SegmentedBase(accent)

			picker.Group.Style(s.Align(s.Center), s.Gap(5)).Label(a.tr("Accent color")).Children(func() {
				for i, palette := range accentPalettes {
					chip := picker.Segment().Style(s.Width(34), s.Height(34), s.Padding(4), s.Align(s.Center), s.Justify(s.Center), s.Radius(17)).Label(a.tr(palette.name)).Tooltip(a.tr(palette.name))
					chip.Children(func() {
						ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex(palette.swatch))).Children(func() {
							if i == a.accentIndex {
								color := s.Hex("#FFFFFF")
								if i == 4 || i == 7 {
									color = s.Hex("#1D1D1F")
								}
								ui.Text("✓").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(color))
							}
						})
					})
				}
			})

			picker.Group.OnChange(func() { a.accentIndex = accent.Peek(); a.settingsChanged() })
		})
		a.languageSettings()
		ui.Field(a.tr("File icons"), func() {
			choice := ui.NewSignal(a.fileIconStyle)
			ui.Segmented(choice, a.tr("System"), "Material").Style(s.AlignSelf(s.Start)).Label(a.tr("File icons")).OnChange(func() {
				a.fileIconStyle = choice.Peek()
				a.systemIcons = nil
				a.settingsChanged()
			})
		})
	})
	// Reading colors are confined to this live sample.
	t = a.theme()
	ui.Row().Style(s.Height(96), s.Width(s.Fill), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).Children(func() {
		ui.Column().Style(s.Width(150), s.Height(s.Fill), s.Padding(12), s.Gap(6), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text("CatView").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Text("README.md").Style(s.FontSize(12), s.Width(s.Fill), s.Padding(5, 7), s.Radius(4), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
		})
		ui.Column().Style(s.Grow(1), s.Padding(14, 18), s.Gap(6)).Children(func() {
			ui.Text(a.tr("Open and read.")).Style(s.FontWeight(s.Bold))
			ui.Text(a.tr("Theme preview")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

			ui.Text(a.tr("Link")).Style(s.FontSize(12), s.TextColor(a.linkColor(t.Dark)))
		})
	})
}

func (a *application) readingSettings() {
	a.fontSettings()
	ui.Form(func() {
		ui.Field(a.tr("Code block theme"), func() {
			choice := ui.NewSignal(a.markdownCodeMode)
			ui.Segmented(choice, a.tr("Follow reading theme"), a.tr("Light"), a.tr("Dark")).Style(s.AlignSelf(s.Start)).Label(a.tr("Code block theme")).OnChange(func() {
				a.markdownCodeMode = choice.Peek()
				a.settingsChanged()
			})
		})
		ui.Field(a.tr("Font size"), func() {
			fontSize := float64(a.fontSize)
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				value := ui.NewSignal(fontSize)
				ui.StepSlider(value, float64(minReadingFontSize), float64(maxReadingFontSize), 1).Label(a.tr("Font size")).Style(s.Grow(1)).OnChange(func() {
					fontSize = value.Peek()
					a.fontSize = float32(fontSize)
					a.settingsChanged()
				})
				ui.Text(func() string { a.uiRevision.Get(); return fmt.Sprintf("%.0f", a.fontSize) }).Style(s.Width(36), s.TextAlign(s.End))
			})
		})
		ui.Field(a.tr("Line spacing"), func() {
			spacing := float64(a.lineHeight)
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				value := ui.NewSignal(spacing)
				ui.StepSlider(value, 1.4, 2.0, 0.05).Label(a.tr("Line spacing")).Style(s.Grow(1)).OnChange(func() {
					spacing = value.Peek()
					a.lineHeight = float32(spacing)
					a.settingsChanged()
				})
				ui.Text(func() string { a.uiRevision.Get(); return fmt.Sprintf("%.2f", a.lineHeight) }).Style(s.Width(36), s.TextAlign(s.End))
			})
		})
		ui.Field(a.tr("Text width"), func() {
			choice := ui.NewSignal(a.readingWidth)
			ui.Segmented(choice, a.tr("Standard"), a.tr("Wide")).Style(s.AlignSelf(s.Start)).Label(a.tr("Text width")).OnChange(func() {
				a.readingWidth = choice.Peek()
				a.settingsChanged()
			})
		})
	})
	t := a.theme()

	ui.Column().Style(s.Width(s.Fill), s.Padding(18), s.Gap(func() float32 { a.uiRevision.Get(); return a.fontSize * (a.lineHeight - 1) }), s.Background(t.Background), s.TextColor(t.Text), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(6)).Children(func() {
		ui.Text(a.tr("Open and read.")).Style(s.Font(a.readingFont), s.FontSize(func() float32 { a.uiRevision.Get(); return a.fontSize }), s.FontWeight(s.Bold))

		ui.Text(a.tr("Reading preview")).Style(s.Font(a.readingFont), s.FontSize(func() float32 { a.uiRevision.Get(); return a.fontSize }), s.TextColor(t.TextMuted))
	})
}

func (a *application) preferredTextWidth() float32 {
	if a.readingWidth == 1 {
		return 1000
	}
	return 800
}
