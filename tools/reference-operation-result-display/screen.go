package operationresultdisplay

// PendingOperation is a display-side record of an operation the user started
// explicitly from a selection. It is bookkeeping for the controls; this file
// sends nothing.
type PendingOperation struct {
	OperationID    string
	TargetKey      string
	selectionEpoch int
	// startSeq orders operations started for the same target. A late response
	// from an older-started operation must not overwrite a newer result.
	startSeq int
}

// Screen is a display-side sketch of a list, the current selection, and the
// operation result shown with that selection. It deliberately has no send()
// method: callers decide the operation, and the tests only observe what the
// display keeps and what it refuses to do implicitly.
//
// The rules the tests hold it to are the display side of the vertical slice:
//   - selection uses a typed key, never a row position;
//   - a re-read that removes the selected key marks it missing and refuses
//     operations on it, but keeps the key visible and does not select the new
//     first row (the generated screen keeps the selected token and shows that
//     it is absent from the result);
//   - a response for an operation started under an older selection does not
//     overwrite the current selection;
//   - when several operations on the same key complete out of order, a
//     response from an older-started operation does not overwrite the result
//     of the newer-started operation;
//   - a confirmed operation cannot be offered for resend under the same
//     operation identity. Only a result that says ResendNow may start the
//     same identity again.
type Screen struct {
	Rows            []string
	SelectedKey     string
	SelectedMissing bool
	selectionEpoch  int
	pending         map[string]PendingOperation
	pendingLookup   map[string]PendingOperation
	completed       map[string]View
	operationTarget map[string]string
	operationStart  map[string]int
	operationSeq    int
	appliedSeq      map[string]int
	Result          *View
	StaleResults    int
}

// NewScreen builds a screen with the given rows and no selection.
func NewScreen(rows ...string) *Screen {
	return &Screen{
		Rows:            append([]string(nil), rows...),
		pending:         map[string]PendingOperation{},
		pendingLookup:   map[string]PendingOperation{},
		completed:       map[string]View{},
		operationTarget: map[string]string{},
		operationStart:  map[string]int{},
		appliedSeq:      map[string]int{},
	}
}

