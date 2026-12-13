package piweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// sessionIdleTimeout is how long a pi child with no connected browsers and no
// running turn is kept alive before being reaped. Session state lives in pi's
// JSONL files, so reaping loses nothing.
const sessionIdleTimeout = 30 * time.Minute

// dialogUnwatchedGrace is how long an extension dialog waits for a browser to
// come back once the last one disconnects (a phone switching apps drops its
// stream) before it is cancelled so the agent can continue.
const dialogUnwatchedGrace = 2 * time.Minute

// errDialogGone reports an answer to a dialog that is no longer pending:
// another browser answered it, it timed out, or it was cancelled.
var errDialogGone = errors.New("dialog is no longer pending")

// agentState mirrors the fields of pi's get_state response that pi-web needs.
type agentState struct {
	Model          json.RawMessage `json:"model"`
	ThinkingLevel  string          `json:"thinkingLevel"`
	IsStreaming    bool            `json:"isStreaming"`
	SessionFile    string          `json:"sessionFile"`
	SessionID      string          `json:"sessionId"`
	SessionName    string          `json:"sessionName"`
	MessageCount   int             `json:"messageCount"`
	PendingCount   int             `json:"pendingMessageCount"`
	IsCompacting   bool            `json:"isCompacting"`
	SteeringMode   string          `json:"steeringMode"`
	FollowUpMode   string          `json:"followUpMode"`
	AutoCompaction bool            `json:"autoCompactionEnabled"`
}

// session is one live pi RPC child plus the browsers subscribed to it.
type session struct {
	id   string
	file string
	cwd  string

	mu         sync.Mutex
	rpc        *rpcClient
	subs       map[chan []byte]struct{}
	lastActive time.Time
	streaming  bool
	// recycleWhenSettled marks a mid-turn child to be closed once its turn
	// settles, so it respawns on a freshly upgraded pi.
	recycleWhenSettled bool
	// onBusyChange runs (without s.mu held) when streaming flips.
	onBusyChange func()
	// dialogs are extension UI requests waiting on a browser, by request id.
	dialogs map[string]*pendingDialog
	// dialogGrace cancels pending dialogs when no browser is watching.
	dialogGrace *time.Timer
}

type pendingDialog struct {
	raw   []byte
	timer *time.Timer // pi's own timeout, mirrored to drop the entry
}

// acceptDialog keeps an extension dialog for a browser to answer. With no
// browser connected it declines, and the rpc client auto-cancels.
func (s *session) acceptDialog(id string, raw []byte) bool {
	var req struct {
		Timeout int64 `json:"timeout"`
	}
	_ = json.Unmarshal(raw, &req)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.subs) == 0 {
		return false
	}
	if s.dialogs == nil {
		s.dialogs = make(map[string]*pendingDialog)
	}
	d := &pendingDialog{raw: append([]byte(nil), raw...)}
	if req.Timeout > 0 {
		// pi resolves timed-out dialogs itself; just forget ours
		d.timer = time.AfterFunc(time.Duration(req.Timeout)*time.Millisecond, func() {
			s.resolveDialog(id)
		})
	}
	s.dialogs[id] = d
	return true
}

// takeDialog removes a pending dialog, reporting whether it was pending.
func (s *session) takeDialog(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.dialogs[id]
	if !ok {
		return false
	}
	if d.timer != nil {
		d.timer.Stop()
	}
	delete(s.dialogs, id)
	return true
}

// resolveDialog drops a pending dialog and tells browsers to close it.
func (s *session) resolveDialog(id string) bool {
	if !s.takeDialog(id) {
		return false
	}
	if ev, err := json.Marshal(map[string]any{"type": "piweb_ui_resolved", "id": id}); err == nil {
		s.broadcast(ev)
	}
	return true
}

// answerDialog sends a browser's answer to pi. The first answer wins; later
// ones get errDialogGone.
func (s *session) answerDialog(id string, fields map[string]any) error {
	if !s.takeDialog(id) {
		return errDialogGone
	}
	err := s.rpc.respondUI(id, fields)
	if ev, merr := json.Marshal(map[string]any{"type": "piweb_ui_resolved", "id": id}); merr == nil {
		s.broadcast(ev)
	}
	return err
}

// pendingDialogs returns the raw requests still waiting, for snapshots.
func (s *session) pendingDialogs() []json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]json.RawMessage, 0, len(s.dialogs))
	for _, d := range s.dialogs {
		out = append(out, d.raw)
	}
	return out
}

