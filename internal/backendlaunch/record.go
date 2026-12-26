package backendlaunch

import "sync"

type Profile[P any] interface {
	Installation() Installation
	Equal(other P) bool
}

type Running struct {
	Installation Installation
	Launch       uint64
}

type Drift struct {
	Running           Running
	OtherInstallation bool
	OtherProfile      bool
}

type Record[P Profile[P]] struct {
	mu      sync.Mutex
	profile P
	launch  uint64
	running bool
}

func (record *Record[P]) Begin(profile P) (end func()) {
	record.mu.Lock()
	defer record.mu.Unlock()
	record.profile = profile
	record.running = true
	record.launch++
	begun := record.launch
	return func() {
		record.mu.Lock()
		defer record.mu.Unlock()
		if record.launch == begun {
			record.running = false
		}
	}
}

func (record *Record[P]) End() {
	record.mu.Lock()
	defer record.mu.Unlock()
	record.running = false
}

func (record *Record[P]) Profile() (P, bool) {
	record.mu.Lock()
	defer record.mu.Unlock()
	return record.profile, record.running
}

func (record *Record[P]) Running() (Running, bool) {
	record.mu.Lock()
	defer record.mu.Unlock()
	return record.runningLocked(), record.running
}

func (record *Record[P]) DriftFrom(current P) Drift {
	record.mu.Lock()
	defer record.mu.Unlock()
	if !record.running {
		return Drift{}
	}
	return Drift{
		Running:           record.runningLocked(),
		OtherInstallation: record.profile.Installation() != current.Installation(),
		OtherProfile:      !record.profile.Equal(current),
	}
}

func (record *Record[P]) runningLocked() Running {
	return Running{Installation: record.profile.Installation(), Launch: record.launch}
}
