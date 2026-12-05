package desktop

// statusKind distinguishes localized path-based status messages from plain
// text and prefixed errors.
type statusKind int

const (
	statusPlain statusKind = iota
	statusOpened
	statusSaved
	statusSavedCopy
	statusUpdated
	statusReloaded
	statusTrashed
	statusSettings
	statusWatcher
)

// appStatus replaces the old prefix-matched status string protocol:
// producers store structured data and displayStatus localizes it.
type appStatus struct {
	kind   statusKind
	text   string // statusPlain, statusSettings, statusWatcher
	path   string // path-based kinds
	detail string // statusUpdated suffix, e.g. a failed rescan
}

func (a *App) plainStatus(msg string)      { a.status = appStatus{kind: statusPlain, text: msg} }
func (a *App) openedStatus(path string)    { a.status = appStatus{kind: statusOpened, path: path} }
func (a *App) savedStatus(path string)     { a.status = appStatus{kind: statusSaved, path: path} }
func (a *App) savedCopyStatus(path string) { a.status = appStatus{kind: statusSavedCopy, path: path} }
func (a *App) updatedStatus(path, detail string) {
	a.status = appStatus{kind: statusUpdated, path: path, detail: detail}
}
func (a *App) reloadedStatus(path string) { a.status = appStatus{kind: statusReloaded, path: path} }
func (a *App) trashedStatus(path string)  { a.status = appStatus{kind: statusTrashed, path: path} }
func (a *App) settingsStatus(msg string)  { a.status = appStatus{kind: statusSettings, text: msg} }
func (a *App) watcherStatus(msg string)   { a.status = appStatus{kind: statusWatcher, text: msg} }

func (a *App) displayStatus() string {
	switch a.status.kind {
	case statusOpened:
		return a.t("Opened {path}", "path", a.status.path)
	case statusSaved:
		return a.t("Saved {path}", "path", a.status.path)
	case statusSavedCopy:
		return a.t("Saved copy: {path}", "path", a.status.path)
	case statusUpdated:
		text := a.t("Updated {path}", "path", a.status.path)
		if a.status.detail != "" {
			text += "; " + a.status.detail
		}
		return text
	case statusReloaded:
		return a.t("Reloaded {path}", "path", a.status.path)
	case statusTrashed:
		return a.t("Moved to Trash: {path}", "path", a.status.path)
	case statusSettings:
		return "Settings: " + a.status.text
	case statusWatcher:
		return "Watcher: " + a.status.text
	default:
		return a.t(a.status.text)
	}
}