// cancelUnwatchedDialogs cancels every pending dialog if no browser has come
// back since the grace timer started.
func (s *session) cancelUnwatchedDialogs() {
	s.mu.Lock()
	if len(s.subs) > 0 {
		s.mu.Unlock()
		return
	}
	ids := make([]string, 0, len(s.dialogs))
	for id, d := range s.dialogs {
		if d.timer != nil {
			d.timer.Stop()
		}
		ids = append(ids, id)
	}
	s.dialogs = nil
	rpc := s.rpc
	s.mu.Unlock()
	for _, id := range ids {
		_ = rpc.respondUI(id, map[string]any{"cancelled": true})
	}
}

// closeSubs ends every subscriber stream; browsers reconnect and re-resolve
// the session.
func (s *session) closeSubs() {
	s.mu.Lock()
	for ch := range s.subs {
		delete(s.subs, ch)
		close(ch)
	}
	s.mu.Unlock()
}

func (s *session) subscribe() chan []byte {
	ch := make(chan []byte, 256)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.lastActive = time.Now()
	if s.dialogGrace != nil {
		s.dialogGrace.Stop()
		s.dialogGrace = nil
	}
	s.mu.Unlock()
	return ch
}

func (s *session) unsubscribe(ch chan []byte) {
	s.mu.Lock()
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
	s.lastActive = time.Now()
	if len(s.subs) == 0 && len(s.dialogs) > 0 && s.dialogGrace == nil {
		s.dialogGrace = time.AfterFunc(dialogUnwatchedGrace, func() {
			s.mu.Lock()
			s.dialogGrace = nil
			s.mu.Unlock()
			s.cancelUnwatchedDialogs()
		})
	}
	s.mu.Unlock()
}

// broadcast fans an event line out to every subscriber. Slow subscribers are
// dropped rather than allowed to stall the pi read loop.
func (s *session) broadcast(raw []byte) {
	var head struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(raw, &head)

	var recycle bool
	s.mu.Lock()
	wasStreaming := s.streaming
	switch head.Type {
	case "agent_start", "turn_start":
		s.streaming = true
	// agent_settled is the primary settle signal; agent_end and turn_end are
	// accepted as cheap skew insurance against pi renaming the event.
	case "agent_settled", "agent_end", "turn_end":
		s.streaming = false
		if s.recycleWhenSettled {
			s.recycleWhenSettled = false
			recycle = true
		}
	}
	s.lastActive = time.Now()
	for ch := range s.subs {
		select {
		case ch <- raw:
		default:
			delete(s.subs, ch)
			close(ch)
		}
	}
	rpc := s.rpc
	flipped := s.streaming != wasStreaming
	onBusyChange := s.onBusyChange
	s.mu.Unlock()

	if flipped && onBusyChange != nil {
		onBusyChange()
	}

	// Close after releasing the lock and after subscribers have seen the
	// settle event: their SSE streams drop, the browser reconnects, and the
	// supervisor respawns the session on the upgraded pi. Closing runs off the
	// read-loop goroutine (broadcast is called on it) to avoid deadlock.
	if recycle && rpc != nil {
		go rpc.close()
	}
}

func (s *session) touch() {
	s.mu.Lock()
	s.lastActive = time.Now()
	s.mu.Unlock()
}

func (s *session) idleSince() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idle := len(s.subs) == 0 && !s.streaming
	return s.lastActive, idle
}

// flagSupporter reports whether the installed pi accepts a given CLI flag.
// piManager implements it; supervisor depends on this seam, not the concrete
// type, so it can spawn pi without an optional flag the installed pi lacks.
type flagSupporter interface {
	supportsFlag(flag string) bool
}

// supervisor owns the set of live pi children, keyed by pi session id.
type supervisor struct {
	cfg Config
	pi  flagSupporter

	mu       sync.Mutex
	sessions map[string]*session
	// liveCh is closed and replaced whenever a child spawns, so cold event
	// streams can promote themselves to live without polling.
	liveCh chan struct{}
	// changeCh is closed and replaced whenever the live/busy set may have
	// changed, so the session list can refresh without polling.
	changeCh chan struct{}

	stop chan struct{}
	wg   sync.WaitGroup
}

