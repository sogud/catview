package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	translatekit "github.com/sogud/translate-kit"
)

func TestTranslationButtonInDocumentPane(t *testing.T) {
	for _, tc := range []struct {
		name, path             string
		kind                   documentKind
		editing, show, enabled bool
	}{
		{"Markdown reader", "/fixture.md", kindMarkdown, false, true, true},
		{"Markdown editor", "/fixture.md", kindMarkdown, true, true, false},
		{"plain text editor", "/fixture.txt", kindText, true, true, false},
		{"source code", "/fixture.go", kindText, true, false, false},
		{"PDF", "/fixture.pdf", kindPDF, false, false, false},
		{"EPUB", "/fixture.epub", kindEPUB, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApplication()
			a.resolvedLanguage = "zh-CN"
			a.sidebarVisible = true
			d := &document{
				path: tc.path, kind: tc.kind, editing: tc.editing,
				source: "Synthetic sample", code: &editor.State{Buffer: editor.NewBuffer("Synthetic sample")},
			}
			a.doc, a.tabs = d, []*document{d}
			panel := ui.NewTester(a.documentPane, 360, 480)
			check := func(show, enabled bool) {
				t.Helper()
				panel.Frame()
				btn, found := panel.AccessByRole(ui.RoleButton, "翻译文档")
				if found != show || found && (btn.Disabled == enabled || btn.Offscreen) {
					t.Fatalf("translation button found=%v disabled=%v offscreen=%v; want visible=%v enabled=%v", found, btn.Disabled, btn.Offscreen, show, enabled)
				}
			}
			check(tc.show, tc.enabled)
			if tc.path == "/fixture.txt" {
				if err := panel.Click("结束编辑"); err != nil {
					t.Fatal(err)
				}
				check(true, true)
			}
			if tc.kind == kindMarkdown && !tc.editing {
				d.translation.confirming = true
				a.redraw()
				check(true, false)
				d.translation.confirming = false
				d.translation.busy = true
				a.redraw()
				panel.Frame()
				if btn, found := panel.AccessByRole(ui.RoleButton, "取消翻译"); !found || btn.Disabled {
					t.Fatal("missing cancel button")
				}
				if err := panel.Click("取消翻译"); err != nil {
					t.Fatal(err)
				}
				check(true, true)
				d.code.Buffer.Set("unsaved")
				a.redraw()
				check(true, false)
				d.code.Buffer.Reset(d.source)
				a.redraw()
				check(true, true)
			}
		})
	}
}

func TestTranslationControlTogglesExistingResultWithoutSending(t *testing.T) {
	a := newApplication()
	a.resolvedLanguage = "zh-CN"
	a.sidebarVisible = true
	d := &document{path: "/fixture.md", kind: kindMarkdown, source: "# Original"}
	d.translation = documentTranslation{
		text: "# 译文", revision: translationRevision(d), configuration: translationSettingsRevision,
		mode: translationParallel, lastMode: translationParallel,
	}
	a.doc, a.tabs = d, []*document{d}
	panel := ui.NewTester(a.documentPane, 360, 480)
	if err := panel.Click("看原文"); err != nil {
		t.Fatal(err)
	}
	if d.translation.mode != translationOriginal {
		t.Fatalf("mode = %d, expected original", d.translation.mode)
	}
	panel.Frame()
	if err := panel.Click("看译文"); err != nil {
		t.Fatal(err)
	}
	if d.translation.mode != translationParallel || d.translation.confirming || d.translation.busy || a.translator != nil {
		t.Fatal("returning to the translated view should reuse the result without a provider request")
	}
}

func TestBilingualMarkdownPreservesStructure(t *testing.T) {
	original := "# Title\n\nOriginal [link](https://example.test).\n\n```go\ncode()\n```\n\n- One\n- Two\n\n| A | B |\n| --- | --- |\n| C | D |\n"
	target := "# 标题\n\n原文 [链接](https://example.test)。\n\n```go\ncode()\n```\n\n- 一\n- 二\n\n| 甲 | 乙 |\n| --- | --- |\n| 丙 | 丁 |\n"
	paired, ok := bilingualMarkdown(original, target)
	if !ok || strings.Count(paired, "code()") != 1 ||
		strings.Index(paired, "标题") > strings.Index(paired, "Original") ||
		!strings.Contains(paired, "[链接](https://example.test)") ||
		!strings.Contains(paired, "| 丙 | 丁 |") {
		t.Fatalf("invalid paired document: %t, %q", ok, paired)
	}
	if _, ok := bilingualMarkdown(original, "not a matching document"); ok {
		t.Fatal("structurally mismatched translation should fall back to complete documents")
	}
}