// Select selects a row by its typed key. It refuses a key that is not in the
// current rows, so an explicit selection is the only way a selection appears.
// Every explicit selection starts a new display epoch.
func (s *Screen) Select(key string) bool {
	if key == "" {
		return false
	}
	found := false
	for _, row := range s.Rows {
		if row == key {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	s.SelectedKey = key
	s.SelectedMissing = false
	s.Result = nil
	s.selectionEpoch++
	return true
}

// ApplyReread replaces the rows with a fresh list read. The selected key is
// kept visible when the read no longer contains it, and is marked missing; the
// first row is never selected implicitly. While it is missing, CanSubmit is
// false and BeginOperation refuses it. A key that moved position stays selected
// because the selection is by key, not by position. If the key returns in a
// later read, the missing mark clears.
func (s *Screen) ApplyReread(rows []string) {
	s.Rows = append([]string(nil), rows...)
	if s.SelectedKey == "" {
		s.SelectedMissing = false
		return
	}
	for _, row := range s.Rows {
		if row == s.SelectedKey {
			s.SelectedMissing = false
			return
		}
	}
	s.SelectedMissing = true
}

// CanSubmit reports whether the screen currently has an explicit selection
// that exists in the rows. It does not send anything.
func (s *Screen) CanSubmit() bool {
	if s.SelectedKey == "" || s.SelectedMissing {
		return false
	}
	for _, row := range s.Rows {
		if row == s.SelectedKey {
			return true
		}
	}
	return false
}

// CanResend reports whether the screen may offer the same operation identity
// again after its result arrived. Only a result whose Resend is ResendNow can
// do that; a confirmed, unknown, conflicting or look-up-first result cannot.
func (s *Screen) CanResend(operationID string) bool {
	view, ok := s.completed[operationID]
	return ok && view.Resend == ResendNow
}

// CompletedResult returns the recorded view for an operation, if any.
func (s *Screen) CompletedResult(operationID string) (View, bool) {
	view, ok := s.completed[operationID]
	return view, ok
}

// BeginOperation records that the user explicitly started the operation for
// the current selection. It refuses a target that is not the selected key, a
// second start while the same identity is pending, and a start of an identity
// whose completed result does not allow ResendNow.
func (s *Screen) BeginOperation(operationID, targetKey string) bool {
	if operationID == "" || targetKey == "" || targetKey != s.SelectedKey {
		return false
	}
	if !s.CanSubmit() {
		return false
	}
	if _, ok := s.pending[operationID]; ok {
		return false
	}
	if _, ok := s.completed[operationID]; ok && !s.CanResend(operationID) {
		return false
	}
	s.operationSeq++
	s.operationTarget[operationID] = targetKey
	s.operationStart[operationID] = s.operationSeq
	s.pending[operationID] = PendingOperation{
		OperationID:    operationID,
		TargetKey:      targetKey,
		selectionEpoch: s.selectionEpoch,
		startSeq:       s.operationSeq,
	}
	return true
}

// BeginLookup records that the user asked for the existing result inquiry of
// the same operation identity after an unknown outcome. It is a read, not an
// operation start: the identity stays recordable for lookup, and no Execute is
// started. The key that owns the result must still be the current selection,
// even when that key is marked missing in the list; a result never applies to
// another selection.
func (s *Screen) BeginLookup(operationID, targetKey string) bool {
	if operationID == "" || targetKey == "" || targetKey != s.SelectedKey {
		return false
	}
	if s.operationTarget[operationID] != targetKey {
		return false
	}
	seq, known := s.operationStart[operationID]
	if !known || seq < s.appliedSeq[targetKey] {
		return false
	}
	view, ok := s.completed[operationID]
	if !ok || view.Action != ActionLookupOperation {
		return false
	}
	if _, busy := s.pendingLookup[operationID]; busy {
		return false
	}
	s.pendingLookup[operationID] = PendingOperation{
		OperationID:    operationID,
		TargetKey:      targetKey,
		selectionEpoch: s.selectionEpoch,
		startSeq:       seq,
	}
	return true
}

// ReceiveLookupResult records the result inquiry's outcome. Like an operation
// result, a lookup for an older selection is stale for the current view; the
// lookup result itself is still recorded against the operation identity.
func (s *Screen) ReceiveLookupResult(operationID string, view View) bool {
	pending, ok := s.pendingLookup[operationID]
	if !ok {
		s.StaleResults++
		return false
	}
	delete(s.pendingLookup, operationID)
	s.completed[operationID] = view
	if pending.TargetKey != s.SelectedKey || pending.selectionEpoch != s.selectionEpoch ||
		pending.startSeq < s.appliedSeq[pending.TargetKey] {
		s.StaleResults++
		return false
	}
	s.appliedSeq[pending.TargetKey] = pending.startSeq
	current := view
	s.Result = &current
	return true
}

// ReceiveResult records an operation result. A result for an operation that
// was started under a different selection epoch, or for a different target
// than the current selection, is counted as stale and does not become the
// current view. The selection itself is never changed by an operation result.
// The operation's own result is still recorded, so its resend policy does not
// get lost when the view is stale for the current selection.
func (s *Screen) ReceiveResult(operationID string, view View) bool {
	pending, ok := s.pending[operationID]
	if !ok {
		s.StaleResults++
		return false
	}
	delete(s.pending, operationID)
	s.completed[operationID] = view
	if pending.TargetKey != s.SelectedKey || pending.selectionEpoch != s.selectionEpoch {
		s.StaleResults++
		return false
	}
	// Several operations can be in flight for the same key. A response from an
	// older-started operation is stale once a newer-started operation's result
	// has been applied, even though both share the same selection and epoch.
	if pending.startSeq <= s.appliedSeq[pending.TargetKey] {
		s.StaleResults++
		return false
	}
	s.appliedSeq[pending.TargetKey] = pending.startSeq
	current := view
	s.Result = &current
	return true
}
