package diagnostics

import "encoding/json"

// History holds immutable JSON under the owning workspace lock.
//
// Implements: J-20@1/AC-02, J-20@1/AC-03.
type History struct {
	records []json.RawMessage
	bytes   int
	Version uint64
}

// View holds a detached response for the current project session.
//
// Implements: J-20@1/AC-01, J-20@1/AC-03.
type View struct {
	Records []json.RawMessage `json:"records"`
	Version uint64            `json:"version"`
	Enabled bool              `json:"enabled"`
}

// View copies record bytes so callers cannot mutate retained records.
//
// Implements: J-20@1/AC-03.
func (h *History) View() View {
	v := View{Records: make([]json.RawMessage, len(h.records)), Version: h.Version, Enabled: true}
	for i, b := range h.records {
		v.Records[i] = append(json.RawMessage(nil), b...)
	}
	return v
}

// Clear drops all backing arrays while keeping selection IDs monotonic.
//
// Implements: J-20@1/AC-03.
func (h *History) Clear() { *h = History{Version: h.Version + 1} }

// Add evicts oldest whole records and retains a summary even for encoding overflow.
//
// Implements: J-20@1/AC-02.
func (h *History) Add(record Record) {
	h.Version++
	record.ID = h.Version
	b, err := json.Marshal(record)
	if err != nil || len(b) > maxBytes {
		record.Truncated = true
		record.Interactions = []Interaction{}
		if len(record.Frames) > 0 {
			record.Frames = []Frame{{Site: record.Frames[0].Site}}
		}
		b, _ = json.Marshal(record)
	}
	for len(h.records) > 0 && (len(h.records) >= maxRecords || h.bytes+len(b) > maxBytes) {
		h.bytes -= len(h.records[0])
		h.records[0] = nil
		h.records = h.records[1:]
	}
	h.bytes += len(b)
	h.records = append(h.records, b)
}
