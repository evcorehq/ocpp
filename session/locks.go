package session

import "sync"

// noUsers is the number of users of a lock that nobody uses.
const noUsers = 0

// stationLock orders the work on one station's session in the process. users
// counts the holders and waiters, so that stationLocks forgets the lock when
// nobody uses it.
type stationLock struct {
	users int
	mu    sync.Mutex
}

// stationLocks holds a lock for each station that is being worked on. The zero
// value has none.
type stationLocks struct {
	locks map[string]*stationLock
	mu    sync.Mutex
}

// hold takes the lock of the station and returns the function that gives it
// back.
func (s *stationLocks) hold(stationID string) func() {
	station := key(stationID)
	lock := s.use(station)

	lock.mu.Lock()

	return func() {
		lock.mu.Unlock()

		s.mu.Lock()
		defer s.mu.Unlock()

		lock.users--
		if lock.users == noUsers {
			delete(s.locks, station)
		}
	}
}

// use returns the lock of the station with one more user.
func (s *stationLocks) use(station string) *stationLock {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.locks == nil {
		s.locks = make(map[string]*stationLock)
	}

	lock, ok := s.locks[station]
	if !ok {
		lock = new(stationLock)
		s.locks[station] = lock
	}

	lock.users++

	return lock
}
