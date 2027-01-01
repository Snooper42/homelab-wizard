package stream

import (
	"sync"
	"time"
)

// pausedFor is how long after a player last read of a film it still counts as playing: it may only be paused.
const pausedFor = 30 * time.Minute

// films is what plays, by release and file. A film's connections come and go, one for each part a player asks for.
type films struct {
	mu   sync.Mutex
	on   map[string]*playing
	last bool // no film but those that play
}

type playing struct {
	open int
	read time.Time // when its last connection ended
}

func (f *playing) plays(now time.Time) bool { return f.open > 0 || now.Sub(f.read) < pausedFor }

// begin counts a connection in; not one for another film once only those that play may go on.
func (p *films) begin(name string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forget(now)
	it := p.on[name]
	if it == nil {
		if p.last {
			return false
		}
		if p.on == nil {
			p.on = map[string]*playing{}
		}
		it = &playing{}
		p.on[name] = it
	}
	it.open++
	return true
}

func (p *films) end(name string, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if it := p.on[name]; it != nil {
		it.open, it.read = it.open-1, now
	}
}

func (p *films) forget(now time.Time) {
	for name, it := range p.on {
		if !it.plays(now) {
			delete(p.on, name)
		}
	}
}

// Idle is whether no film plays, nor is one paused.
func (s *Server) Idle() bool {
	s.films.mu.Lock()
	defer s.films.mu.Unlock()
	s.films.forget(s.box.now())
	return len(s.films.on) == 0
}

// NoNew lets those that play go on, and starts no other.
func (s *Server) NoNew() {
	s.films.mu.Lock()
	defer s.films.mu.Unlock()
	s.films.last = true
}