func TestTranslationModelListAndLabel(t *testing.T) {
	models := translationModels(" model-a,model-b\nmodel-a, ,", "old-model")
	if !reflect.DeepEqual(models, []string{"model-a", "model-b", "old-model"}) {
		t.Fatalf("models = %v", models)
	}
	s := translationSettings{Provider: "ai", Endpoint: "https://example.test/v1/path", Key: "DO-NOT-SHOW", Model: models[1], Target: "zh-CN"}
	if got := s.label(); got != "ai · example.test · model-b → zh-CN" || s.config().Model != "model-b" {
		t.Fatalf("selected model was not used or label unsafe: %q", got)
	}
}

func TestTranslationExportNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original.md")
	if err := os.WriteFile(original, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias.md")
	if err := os.Symlink(original, alias); err != nil {
		t.Fatal(err)
	}
	for _, destination := range []string{original, alias} {
		if err := writeNewTranslationFile(destination, "translated"); !os.IsExist(err) {
			t.Fatalf("overwriting %q returned %v", destination, err)
		}
	}
	separate := filepath.Join(dir, "original.zh-CN.md")
	if err := writeNewTranslationFile(separate, "translated"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(separate)
	src, _ := os.ReadFile(original)
	if string(got) != "translated" || string(src) != "original" {
		t.Fatalf("export = %q, original = %q", got, src)
	}
}

func TestTranslationModelPickerPersistsSelection(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	oldRevision := translationSettingsRevision
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathUserData, "")
		translationSettingsRevision = oldRevision
	})
	a := newApplication()
	a.resolvedLanguage = "zh-CN"
	a.translationConfig = translationSettings{
		Provider: "ai", Target: "zh-CN", Endpoint: "http://127.0.0.1:9999/v1",
		Model: "model-a", Models: []string{"model-a", "model-b"},
	}
	panel := ui.NewTester(a.translationSettingsView, 630, 570)
	if err := panel.Click("model-a"); err != nil {
		t.Fatal(err)
	}
	if err := panel.Click("model-b"); err != nil {
		t.Fatal(err)
	}
	if a.translationConfig.Model != "model-a" {
		t.Fatal("changing a draft model took effect before Save")
	}
	if err := panel.Click("保存"); err != nil {
		t.Fatal(err)
	}
	a.loadTranslationSettings()
	if a.translationConfig.Model != "model-b" || !reflect.DeepEqual(a.translationConfig.Models, []string{"model-a", "model-b"}) {
		t.Fatalf("stored model selection not restored: %q / %v", a.translationConfig.Model, a.translationConfig.Models)
	}
}

func TestSelectedTranslationModelReachesLoopbackProvider(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var in struct {
			Model    string
			Messages []struct{ Content string }
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&in) != nil ||
			in.Model != "model-b" || len(in.Messages) != 2 || !strings.Contains(in.Messages[1].Content, "Synthetic sample") {
			t.Error("unexpected mock provider request")
			http.Error(w, "bad synthetic request", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{
				"role": "assistant", "content": `{"translations":["样本文本"]}`,
			}}},
		})
	}))
	defer server.Close()
	s := translationSettings{Provider: "ai", Target: "zh-CN", Endpoint: server.URL + "/v1", Model: "model-b", Models: []string{"model-a", "model-b"}}
	out, err := translatekit.New(translatekit.Options{}).Translate(context.Background(), translatekit.Request{
		Config: s.config(), Text: "Synthetic sample", Revision: "mock",
	})
	if err != nil || out.Text != "样本文本" || requests.Load() != 1 {
		t.Fatalf("mock translation returned %q, %v, requests = %d", out.Text, err, requests.Load())
	}
}
