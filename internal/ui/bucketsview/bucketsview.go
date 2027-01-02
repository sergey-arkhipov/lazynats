// Package bucketsview implements the "Buckets" (KV) tab: a list of buckets
// on the left, keys of the selected bucket on the right. Enter on a key
// swaps the right panel for a value viewer (contentview); Esc goes back.
package bucketsview

import (
	"context"
	"fmt"
	"strings"
	"time"

	bkey "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nats-io/nats.go/jetstream"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/contentview"
	"lazynats/internal/ui/format"
	"lazynats/internal/ui/keys"
	"lazynats/internal/ui/panel"
	"lazynats/internal/ui/theme"
	"lazynats/internal/ui/wrapdelegate"
)

const defaultTimeout = 5 * time.Second

// Focus — which of the two panels is active (relevant in list mode).
type Focus int

// FocusBuckets - enum
const (
	FocusBuckets Focus = iota
	FocusKeys
)

// mode — right panel mode: key list or value viewer.
type mode = panel.Mode

const (
	modeList    = panel.ModeList
	modeContent = panel.ModeContent
)

// --- list.Item implementations ---------------------------------------------

type bucketItem struct {
	summary natsclient.BucketSummary
}

func (i bucketItem) Title() string { return i.summary.Name }
func (i bucketItem) Description() string {
	if i.summary.Keys == 0 {
		return "Empty KV bucket"
	}
	return fmt.Sprintf("%d keys · %s", i.summary.Keys, format.Bytes(i.summary.Bytes))
}
func (i bucketItem) FilterValue() string { return i.summary.Name }

type keyItem struct {
	key string
}

func (i keyItem) Title() string       { return i.key }
func (i keyItem) Description() string { return "" }
func (i keyItem) FilterValue() string { return i.key }

// --- messages ------------------------------------------------------------

type bucketsLoadedMsg struct {
	gen   int
	items []natsclient.BucketSummary
	err   error
}

func (m bucketsLoadedMsg) Generation() int { return m.gen }

type keysLoadedMsg struct {
	gen    int
	bucket string
	items  []string
	err    error
}

func (m keysLoadedMsg) Generation() int { return m.gen }

type valueLoadedMsg struct {
	gen    int
	bucket string
	key    string
	entry  entrySnapshot
	err    error
}

func (m valueLoadedMsg) Generation() int { return m.gen }

type bucketStatusLoadedMsg struct {
	gen    int
	bucket string
	status jetstream.KeyValueStatus
	err    error
}

func (m bucketStatusLoadedMsg) Generation() int { return m.gen }

// entrySnapshot — the small subset of jetstream.KeyValueEntry the UI needs
// (we don't carry the interface itself out through a tea.Msg, for simplicity).
type entrySnapshot struct {
	value    []byte
	revision uint64
	created  time.Time
	op       string
}

// SelectedKeyMsg is sent upward when a specific key is selected.
type SelectedKeyMsg struct {
	Bucket string
	Key    string
}

// --- model -----------------------------------------------------------

// Model — state of the Buckets tab.
type Model struct {
	client *natsclient.Client
	theme  theme.Theme
	keys   keys.ListKeyMap

	buckets list.Model
	keysL   list.Model
	content contentview.Model

	focus Focus
	mode  mode

	width, height int
	layout        panel.Layout

	err error

	gen int // connection generation

	watchVP       viewport.Model
	watchCancel   context.CancelFunc
	watchID       int
	watchBucket   string
	watchLines    []string
	watchRendered []string
	watchNotice   string
}

// New creates the Buckets tab model.
func New(client *natsclient.Client, th theme.Theme) Model {
	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color(th.Palette.SelectionFg)).
		BorderForeground(lipgloss.Color(th.Palette.BorderFocus))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color(th.Palette.Muted)).
		BorderForeground(lipgloss.Color(th.Palette.BorderFocus))

	buckets := list.New(nil, wrapdelegate.New(th, true), 0, 0)
	buckets.Title = "Buckets"
	buckets.SetShowStatusBar(true)
	buckets.SetFilteringEnabled(true)
	buckets.Styles.Title = th.Title
	buckets.DisableQuitKeybindings()
	// buckets.SetShowHelp(false)

	keysL := list.New(nil, wrapdelegate.New(th, false), 0, 0)
	keysL.Title = "Keys"
	keysL.SetShowStatusBar(true)
	keysL.SetFilteringEnabled(true)
	keysL.Styles.Title = th.Title
	keysL.DisableQuitKeybindings()
	keysL.SetShowPagination(true)

	return Model{
		client:  client,
		theme:   th,
		keys:    keys.DefaultList(),
		buckets: buckets,
		keysL:   keysL,
		content: contentview.New(th),
		focus:   FocusBuckets,
		mode:    modeList,
		watchVP: viewport.New(0, 0),
	}
}

