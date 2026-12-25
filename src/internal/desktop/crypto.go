package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"plainmark/internal/cryptoblock"
	"plainmark/internal/preview"
	"plainmark/internal/session"
)

type cryptoKind int

const (
	encryptKind cryptoKind = iota
	decryptKind
)

type cryptoForm struct {
	kind                                           cryptoKind
	doc                                            *Document
	from, to                                       int
	version                                        uint64
	plaintext, payload, password, confirm, message string
}

func (a *App) beginEncrypt() {
	d := a.current()
	if d == nil || a.busy {
		return
	}
	if d.Tab.Mode == session.Preview {
		a.plainStatus("Switch to Edit or Split and select text first")
		return
	}
	sels := d.Code.Selections()
	if len(sels) == 0 || sels[0].Empty() {
		a.plainStatus("Select text to encrypt")
		return
	}
	s := sels[0]
	a.dialogs.crypto = &cryptoForm{kind: encryptKind, doc: d, from: s.Start(), to: s.End(), version: d.Code.Buffer.Version(), plaintext: d.Code.Buffer.Slice(s.Start(), s.End())}
}
func (a *App) submitCrypto() {
	if a.dialogs.crypto == nil || a.busy {
		return
	}
	f := *a.dialogs.crypto
	if f.password == "" {
		a.dialogs.crypto.message = "Password cannot be empty"
		return
	}
	if f.kind == encryptKind && f.password != f.confirm {
		a.dialogs.crypto.message = "Passwords do not match"
		return
	}
	a.async(func() (func(), error) {
		var result string
		var err error
		if f.kind == encryptKind {
			result, err = cryptoblock.Encrypt(f.plaintext, f.password)
		} else {
			result, err = cryptoblock.Decrypt(f.payload, f.password)
		}
		if err != nil {
			return func() {
				if a.dialogs.crypto != nil {
					a.dialogs.crypto.message = err.Error()
				}
			}, nil
		}
		return func() {
			if a.docs[f.doc.Tab] != f.doc {
				a.closeCrypto()
				return
			}
			if f.kind == encryptKind {
				buf := f.doc.Code.Buffer
				if buf.Version() != f.version || buf.Slice(f.from, f.to) != f.plaintext {
					a.dialogs.crypto.message = "Selection changed. Select it again."
					return
				}
				prefix, suffix := "", ""
				if f.from > 0 && buf.Slice(f.from-1, f.from) != "\n" {
					prefix = "\n\n"
				}
				if f.to < buf.Len() && buf.Slice(f.to, f.to+1) != "\n" {
					suffix = "\n\n"
				}
				block := prefix + "```encrypted\n" + strings.TrimSpace(result) + "\n```" + suffix
				buf.Transact(func() { buf.Edit(editor.Edit{Start: f.from, End: f.to, Text: block}) })
				f.doc.Code.Select(f.from+len(block), f.from+len(block))
				f.doc.Tab.Draft = buf.String()
				a.plainStatus("Selection encrypted; save the note to write it to disk")
			} else {
				f.doc.Unlocked[f.payload] = result
				f.doc.unlockRevision++
				a.plainStatus("Encrypted block unlocked")
			}
			a.closeCrypto()
		}, nil
	})
}
func (a *App) closeCrypto() {
	if a.dialogs.crypto != nil {
		a.dialogs.crypto.password = ""
		a.dialogs.crypto.confirm = ""
		a.dialogs.crypto.plaintext = ""
	}
	a.dialogs.crypto = nil
}
func (a *App) encryptedBlock(c *ui.Context, d *Document, payload string) {
	plain, ok := d.Unlocked[payload]
	if !ok {
		if ui.Button(c, a.t("Unlock encrypted block")).Key("unlock:" + payload).Disabled(a.busy).Clicked() {
			a.dialogs.crypto = &cryptoForm{kind: decryptKind, doc: d, payload: payload}
		}
		return
	}
	ui.Column(c).Border(1, c.Theme().Border).Padding(12).Gap(8).Children(func() {
		host := ui.Column(c).Key("unlocked-markdown").FillWidth().MinWidth(0)
		type unlockedPreview struct {
			plain, clean, query, source string
			options                     markdown.Options
		}
		block := ui.Local(host, "preview", func() unlockedPreview {
			clean := preview.Clean(plain)
			return unlockedPreview{plain: plain, clean: clean, source: clean}
		})
		query := ""
		if d.FindOpen {
			query = d.Query
		}
		if block.plain != plain || block.query != query {
			if block.plain != plain {
				block.plain, block.clean = plain, preview.Clean(plain)
			}
			block.query = query
			block.source = preview.Prepare(block.clean, query, -1, nil).Markdown
		}
		// The nested view has its own parser and selection. Outer block hooks
		// use indexes and source locations from the containing note.
		opts := &block.options
		opts.Theme, opts.Extensions = d.MD.Theme, d.MD.Extensions
		opts.Math, opts.InlineMath = d.MD.Math, d.MD.InlineMath
		opts.LoadImage, opts.OnLink = d.MD.LoadImage, d.MD.OnLink
		opts.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) {
			compact := textDiagram(b.Language, b.Code())
			if query != "" || compact {
				a.previewCodeBlock(c, d, b, query != "", compact)
			} else {
				markdown.DefaultCodeBlock(c, b)
			}
		}
		host.Children(func() { markdown.View(c, block.source, opts).FillWidth() })
		if ui.Button(c, a.t("Lock")).Clicked() {
			delete(d.Unlocked, payload)
			d.unlockRevision++
		}
	})
}
func (a *App) cryptoModal(c *ui.Context) {
	f := a.dialogs.crypto
	if f == nil {
		return
	}
	submit := false
	title := "Encrypt selection"
	if f.kind == decryptKind {
		title = "Unlock encrypted block"
	}
	closed := a.modalDialog(c, title, func() {
		if f.kind == encryptKind {
			ui.Text(c, a.t("The password cannot be recovered if you forget it.")).FontSize(16).LineHeight(1.5).TextColor(a.visual(c).secondary)
		}
		password := a.formInput(c, "crypto-password", "Password", &f.password).Password().Disabled(a.busy).AutoFocus()
		submit = password.Submitted()
		if f.kind == encryptKind {
			confirm := a.formInput(c, "crypto-confirm", "Confirm password", &f.confirm).Password().Disabled(a.busy)
			submit = confirm.Submitted() || submit
		}
		if f.message != "" {
			ui.Text(c, a.t(f.message)).FontSize(14).TextColor(c.Theme().Danger)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(9).Margin(20, 0, 0, 0).Children(func() {
			if a.actionButton(c, "Cancel", "crypto-cancel", "").Disabled(a.busy).Clicked() {
				a.closeCrypto()
			}
			label := "Encrypt"
			if f.kind == decryptKind {
				label = "Unlock"
			}
			if a.busy {
				label = "Working…"
			}
			if a.actionButton(c, label, "crypto-submit", "primary").Disabled(a.busy).Clicked() {
				submit = true
			}
		})
	})
	if submit && !a.busy && a.dialogs.crypto != nil {
		a.submitCrypto()
	}
	if closed && !a.busy {
		a.closeCrypto()
	}
}

func (a *App) lockAll() {
	for _, d := range a.docs {
		if len(d.Unlocked) > 0 {
			d.Unlocked = map[string]string{}
			d.unlockRevision++
		}
	}
}
func (a *App) activate(path string) {
	a.cancelReplacementReads()
	if a.session.Active != path {
		a.lockAll()
	}
	a.session.Active = path
}
