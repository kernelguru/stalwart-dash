package events

import "sync"

// Ring hält die letzten Events im Speicher für die Live-Ansicht.
type Ring struct {
	mu   sync.RWMutex
	buf  []Event
	seqs []uint64
	next int
	full bool
	seq  uint64
}

func NewRing(size int) *Ring {
	return &Ring{buf: make([]Event, size), seqs: make([]uint64, size)}
}

func (r *Ring) Add(evs []Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range evs {
		r.seq++
		r.buf[r.next] = e
		r.seqs[r.next] = r.seq
		r.next = (r.next + 1) % len(r.buf)
		if r.next == 0 {
			r.full = true
		}
	}
}

// Since liefert alle Events mit Sequenz > since (älteste zuerst) und die aktuelle Sequenz.
func (r *Ring) Since(since uint64, max int) ([]Event, uint64) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := r.next
	if r.full {
		n = len(r.buf)
	}
	var out []Event
	for i := 0; i < n; i++ {
		idx := i
		if r.full {
			idx = (r.next + i) % len(r.buf)
		}
		if r.seqs[idx] > since {
			out = append(out, r.buf[idx])
		}
	}
	if max > 0 && len(out) > max {
		out = out[len(out)-max:]
	}
	return out, r.seq
}

func (r *Ring) Seq() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.seq
}