// Init kicks off the initial bucket list load.
func (m Model) Init() tea.Cmd {
	return m.loadBucketsCmd()
}

// ResetFilter clears any active filter on the buckets list.
func (m *Model) ResetFilter() {
	m.buckets.ResetFilter()
	m.keysL.ResetFilter()
}

func (m Model) loadBucketsCmd() tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		items, err := client.ListBuckets(ctx)
		return bucketsLoadedMsg{gen: gen, items: items, err: err}
	}
}

func (m Model) loadKeysCmd(bucket string) tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		items, err := client.BucketKeys(ctx, bucket)
		return keysLoadedMsg{gen: gen, bucket: bucket, items: items, err: err}
	}
}

func (m Model) loadValueCmd(bucket, key string) tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		entry, err := client.KeyValue(ctx, bucket, key)
		if err != nil {
			return valueLoadedMsg{gen: gen, bucket: bucket, key: key, err: err}
		}
		return valueLoadedMsg{gen: gen, bucket: bucket, key: key, entry: entrySnapshot{
			value:    entry.Value(),
			revision: entry.Revision(),
			created:  entry.Created(),
			op:       entry.Operation().String(),
		}}
	}
}

func (m Model) loadBucketStatusCmd(bucket string) tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		status, err := client.BucketStatus(ctx, bucket)
		return bucketStatusLoadedMsg{gen: gen, bucket: bucket, status: status, err: err}
	}
}

// SetSize fits both columns into the available area (roughly 1/3 - 2/3).
func (m *Model) SetSize(width, height int) {
	m.width, m.height = width, height
	m.layout = panel.Split(m.theme.PanelBorder, width, height)

	m.buckets.SetSize(m.layout.LeftW, m.layout.LeftH)
	m.keysL.SetSize(m.layout.RightW, m.layout.RightH)
	m.content.SetSize(m.layout.RightW, m.layout.RightH)
	m.watchVP.Width = m.layout.RightW
	m.watchVP.Height = max(m.layout.RightH-2, 0)
	m.renderWatch()
}

// Focused returns the currently active panel.
func (m Model) Focused() Focus { return m.focus }

// Filtering reports whether a filter is currently being *edited* (used
// upstream to avoid intercepting global hotkeys like Tab while typing).
// This intentionally does NOT include FilterApplied — see HasActiveFilter
// for that case. Conflating the two previously caused every key except
// arrow navigation to stop working once a filter was applied, because
// the upstream global-hotkey switch was gated on "not filtering".
func (m Model) Filtering() bool {
	return m.buckets.FilterState() == list.Filtering || m.keysL.FilterState() == list.Filtering
}

// HasActiveFilter reports whether a filter is active in any state — being
// edited or already applied. Used so Esc isn't swallowed as a list-mode
// no-op upstream and instead reaches list.Model, where it either cancels
// active editing or clears an applied filter.
func (m Model) HasActiveFilter() bool {
	return m.buckets.FilterState() != list.Unfiltered ||
		m.keysL.FilterState() != list.Unfiltered
}

// InContentMode reports whether the right panel is currently showing a
// key's value rather than the key list.
func (m Model) InContentMode() bool { return m.mode == modeContent }

// SelectedBucketName returns the name of the currently selected bucket in
// the list (if the list isn't empty) — used for the create/delete modals
// upstream.
func (m Model) SelectedBucketName() (string, bool) {
	sel, ok := m.buckets.SelectedItem().(bucketItem)
	if !ok {
		return "", false
	}
	return sel.summary.Name, true
}

// SelectedBucketKey returns the selected key of the currently selected bucket in
// the list (if the list isn't empty) — used for the delete modals
// upstream.
func (m Model) SelectedBucketKey() (string, bool) {
	sel, ok := m.keysL.SelectedItem().(keyItem)
	if !ok {
		return "", false
	}
	return sel.key, true
}

// SetGeneration tags later loads, so that results requested through a
// previous connection are ignored.
func (m *Model) SetGeneration(gen int) { m.gen = gen }

