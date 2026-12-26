package submit

// Dispositions lists every disposition once, in report order. It is the
// vocabulary a caller branches on, so a reader can enumerate it instead of
// discovering the set from the constants.
var Dispositions = []Disposition{
	Committed, Replayed, NotCommitted, Uncertain, Failed, NotRecorded,
}

// Valid reports whether d is one of Dispositions.
func (d Disposition) Valid() bool {
	for _, known := range Dispositions {
		if d == known {
			return true
		}
	}
	return false
}

// ExecuteDispositions is what Execute can answer. Lookup cannot answer Committed,
// NotCommitted or Uncertain: it does not write, and refusing it proves nothing
// about the attempt it asks after.
var ExecuteDispositions = []Disposition{Committed, Replayed, NotCommitted, Uncertain, Failed}

// LookupDispositions is what Lookup can answer.
var LookupDispositions = []Disposition{Replayed, NotRecorded, Failed}