func newSupervisor(cfg Config) *supervisor {
	sv := &supervisor{
		cfg:      cfg,
		sessions: make(map[string]*session),
		liveCh:   make(chan struct{}),
		changeCh: make(chan struct{}),
		stop:     make(chan struct{}),
	}
	sv.wg.Add(1)
	go sv.reapLoop()
	return sv
}

// piCommand assembles the child argv. Project-local files are trusted with
// --approve: the workspace belongs to the same VM user pi runs as, and a
// silent default-deny would ignore workspace AGENTS.md and extensions. When
// the installed pi is too old to know --approve, it is omitted rather than
// passed and rejected — version skew degrades, it never takes a session down.
func (sv *supervisor) piCommand(sessionRef string) []string {
	cmd := append([]string{}, sv.cfg.PiCommand...)
	cmd = append(cmd, "--mode", "rpc")
	if sv.pi == nil || sv.pi.supportsFlag("approve") {
		cmd = append(cmd, "--approve")
	}
	if sv.cfg.SessionDir != "" {
		cmd = append(cmd, "--session-dir", sv.cfg.SessionDir)
	}
	if sessionRef != "" {
		cmd = append(cmd, "--session", sessionRef)
	}
	return cmd
}

// spawn starts a pi child in workDir and resolves its identity via get_state.
// An empty workDir falls back to the server's configured workspace.
func (sv *supervisor) spawn(ctx context.Context, sessionRef, workDir string) (*session, error) {
	if workDir == "" {
		workDir = sv.cfg.Workspace
	}
	s := &session{
		subs:       make(map[chan []byte]struct{}),
		lastActive: time.Now(),
		cwd:        workDir,
	}
	rpc, err := startRPCClient(sv.piCommand(sessionRef), workDir, os.Environ(), s.broadcast)
	if err != nil {
		return nil, err
	}
	s.rpc = rpc
	rpc.setDialogHook(s.acceptDialog)
	// When the child exits for any reason, drop its browser streams (they
	// would otherwise idle on heartbeats forever) and update the rail.
	go func() {
		<-rpc.done
		s.closeSubs()
		sv.signalChange()
	}()

	stateCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var st agentState
	if err := rpc.call(stateCtx, map[string]any{"type": "get_state"}, &st); err != nil {
		rpc.close()
		return nil, fmt.Errorf("query pi session state: %w", err)
	}
	if st.SessionID == "" {
		rpc.close()
		return nil, fmt.Errorf("pi reported no session id (is session persistence disabled?)")
	}
	s.id = st.SessionID
	s.file = st.SessionFile
	s.mu.Lock()
	s.streaming = st.IsStreaming
	s.onBusyChange = sv.signalChange
	s.mu.Unlock()
	return s, nil
}

// create starts a brand-new session in cwd (empty cwd uses the workspace).
func (sv *supervisor) create(ctx context.Context, cwd string) (*session, error) {
	s, err := sv.spawn(ctx, "", cwd)
	if err != nil {
		return nil, err
	}
	sv.mu.Lock()
	sv.sessions[s.id] = s
	sv.signalLiveLocked()
	sv.mu.Unlock()
	return s, nil
}

// lookup returns the live session for id, or nil — it never spawns one.
func (sv *supervisor) lookup(id string) *session {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if s, ok := sv.sessions[id]; ok && s.rpc.alive() {
		return s
	}
	return nil
}

// liveSignal returns a channel that is closed the next time any session goes
// live. Waiters re-fetch the channel and re-check lookup after each close.
func (sv *supervisor) liveSignal() <-chan struct{} {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.liveCh
}

// signalLiveLocked wakes cold event streams after a session is registered.
// Callers hold sv.mu.
func (sv *supervisor) signalLiveLocked() {
	close(sv.liveCh)
	sv.liveCh = make(chan struct{})
	sv.signalChangeLocked()
}

// changeSignal returns a channel that is closed the next time a session
// spawns, exits, or starts or settles a turn.
func (sv *supervisor) changeSignal() <-chan struct{} {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.changeCh
}

func (sv *supervisor) signalChange() {
	sv.mu.Lock()
	sv.signalChangeLocked()
	sv.mu.Unlock()
}

// signalChangeLocked wakes session-list watchers. Callers hold sv.mu.
func (sv *supervisor) signalChangeLocked() {
	close(sv.changeCh)
	sv.changeCh = make(chan struct{})
}

