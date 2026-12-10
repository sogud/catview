package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	translatekit "github.com/sogud/translate-kit"
)

// Credentials stay in CatView's local application data; never in Keychain.
type translationSettings struct {
	Provider string   `json:"provider"`
	Target   string   `json:"target"`
	Endpoint string   `json:"endpoint"`
	Model    string   `json:"model"`
	Key      string   `json:"api_key,omitempty"`
	Models   []string `json:"models,omitempty"`
	Display  string   `json:"display,omitempty"`
}

var translationSettingsRevision uint64

const (
	translationOriginal = iota
	translationOnly
	translationParallel
)

func translationModels(text string, active string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, name := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		name = strings.TrimSpace(name)
		if name != "" && !seen[name] {
			out = append(out, name)
			seen[name] = true
		}
	}
	if active != "" && !seen[active] {
		out = append(out, active)
	}
	return out
}

func (s translationSettings) displayMode() int {
	if s.Display == "translation" {
		return translationOnly
	}
	return translationParallel
}

func (s translationSettings) label() string {
	name := s.Provider
	if s.Provider == "ai" || s.Provider == "libretranslate" {
		if u, err := url.Parse(s.Endpoint); err == nil && u.Host != "" {
			name += " · " + u.Host
		}
	}
	if s.Provider == "ai" && s.Model != "" {
		name += " · " + s.Model
	}
	return name + " → " + s.Target
}

