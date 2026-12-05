package desktop

import (
	"regexp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"plainmark/internal/mathrender"
	"plainmark/internal/preview"
	"plainmark/internal/session"
	"plainmark/internal/settings"
	"plainmark/internal/workspace"
)

type Document struct {
	Tab                *session.Tab
	Code               *editor.State
	MD                 markdown.Options
	Scroll             ui.ScrollState
	draftVersion       uint64
	draftReady         bool
	previewVersion     uint64
	previewSource      string
	previewReady       bool
	cleanSource        string
	previewLines       []int
	codeDiagrams       map[int]bool
	listMarkerDigits   int
	splitScroll        splitScrollState
	FindOpen           bool
	Query              string
	Match              int
	Matches            []preview.Match
	lastQuery          string
	lastMatch          int
	searchRevision     uint64
	searchRegex        *regexp.Regexp
	searchQuery        string
	scrolledRevision   uint64
	Unlocked           map[string]string
	unlockRevision     uint64
	lastUnlockRevision uint64
	pendingEditorY     *float64
}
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

func (op formOperation) String() string {
	switch op {
	case formFolder:
		return "folder"
	case formRename:
		return "rename"
	case formMove:
		return "move"
	}
	return "note"
}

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
type noteRead struct{ newTab bool }

type App struct {
	win                 *mygo.Window
	math                *mathrender.Renderer
	store               *workspace.Workspace
	snapshot            workspace.Snapshot
	session             session.Session
	docs                map[*session.Tab]*Document
	watcher             *workspace.Watcher
	epoch               uint64
	navigationVersion   uint64
	noteReads           map[*noteRead]struct{}
	readingNote         bool
	refreshNeeded       bool
	busy                bool
	status              appStatus
	wrap                bool
	ratio, sidebarWidth float32
	sidebarVisible      bool
	sidebarCollapsed    bool
	sidebarSelection    string
	lastVisibleTab      *session.Tab
	query, activeFolder string
	expanded            map[string]*bool
	pins                map[string]map[string]bool
	recent              []string
	pending             *pendingAction
	form                *pathForm
	deleting            *workspace.TrashInfo
	closeAllowed        bool
	menuSig             menuSignature
	run                 func(func())
	trash               func(string) error
	chooseSave          func(string) (string, error)
	crypto              *cryptoForm
	preferences         settings.Preferences
	beforePreferences   settings.Preferences
	visualCache         map[paletteKey]visualStyle
	settingsOpen        bool
	settingsSection     string
	settingsPreviewMode string
	windowColorOverride string
	appearanceDark      bool
	resolvedLanguage    string
	nativeLocale        string
	systemDark          bool
	systemDarkKnown     bool
	nativeButtonsKnown  bool
	focusSearch         bool
	saved               settings.State
	writer              *settings.Writer
	queuedState         stateObservation
	windowStateLoaded   bool
	popup               *popupState
	popupReturnID       string
	sidebarFocus        string
	sidebarRevision     uint64
	sidebarCache        sidebarCache
	pendingFiles        []string
}

func New() (*App, error) {
	if err := settings.RegisterFonts(); err != nil {
		return nil, err
	}
	m, err := mathrender.New()
	if err != nil {
		return nil, err
	}
	return &App{math: m, docs: map[*session.Tab]*Document{}, preferences: settings.Defaults(), saved: settings.NewState(), resolvedLanguage: "en", wrap: true, ratio: 50, sidebarWidth: settings.DefaultSidebarWidth, sidebarVisible: true,
		expanded: map[string]*bool{}, pins: map[string]map[string]bool{}, status: appStatus{kind: statusPlain, text: "Open a Markdown folder or file to begin"},
		run: func(fn func()) { go fn() }, trash: func(path string) error { return mygo.Shell.TrashItem(path) }}, nil
}
func (a *App) current() *Document { return a.docs[a.session.Current()] }
func (a *App) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}

// State belongs to the UI thread. Workers capture inputs and return closures
// applied there; an obsolete workspace generation cannot mutate a new session.
func (a *App) async(work func() (func(), error)) {
	if a.busy {
		return
	}
	// A newer operation takes precedence over an unfinished note navigation.
	a.cancelNavigation()
	a.busy = true
	epoch := a.epoch
	a.run(func() {
		apply, err := work()
		a.update(func() {
			if a.epoch != epoch {
				return
			}
			a.busy = false
			if err != nil {
				a.plainStatus(err.Error())
			}
			if apply != nil {
				apply()
			}
			a.settle()
		})
	})
}

// maybeRefresh starts a workspace rescan that a busy or reading frame deferred.
func (a *App) maybeRefresh() {
	if a.refreshNeeded && !a.busy && !a.readingNote {
		a.refreshNeeded = false
		a.refresh()
	}
}

// settle finishes an operation that landed on the UI thread: refresh if
// needed, persist state, and process queued file-open requests.
func (a *App) settle() {
	a.maybeRefresh()
	a.persistState()
	a.pumpFiles()
}
func (a *App) flush() {
	for _, d := range a.docs {
		if version := d.Code.Buffer.Version(); d.draftReady && version == d.draftVersion {
			continue
		}
		// An immutable snapshot keeps text and version from the same revision.
		snapshot := d.Code.Buffer.Snapshot()
		d.Tab.Draft = snapshot.String()
		d.draftVersion, d.draftReady = snapshot.Version(), true
	}
}
func (a *App) guard(paths []string, action func()) {
	if a.busy {
		return
	}
	a.cancelNavigation()
	a.flush()
	if len(a.session.Dirty(paths)) == 0 {
		action()
		return
	}
	a.pending = &pendingAction{paths, action}
}
