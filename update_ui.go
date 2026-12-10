package main

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *application) updateStatus() string {
	switch a.updates.phase {
	case "checking":
		return a.tr("Checking for updates…")
	case "downloading":
		return a.tr("Downloading update…")
	case "installing":
		return a.tr("Installing update…")
	case "ready":
		return a.tr("Update ready to install")
	case "available":
		return a.tr("An update is available")
	case "current":
		return a.tr("You’re up to date")
	case "error":
		return a.tr("Could not check for updates")
	}
	return a.tr("Software update")
}

func (a *application) showUpdateWindow() {
	if updateOwner != nil && updateOwner != a {
		updateOwner.showUpdateWindow()
		return
	}
	u := a.updates
	if u.window != nil && !u.window.IsDestroyed() {
		u.window.Show()
		u.window.Focus()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: a.tr("Software update"), Width: 460, Height: 300,
		MinWidth: 420, MinHeight: 280, DisableMaximize: true,
		Content: ui.View(a.updateView),
	})
	u.window = win
	win.OnClose(func(e *mygo.CloseEvent) {
		if u.phase == "installing" {
			e.PreventDefault()
		}
	})
	win.OnClosed(func() {
		if u.window == win {
			u.window = nil
		}
	})
}

func (a *application) updateView() {
	u := a.updates
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(14), s.Align(s.Stretch)).Children(func() {
		ui.Dynamic(func() {
			a.uiRevision.Get()
			ui.Text(a.updateStatus()).Style(s.FontSize(17), s.FontWeight(s.Bold))
			version := "CatView " + releaseVersion
			if u.update != nil {
				version += " → " + u.update.Version
			}
			ui.Text(version).Style(s.TextColor(s.Palette.TextMuted))

			if u.busy {
				progress := float64(-1)
				if u.phase == "downloading" && u.total > 0 {
					progress = float64(u.downloaded) / float64(u.total)
				}
				ui.ProgressBar(progress).Style(s.Width(s.Fill))
				if u.phase == "downloading" {
					ui.Textf("%.1f / %.1f MB", float64(u.downloaded)/1e6, float64(u.total)/1e6).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
			}
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					if u.phase == "ready" {
						ui.Text(a.tr("The update is downloaded and verified. Install when you are ready."))
					}

					if u.detail != "" {
						ui.Text(u.detail).Style(s.TextColor(s.Palette.Danger))
					}

					if u.update != nil && u.update.Notes != "" {
						ui.Text(u.update.Notes).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Justify(s.End)).Children(func() {
				switch u.phase {
				case "ready":
					ui.Button(a.tr("Later")).Style(s.MinWidth(76)).OnClick(func() {
						u.window.Close()
					})
					ui.Button(a.tr("Install and Restart")).Style(s.MinWidth(120)).OnClick(func() {
						a.installUpdate()
					})
				case "available":
					ui.Button(a.tr("Later")).Style(s.MinWidth(76)).OnClick(func() {
						u.window.Close()
					})
					ui.Button(a.tr("Download update")).Style(s.MinWidth(110)).OnClick(func() {
						a.downloadUpdate()
					})
				case "checking", "downloading":

					ui.Button(a.tr("Cancel")).Style(s.MinWidth(76)).OnClick(func() {
						if u.cancel != nil {
							u.cancel()
						}
					})
				case "installing":
					ui.Button(a.tr("Install and Restart")).Disabled(true)
				case "error":
					ui.Button(a.tr("Open download page")).OnClick(func() {
						_ = mygo.Shell.OpenExternal(releasePage)
					})
					ui.Button(a.tr("Retry")).Style(s.MinWidth(76)).OnClick(func() {
						a.beginUpdateCheck()
					})
				default:
					ui.Button(a.tr("OK")).Style(s.MinWidth(76)).OnClick(func() {
						u.window.Close()
					})
				}
			})
		})
	})
}

func (a *application) updateSettings() {
	u := a.updates
	ui.Column().Style(s.Gap(16)).Children(func() {
		ui.Text("CatView " + releaseVersion).Style(s.FontWeight(s.Bold))

		automaticChecks := ui.NewSignal(u.prefs.AutomaticChecks)
		ui.Checkbox(automaticChecks, a.tr("Automatically check for updates")).OnChange(func() {
			u.prefs.AutomaticChecks = automaticChecks.Peek()
			a.storeUpdatePreferences()
			if u.prefs.AutomaticChecks {
				a.beginUpdateCheck()
			}
		})

		automaticDownloads := ui.NewSignal(u.prefs.AutomaticDownloads)
		ui.Checkbox(automaticDownloads, a.tr("Automatically download updates")).OnChange(func() {
			u.prefs.AutomaticDownloads = automaticDownloads.Peek()
			a.storeUpdatePreferences()
			if !u.prefs.AutomaticDownloads && u.phase == "downloading" && u.cancel != nil {
				u.cancel()
			} else if u.prefs.AutomaticDownloads && u.phase == "available" {
				a.downloadUpdate()
			}
		})

		automaticInstalls := ui.NewSignal(u.prefs.AutomaticInstalls)
		ui.Checkbox(automaticInstalls, a.tr("Install stable updates automatically when idle")).OnChange(func() {
			u.prefs.AutomaticInstalls = automaticInstalls.Peek()
			u.idleSince = time.Time{}
			u.prefs.LastAutomaticAttempt = ""
			a.storeUpdatePreferences()
		})
		ui.Text(a.tr("Automatic installation waits five minutes in the background with all documents and dialogs closed. Failures require manual retry.")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

		if !u.prefs.LastChecked.IsZero() {
			ui.Text(a.tr("Last checked")+": "+u.prefs.LastChecked.Local().Format("2006-01-02 15:04")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		label := a.tr("Check for updates…")
		if u.busy || u.phase == "ready" || u.phase == "available" {
			label = a.updateStatus()
		}
		ui.Button(label).Style(s.AlignSelf(s.Start)).OnClick(func() {
			a.checkForUpdates()
		})
	})
}

func (a *application) updateNotice(c *ui.Context) {
	u := a.updates
	if u.notice {
		u.notice = false
		action, perform := a.tr("View update"), a.showUpdateWindow
		if u.phase == "ready" {
			action, perform = a.tr("Install and Restart"), a.installUpdate
		}
		c.AddToast(ui.Toast{ID: "catview.update", Title: a.updateStatus(), Timeout: 12 * time.Second,
			Action: action, OnAction: perform})
	}
	if a.menu == nil {
		return
	}
	if item := a.menu.ItemByID("updates"); item != nil {
		label := a.tr("Check for updates…")
		if u.busy || u.phase == "ready" || u.phase == "available" {
			label = a.updateStatus()
		}
		if item.Label != label {
			item.SetLabel(label)
		}
	}
}
