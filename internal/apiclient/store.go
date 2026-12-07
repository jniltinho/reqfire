package apiclient

import (
	"sync"
	"time"
)

// PreparedTTL is how long a previewed request can still be sent unchanged.
const PreparedTTL = 60 * time.Second

// Store keeps prepared requests for their owner until they are sent or expire.
type Store struct {
	mu  sync.Mutex
	m   map[string]storedPrep
	now func() time.Time
}

type storedPrep struct {
	owner   string
	p       *Prepared
	src     *Source
	expires time.Time
}

// NewStore is an empty store.
func NewStore() *Store { return &Store{m: map[string]storedPrep{}, now: time.Now} }

// Put keeps p (and the source it came from, for captures) and returns its id.
func (s *Store) Put(owner string, p *Prepared, src *Source) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, e := range s.m {
		if now.After(e.expires) {
			delete(s.m, id)
		}
	}
	id := NewID()
	s.m[id] = storedPrep{owner: owner, p: p, src: src, expires: now.Add(PreparedTTL)}
	return id
}

// Take returns the prepared request once, only to its owner and before it expires.
func (s *Store) Take(owner, id string) (*Prepared, *Source, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[id]
	if !ok || e.owner != owner {
		return nil, nil, false
	}
	delete(s.m, id)
	if s.now().After(e.expires) {
		return nil, nil, false
	}
	return e.p, e.src, true
}

// Peek returns the prepared request without using it up (the Probe page reads what it will repeat).
func (s *Store) Peek(owner, id string) (*Prepared, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[id]
	if !ok || e.owner != owner || s.now().After(e.expires) {
		return nil, false
	}
	return e.p, true
}