// Update handles bubbletea messages.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case bucketsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		items := make([]list.Item, len(msg.items))
		for i, b := range msg.items {
			items[i] = bucketItem{summary: b}
		}
		m.buckets.SetItems(items)
		return m, m.loadKeysForSelection()

	case keysLoadedMsg:
		// Guard against a stale response: if the user filtered/moved to a
		// different bucket while this request was in flight, an older
		// request for a previously-selected bucket could complete after
		// a newer one and clobber the key list with the wrong content.
		sel, ok := m.buckets.SelectedItem().(bucketItem)
		if !ok || sel.summary.Name != msg.bucket {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		items := make([]list.Item, len(msg.items))
		for i, k := range msg.items {
			items[i] = keyItem{key: k}
		}
		m.keysL.SetItems(items)
		return m, nil

	case valueLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.content.SetBytes(msg.key, subtitleForValue(msg.bucket, msg.entry), msg.entry.value)
		return m, nil

	case bucketStatusLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.content.SetContent(msg.bucket, "Bucket Info · esc/h/← back · y copy", formatBucketStatus(m.theme, msg.status))
		return m, nil

		// в Update(), новые case в switch msg := msg.(type)
	case watchStartedMsg:
		if msg.gen != m.gen || msg.id != m.watchID || m.mode != modeWatch {
			return m, nil // устаревший watch, его контекст уже отменён
		}
		if msg.err != nil {
			m.addWatchLine(m.theme.Danger.Render(msg.err.Error()))
			return m, nil
		}
		return m, waitWatch(msg.gen, msg.id, msg.ch)

	case watchEventMsg:
		if msg.gen != m.gen || msg.id != m.watchID || m.mode != modeWatch {
			return m, nil
		}
		if !msg.ok {
			m.addWatchLine("— watch closed —")
			return m, nil
		}
		if msg.entry == nil {
			m.addWatchLine("— live —")
		} else {
			m.addWatchLine(formatEntry(msg.entry))
		}
		return m, waitWatch(msg.gen, msg.id, msg.ch)

	case watchCopiedMsg:
		m.watchNotice = "copied! "
		if msg.err != nil {
			m.watchNotice = "copy error: " + msg.err.Error()
		}
		return m, nil

	case tea.KeyMsg:
		// While the filter input is actively being edited, forward the key
		// straight to the list — don't intercept it up here.
		if m.focus == FocusBuckets && m.buckets.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.buckets, cmd = m.buckets.Update(msg)
			return m, cmd
		}
		if m.focus == FocusKeys && m.keysL.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.keysL, cmd = m.keysL.Update(msg)
			return m, cmd
		}

		// Esc on an *applied* (not actively-edited) filter must also reach
		// the list so it can clear it — otherwise it falls through to the
		// list-mode branches below, which have no case for "esc" and it's
		// effectively swallowed, leaving the filter stuck on.
		if msg.String() == "esc" && m.mode == modeList {
			if m.focus == FocusBuckets && m.buckets.FilterState() == list.FilterApplied {
				var cmd tea.Cmd
				m.buckets, cmd = m.buckets.Update(msg)
				return m, cmd
			}
			if m.focus == FocusKeys && m.keysL.FilterState() == list.FilterApplied {
				var cmd tea.Cmd
				m.keysL, cmd = m.keysL.Update(msg)
				return m, cmd
			}
		}

		if m.mode == modeWatch {
			switch msg.String() {
			case "esc", "h", "left", "w":
				m.StopWatch()
				m.mode = modeList
				return m, nil
			case "y":
				return m, m.copyWatchCmd()
			}
			var cmd tea.Cmd
			m.watchVP, cmd = m.watchVP.Update(msg)
			return m, cmd
		}
		if msg.String() == "w" && m.mode == modeList && m.focus == FocusBuckets {
			return m.startWatch()
		}

		if m.mode == modeContent {
			if msg.String() == "h" || msg.String() == "left" || msg.String() == "esc" {
				m.mode = modeList
				return m, nil
			}
			var cmd tea.Cmd
			m.content, cmd = m.content.Update(msg)
			return m, cmd
		}

		switch {
		case bkey.Matches(msg, m.keys.Select) || msg.String() == "l" || msg.String() == "right":
			if m.focus == FocusBuckets {
				m.focus = FocusKeys
				return m, nil
			}
			if m.focus == FocusKeys {
				return m.enterContentMode()
			}
		case msg.String() == "h" || msg.String() == "left":
			if m.focus == FocusKeys {
				m.focus = FocusBuckets
				return m, nil
			}
		case bkey.Matches(msg, m.keys.Info):
			if m.focus == FocusBuckets {
				return m.enterBucketInfoMode()
			}
		}
	}

	if m.mode == modeContent {
		var cmd tea.Cmd
		m.content, cmd = m.content.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	switch m.focus {
	case FocusBuckets:
		// Compare by item identity, not by numeric Index(): when a filter
		// is applied (e.g. right after pressing Enter while filtering),
		// the underlying item set changes but the cursor's numeric
		// position can stay the same, silently pointing at a different
		// bucket. Index()-based comparison misses that; comparing the
		// actual selected item catches it.
		prevSelected, _ := m.buckets.SelectedItem().(bucketItem)
		m.buckets, cmd = m.buckets.Update(msg)
		newSelected, ok := m.buckets.SelectedItem().(bucketItem)
		if !ok || prevSelected.summary.Name != newSelected.summary.Name {
			return m, tea.Batch(cmd, m.loadKeysForSelection())
		}
	case FocusKeys:
		m.keysL, cmd = m.keysL.Update(msg)
	}

	return m, cmd
}

