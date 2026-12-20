//go:build unix

package axisim

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// maxCallLog bounds State.Calls; the oldest entries are dropped first.
const maxCallLog = 50

// Pen is the pen's position.
type Pen string

const (
	PenUp   Pen = "up"
	PenDown Pen = "down"
)

// Point is a position in mm from the machine's physical home corner.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// State is everything the simulated AxiDraw holds between calls, as
// written to the state file.
type State struct {
	MotorsOn bool `json:"motors_on"`
	Pen      Pen  `json:"pen"`
	// TruePosition is where the carriage really is (see True Position in
	// CONTEXT.md).
	TruePosition Point `json:"true_position"`
	// Origin is where the motors were last enabled (see Origin in
	// CONTEXT.md).
	Origin    Point `json:"origin"`
	Connected bool  `json:"connected"`
	// FailNext is the injected failure the next device call consumes, or
	// nil when none is pending.
	FailNext *pendingFailure `json:"fail_next"`
	// Plot is the running plot, or nil when none is running.
	Plot  *runningPlot `json:"plot"`
	Calls []callRecord `json:"calls"`
}

// callRecord is one device call in the call log.
type callRecord struct {
	Argv     []string  `json:"argv"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	ExitCode int       `json:"exit_code"`
	Outcome  string    `json:"outcome"`
}

// powerOnState is a fresh device: motors off, pen up, carriage and Origin
// at the corner, connected.
func powerOnState() State {
	return State{Pen: PenUp, Connected: true, Calls: []callRecord{}}
}

func (s *State) logCall(r callRecord) {
	s.Calls = append(s.Calls, r)
	if over := len(s.Calls) - maxCallLog; over > 0 {
		s.Calls = s.Calls[over:]
	}
}

// store is the state file. Every access holds an exclusive lock on a
// sibling lock file, so concurrent axisim processes never interleave a
// read-modify-write; writes replace the file atomically.
type store struct {
	path string
}

// load returns the current state (a fresh device if there's no file yet).
func (st *store) load() (State, error) {
	var s State
	err := st.update(func(cur *State) error {
		s = *cur
		return errSkipWrite
	})
	return s, err
}

// errSkipWrite, returned from an update func, ends it without writing.
var errSkipWrite = errors.New("skip write")

// update runs fn on the current state under the lock and saves the result,
// unless fn returns an error (errSkipWrite saves nothing and isn't an
// error). A missing state file is created as a fresh device.
func (st *store) update(fn func(*State) error) error {
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	unlock, err := lockFile(st.path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	s, created, err := st.read()
	if err != nil {
		return err
	}
	switch err := fn(&s); {
	case errors.Is(err, errSkipWrite):
		if !created {
			return nil
		}
	case err != nil:
		return err
	}
	return st.write(s)
}

func (st *store) read() (State, bool, error) {
	data, err := os.ReadFile(st.path)
	if errors.Is(err, fs.ErrNotExist) {
		return powerOnState(), true, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("read state: %w", err)
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, false, fmt.Errorf("parse state %s: %w", st.path, err)
	}
	return s, false, nil
}

func (st *store) write(s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	if err := os.Rename(tmp, st.path); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	return nil
}
