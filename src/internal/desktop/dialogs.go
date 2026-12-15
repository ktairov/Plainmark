package desktop

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"plainmark/internal/session"
	"plainmark/internal/settings"
	"plainmark/internal/workspace"
)

type pendingAction struct {
	paths  []string
	action func()
}

// formOperation names the path dialog: create, rename, or move.
type formOperation int

const (
	formNote formOperation = iota
	formFolder
	formRename
	formMove
)

// title is the dialog heading for the operation.
func (op formOperation) title() string {
	switch op {
	case formFolder:
		return "New folder"
	case formRename:
		return "Rename"
	case formMove:
		return "Move"
	}
	return "New note"
}

type pathForm struct {
	operation formOperation
	path      string
	value     string
}
type pendingDeletion struct {
	workspace.TrashInfo
	store *workspace.Workspace
}

// dialogState groups the modal dialogs and the context popup.
type dialogState struct {
	pending             *pendingAction
	form                *pathForm
	deleting            *pendingDeletion
	crypto              *cryptoForm
	settingsOpen        bool
	settingsSection     string
	settingsPreviewMode string
	beforePreferences   settings.Preferences
	popup               *popupState
	popupReturnID       string
}

func (d *dialogState) modalOpen() bool {
	return d.pending != nil || d.form != nil || d.deleting != nil || d.crypto != nil || d.settingsOpen
}

func (a *App) modals(c *ui.Context) {
	s := a.visual(c)
	if p := a.dialogs.pending; p != nil {
		if a.modalDialog(c, "Unsaved changes", func() {
			ui.Text(c, a.t("Save changed notes before continuing?")).FontSize(16).LineHeight(1.5).TextColor(s.secondary)
			ui.Row(c).Wrap().FillWidth().Justify(ui.End).Gap(9).Margin(20, 0, 0, 0).Children(func() {
				if a.actionButton(c, "Cancel", "cancel-unsaved", "").Disabled(a.busy).Clicked() {
					a.dialogs.pending = nil
				}
				if a.actionButton(c, "Discard", "discard-unsaved", "").Disabled(a.busy).Clicked() {
					a.dialogs.pending = nil
					p.action()
				}
				if a.actionButton(c, "Save all", "save-unsaved", "primary").Disabled(a.busy).Clicked() {
					a.saveGuard(p)
				}
			})
		}) && !a.busy {
			a.dialogs.pending = nil
		}
	}
	if f := a.dialogs.form; f != nil {
		title := f.operation.title()
		submit := false
		closed := a.modalDialog(c, title, func() {
			if f.operation == formMove {
				ui.Text(c, a.t("Destination folder")).FontSize(13).TextColor(s.muted)
				options := []selectOption{{id: "", label: "/"}}
				for _, dir := range a.snapshot.Folders {
					if !session.Under(dir.Path, f.path) {
						options = append(options, selectOption{id: dir.Path, label: dir.Path})
					}
				}
				a.selectControl(c, "path-destination", "Destination folder", f.value, options, func(value string) { f.value = value }).FillWidth().Disabled(a.busy)
			} else {
				input := a.formInput(c, "path-name", "Name", &f.value).Disabled(a.busy).AutoFocus()
				submit = input.Submitted()
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(9).Margin(20, 0, 0, 0).Children(func() {
				if a.actionButton(c, "Cancel", "cancel-path", "").Disabled(a.busy).Clicked() {
					a.dialogs.form = nil
				}
				if a.actionButton(c, "Confirm", "confirm-path", "primary").Disabled(a.busy || (f.operation != formMove && strings.TrimSpace(f.value) == "")).Clicked() {
					submit = true
				}
			})
		})
		if submit && !a.busy && a.dialogs.form != nil && (f.operation == formMove || strings.TrimSpace(f.value) != "") {
			a.submitForm()
		}
		if closed && !a.busy {
			a.dialogs.form = nil
		}
	}
	if info := a.dialogs.deleting; info != nil {
		if a.modalDialog(c, "Move to Trash?", func() {
			ui.Text(c, a.t("{name} — {count} nested files", "name", info.Name, "count", strconv.Itoa(info.NestedFiles))).FontSize(16).LineHeight(1.5).TextColor(s.secondary)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(9).Margin(20, 0, 0, 0).Children(func() {
				if a.actionButton(c, "Cancel", "cancel-trash", "").Disabled(a.busy).Clicked() {
					a.dialogs.deleting = nil
				}
				if a.actionButton(c, "Move to Trash", "confirm-trash", "danger").Disabled(a.busy).Clicked() {
					a.deleteConfirmed()
				}
			})
		}) && !a.busy {
			a.dialogs.deleting = nil
		}
	}
}