// enterContentMode starts loading the value for the selected key and
// switches the right panel into viewer mode.
func (m Model) enterContentMode() (Model, tea.Cmd) {
	bucketSel, ok := m.buckets.SelectedItem().(bucketItem)
	if !ok {
		return m, nil
	}
	keySel, ok := m.keysL.SelectedItem().(keyItem)
	if !ok {
		return m, nil
	}

	m.mode = modeContent
	m.content.SetContent(keySel.key, "loading...", "")

	return m, m.loadValueCmd(bucketSel.summary.Name, keySel.key)
}

// enterBucketInfoMode starts loading the status of the selected bucket and
// switches the right panel into viewer mode.
func (m Model) enterBucketInfoMode() (Model, tea.Cmd) {
	bucketSel, ok := m.buckets.SelectedItem().(bucketItem)
	if !ok {
		return m, nil
	}

	m.mode = modeContent
	m.content.SetContent(bucketSel.summary.Name, "loading...", "")

	return m, m.loadBucketStatusCmd(bucketSel.summary.Name)
}

// loadKeysForSelection starts loading keys for the currently selected bucket.
func (m *Model) loadKeysForSelection() tea.Cmd {
	m.StopWatch()
	m.mode = modeList

	sel, ok := m.buckets.SelectedItem().(bucketItem)
	if !ok {
		m.keysL.SetItems(nil)
		return nil
	}
	return m.loadKeysCmd(sel.summary.Name)
}

// View renders the panels side-by-side (or list + value viewer).
func (m Model) View() string {
	th := m.theme

	if m.err != nil {
		return th.Danger.Render(fmt.Sprintf("Error: %v", m.err))
	}

	leftStyle := th.PanelBorder
	rightStyle := th.PanelBorder
	if m.focus == FocusBuckets && m.mode == modeList {
		leftStyle = th.PanelBorderOn
	} else {
		rightStyle = th.PanelBorderOn
	}

	right := m.keysL.View()
	if m.mode == modeContent {
		right = m.content.View()
	}
	if m.mode == modeWatch {
		right = m.watchView()
	}
	return m.layout.Render(leftStyle, rightStyle, m.buckets.View(), right)
}

func subtitleForValue(bucket string, e entrySnapshot) string {
	return fmt.Sprintf("bucket=%s · rev=%d · %s · %s · esc/h/← back · y copy",
		bucket, e.revision, e.op, e.created.Format(time.RFC3339))
}

func formatBucketStatus(th theme.Theme, s jetstream.KeyValueStatus) string {
	if s == nil {
		return th.Muted.Render("(no data)")
	}

	var b strings.Builder

	b.WriteString(th.Section("Bucket: ----"))
	b.WriteString(th.Row("Name:", s.Bucket()))
	b.WriteString(th.Row("History:", fmt.Sprintf("%d", s.History())))
	b.WriteString(th.BoolRow("Compressed:", s.IsCompressed()))
	limitTTL := s.LimitMarkerTTL()
	if limitTTL > 0 {
		b.WriteString(th.Row("Limit Marker TTL:", limitTTL.String()))
		b.WriteString(th.Row("Per-Key TTL:", "enabled"))
	} else {
		b.WriteString(th.Row("Limit Marker TTL:", "disabled"))
		b.WriteString(th.Row("Per-Key TTL:", "disabled"))
	}
	b.WriteString(th.Row("Values:", fmt.Sprintf("%d", s.Values())))
	b.WriteString(th.Row("Bytes:", format.Bytes(s.Bytes())))
	b.WriteString(th.Row("TTL:", s.TTL().String()))
	b.WriteString(th.Row("Backing Store:", s.BackingStore()))

	return b.String()
}
