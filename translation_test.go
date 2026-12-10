package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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
				check(true, false)
				d.translation.busy = false
				a.redraw()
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