// get returns the live session for id, starting a pi child resuming that
// session if none is running. The id is a pi session UUID; pi resolves it to
// the stored JSONL file.
func (sv *supervisor) get(ctx context.Context, id string) (*session, error) {
	sv.mu.Lock()
	s, ok := sv.sessions[id]
	sv.mu.Unlock()
	if ok && s.rpc.alive() {
		return s, nil
	}

	// Resume by file path when we can find it: pi's bare-id lookup misses
	// legacy per-project layouts, and a path avoids the interactive
	// "fork into current directory?" prompt for project-scoped sessions.
	ref := id
	workDir := ""
	if path, cwd, found := sessionFileByID(sv.cfg.SessionDir, id); found {
		ref = path
		if isDir(cwd) {
			workDir = cwd
		}
	}

	s, err := sv.spawn(ctx, ref, workDir)
	if err != nil {
		return nil, err
	}
	if s.id != id {
		s.rpc.close()
		return nil, fmt.Errorf("pi resolved session %q to %q; refusing mismatched resume", id, s.id)
	}
	sv.mu.Lock()
	if existing, ok := sv.sessions[id]; ok && existing.rpc.alive() {
		sv.mu.Unlock()
		s.rpc.close()
		return existing, nil
	}
	sv.sessions[id] = s
	sv.signalLiveLocked()
	sv.mu.Unlock()
	return s, nil
}

// rekey re-registers a child under the session pi switched it to (fork and
// clone move the running pi onto a new session file). Browsers watching the
// old session are disconnected so they reconnect to it cold, and an older
// child already serving the new id is retired.
func (sv *supervisor) rekey(s *session, newID, newFile string) {
	sv.mu.Lock()
	oldID := s.id
	if sv.sessions[oldID] == s {
		delete(sv.sessions, oldID)
	}
	prev := sv.sessions[newID]
	s.mu.Lock()
	s.id = newID
	s.file = newFile
	s.mu.Unlock()
	sv.sessions[newID] = s
	sv.signalLiveLocked()
	sv.mu.Unlock()
	if prev != nil && prev != s {
		prev.rpc.close()
	}
	s.closeSubs()
}

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// live reports the session ids with a running pi child.
// live reports, for each session with a running pi child, whether a turn is
// in progress (true) or the child is merely idle (false).
func (sv *supervisor) live() map[string]bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	out := make(map[string]bool, len(sv.sessions))
	for id, s := range sv.sessions {
		if s.rpc.alive() {
			s.mu.Lock()
			out[id] = s.streaming
			s.mu.Unlock()
		}
	}
	return out
}

func (sv *supervisor) reapLoop() {
	defer sv.wg.Done()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-sv.stop:
			return
		case <-ticker.C:
			sv.reapIdle()
		}
	}
}

func (sv *supervisor) reapIdle() {
	sv.mu.Lock()
	var victims []*session
	for id, s := range sv.sessions {
		if !s.rpc.alive() {
			delete(sv.sessions, id)
			continue
		}
		if last, idle := s.idleSince(); idle && time.Since(last) > sessionIdleTimeout {
			victims = append(victims, s)
			delete(sv.sessions, id)
		}
	}
	if len(victims) > 0 {
		sv.signalChangeLocked()
	}
	sv.mu.Unlock()
	for _, s := range victims {
		s.rpc.close()
	}
}

// recycleIdle closes every child that is not mid-turn so it respawns on a
// freshly upgraded pi; children mid-turn are flagged to recycle when their
// turn settles. Called after a successful pi upgrade.
func (sv *supervisor) recycleIdle() {
	sv.mu.Lock()
	var victims []*session
	for id, s := range sv.sessions {
		if !s.rpc.alive() {
			delete(sv.sessions, id)
			continue
		}
		s.mu.Lock()
		if s.streaming {
			s.recycleWhenSettled = true
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		victims = append(victims, s)
		delete(sv.sessions, id)
	}
	if len(victims) > 0 {
		sv.signalChangeLocked()
	}
	sv.mu.Unlock()
	for _, s := range victims {
		s.rpc.close()
	}
}

// closeAll terminates every child; used on shutdown.
func (sv *supervisor) closeAll() {
	close(sv.stop)
	sv.wg.Wait()
	sv.mu.Lock()
	sessions := make([]*session, 0, len(sv.sessions))
	for id, s := range sv.sessions {
		sessions = append(sessions, s)
		delete(sv.sessions, id)
	}
	sv.mu.Unlock()
	for _, s := range sessions {
		s.rpc.close()
	}
}