func (s translationSettings) config() translatekit.Config {
	return translatekit.Config{Provider: s.Provider, TargetLanguage: s.Target, BaseURL: s.Endpoint, LibreURL: s.Endpoint, Model: s.Model}
}
func (a *application) translationSettingsPath() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "translation.json")
}
func (a *application) loadTranslationSettings() {
	a.translationConfig = translationSettings{Provider: "ai", Target: "zh-CN"}
	path := a.translationSettingsPath()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64*1024 {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var settings translationSettings
	if json.Unmarshal(data, &settings) == nil {
		a.translationConfig = settings
	}
}
func (a *application) saveTranslationSettings(s translationSettings) bool {
	s.Model = strings.TrimSpace(s.Model)
	s.Models = translationModels(strings.Join(s.Models, "\n"), s.Model)
	if len(s.Models) > 32 {
		a.translationNotice = a.tr("Save up to 32 translation models.")
		return false
	}
	if s.Provider == "ai" && s.Model == "" && len(s.Models) > 0 {
		s.Model = s.Models[0]
	}
	if err := translatekit.Validate(s.config()); err != nil {
		a.translationNotice = err.Error()
		return false
	}
	path := a.translationSettingsPath()
	if path == "" {
		a.translationNotice = a.tr("Could not save settings")
		return false
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		a.translationNotice = a.tr("Could not save settings")
		return false
	} else if err != nil && !os.IsNotExist(err) {
		a.translationNotice = a.tr("Could not save settings")
		return false
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		a.translationNotice = a.tr("Could not save settings")
		return false
	}
	// CreateTemp uses 0600. Rename avoids a partially written key file.
	file, err := os.CreateTemp(filepath.Dir(path), ".translation-*")
	if err != nil {
		a.translationNotice = a.tr("Could not save settings")
		return false
	}
	name := file.Name()
	defer os.Remove(name)
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		a.translationNotice = a.tr("Could not save settings")
		return false
	}
	changed := a.translationConfig.config() != s.config() || a.translationConfig.Key != s.Key
	if changed {
		translationSettingsRevision++
	}
	a.translationConfig = s
	for _, reader := range readerWindows {
		reader.translationConfig = s
		if changed {
			for _, d := range reader.tabs {
				clearTranslation(d)
			}
		}
		reader.installMenu()
		reader.redraw()
	}
	a.translationNotice = a.tr("Saved locally")
	return true
}
func (a *application) translationSettingsView() {
	draft := a.translationConfig
	provider := ui.NewSignal(draft.Provider)
	modelList := ui.NewSignal(strings.Join(translationModels(strings.Join(draft.Models, "\n"), draft.Model), ", "))
	activeModel := ui.NewSignal(draft.Model)
	testBusy := ui.NewSignal(false)
	display := 0
	if draft.displayMode() == translationOnly {
		display = 1
	}
	choice := ui.NewSignal(display)
	ui.Form(func() {
		ui.Field(a.tr("Provider"), func() {
			ui.Select(provider, []string{"ai", "google", "google-cloud", "youdao", "libretranslate"}).
				Style(style.Width(240)).Label(a.tr("Provider"))
		})
		ui.Field(a.tr("Target language"), func() {
			value := ui.NewSignal(draft.Target)
			ui.Select(value, []string{"zh-CN", "zh-TW", "en", "ja", "ko", "fr", "de", "es", "pt", "ru"}).
				Style(style.Width(240)).Label(a.tr("Target language")).OnChange(func() { draft.Target = value.Peek() })
		})
		ui.Field(a.tr("Translation display"), func() {
			ui.Segmented(choice, a.tr("Bilingual"), a.tr("Translated")).Label(a.tr("Translation display"))
		})
		ui.DynamicOn(provider.Get, func(name string) {
			if name == "ai" || name == "libretranslate" {
				ui.Field(a.tr("Endpoint"), func() {
					value := ui.NewSignal(draft.Endpoint)
					ui.TextInput(value).Label(a.tr("Endpoint")).OnChange(func() { draft.Endpoint = value.Peek() })
				})
			}
			if name == "ai" {
				ui.Field(a.tr("Translation models"), func() {
					ui.TextInput(modelList).Label(a.tr("Translation models")).OnChange(func() {
						options := translationModels(modelList.Peek(), "")
						if len(options) > 0 && !containsTranslationModel(options, activeModel.Peek()) {
							activeModel.Set(options[0])
						}
					})
					ui.Text(a.tr("Separate model names with commas.")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
				ui.DynamicOn(modelList.Get, func(text string) {
					options := translationModels(text, "")
					if len(options) == 0 {
						return
					}
					ui.Field(a.tr("Active model"), func() {
						ui.Select(activeModel, options).Style(style.Width(240)).Label(a.tr("Active model"))
					})
				})
			}
			if name == "ai" || name == "libretranslate" || name == "google-cloud" {
				ui.Field(a.tr("API key"), func() {
					value := ui.NewSignal(draft.Key)
					ui.TextInput(value).Password(true).Label(a.tr("API key")).OnChange(func() { draft.Key = value.Peek() })
				})
			}
		})
	})
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Text(a.tr("Only explicit translation sends text to the selected provider. Google and Youdao web services are unofficial.")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Text(a.tr("Keys are saved locally as plain text with user-only file permissions, not in Keychain.")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	})
	save := func(test bool) {
		draft.Provider = provider.Peek()
		draft.Models = translationModels(modelList.Peek(), "")
		draft.Model = activeModel.Peek()
		if !containsTranslationModel(draft.Models, draft.Model) {
			draft.Model = ""
		}
		draft.Display = "bilingual"
		if choice.Peek() == 1 {
			draft.Display = "translation"
		}
		if a.saveTranslationSettings(draft) && test {
			testBusy.Set(true)
			a.translationNotice = a.tr("Testing translation connection…")
			win, settings := a.settings, a.translationConfig
			go func() {
				defer func() { win.Update(func() { testBusy.Set(false); a.redraw() }) }()
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_, err := translatekit.New(translatekit.Options{}).Translate(ctx, translatekit.Request{
					Config: settings.config(), APIKey: settings.Key, Text: "Hello.", Revision: "connection-probe",
				})
				win.Update(func() {
					a.translationNotice = a.tr("Translation connection works.")
					if err != nil {
						a.translationNotice = a.tr("Translation connection failed. Check the provider settings.")
					}
				})
			}()
		}
		a.redraw()
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(func() string { a.uiRevision.Get(); return a.translationNotice }).Style(style.Grow(1), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.DynamicOn(testBusy.Get, func(busy bool) {
			ui.Button(a.tr("Save")).Disabled(busy).OnClick(func() { save(false) })
			ui.Button(a.tr("Save and test connection")).Disabled(busy).OnClick(func() { save(true) }).Tooltip(a.tr("Sends only the fixed sample “Hello.”"))
		})
	})
}

func containsTranslationModel(options []string, model string) bool {
	for _, name := range options {
		if name == model {
			return true
		}
	}
	return false
}
