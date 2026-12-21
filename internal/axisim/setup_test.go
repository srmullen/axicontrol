//go:build unix

package axisim_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ok runs a device call and requires it to succeed.
func (s *sim) ok(args ...string) {
	s.t.Helper()
	r := s.run(args...)
	require.Equal(s.t, 0, r.code, r.out)
}

func TestToggleFlipsThePen(t *testing.T) {
	s := newSim(t)

	s.ok("--mode", "toggle")
	assert.Equal(t, "down", s.state().Pen)

	s.ok("--mode", "toggle")
	assert.Equal(t, "up", s.state().Pen)
}

func TestCycleEndsWithThePenUp(t *testing.T) {
	s := newSim(t)
	s.ok("--mode", "toggle")
	require.Equal(t, "down", s.state().Pen)

	s.ok("--mode", "cycle")

	assert.Equal(t, "up", s.state().Pen)
}

func TestAlignPowersDownMotorsAndRaisesPen(t *testing.T) {
	s := newSim(t)
	s.ok("--mode", "manual", "--manual_cmd", "enable_xy")
	s.ok("--mode", "toggle")

	s.ok("--mode", "align")

	st := s.state()
	assert.False(t, st.MotorsOn)
	assert.Equal(t, "up", st.Pen)
}

func manual(cmd string, extra ...string) []string {
	return append([]string{"--mode", "manual", "--manual_cmd", cmd}, extra...)
}

func TestEnableAndDisableMotors(t *testing.T) {
	s := newSim(t)

	s.ok(manual("enable_xy")...)
	assert.True(t, s.state().MotorsOn)

	s.ok(manual("disable_xy")...)
	assert.False(t, s.state().MotorsOn)
}

func TestWalksAddDistanceToTruePosition(t *testing.T) {
	s := newSim(t)
	s.ok(manual("enable_xy")...)

	s.ok(manual("walk_x", "--dist", "12.5")...)
	s.ok(manual("walk_y", "--dist", "30")...)
	s.ok(manual("walk_x", "--dist", "-2.5")...)

	st := s.state()
	assert.Equal(t, point{10, 30}, st.TruePosition)
	assert.Equal(t, point{0, 0}, st.Origin)
	assert.True(t, st.MotorsOn)
}

func TestPositionsAreNotClamped(t *testing.T) {
	s := newSim(t)
	s.ok(manual("enable_xy")...)

	s.ok(manual("walk_x", "--dist", "-50")...)
	s.ok(manual("walk_y", "--dist", "5000")...)

	assert.Equal(t, point{-50, 5000}, s.state().TruePosition)
}

func TestWalkHomeReturnsToTheOriginNotTheCorner(t *testing.T) {
	s := newSim(t)
	s.ok(manual("walk_x", "--dist", "40")...)
	s.ok(manual("disable_xy")...)
	s.ok(manual("enable_xy")...) // Origin now (40, 0)
	s.ok(manual("walk_y", "--dist", "25")...)

	s.ok(manual("walk_home")...)

	st := s.state()
	assert.Equal(t, point{40, 0}, st.TruePosition)
	assert.Equal(t, point{40, 0}, st.Origin)
}

func TestMoveWithMotorsOffPowersThemAndSetsOrigin(t *testing.T) {
	for _, move := range [][]string{
		manual("walk_x", "--dist", "5"),
		manual("walk_y", "--dist", "5"),
		manual("walk_home"),
	} {
		t.Run(move[3], func(t *testing.T) {
			s := newSim(t)
			s.ok(manual("enable_xy")...)
			s.ok(manual("walk_x", "--dist", "20")...)
			s.ok(manual("walk_y", "--dist", "10")...)
			s.ok(manual("disable_xy")...)

			s.ok(move...)

			st := s.state()
			assert.True(t, st.MotorsOn)
			assert.Equal(t, point{20, 10}, st.Origin, "Origin is the pre-move True Position")
		})
	}
}

func TestUnknownManualCommandIsNotSimulated(t *testing.T) {
	r := newSim(t).run(manual("raise_pen")...)

	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.out, "not simulated by axisim")
}

func TestHandMoveMovesOnlyTheTruePosition(t *testing.T) {
	s := newSim(t)

	r := s.run("sim", "hand-move", "--dx", "15", "--dy", "-4.5")

	require.Equal(t, 0, r.code, r.out)
	st := s.state()
	assert.Equal(t, point{15, -4.5}, st.TruePosition)
	assert.Equal(t, point{0, 0}, st.Origin)
	assert.False(t, st.MotorsOn)
	assert.Empty(t, st.Calls, "sim commands aren't device calls")
}

func TestHandMoveIsRefusedWhileMotorsAreOn(t *testing.T) {
	s := newSim(t)
	s.ok(manual("enable_xy")...)

	r := s.run("sim", "hand-move", "--dx", "15", "--dy", "5")

	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.out, "motors")
	assert.Equal(t, point{0, 0}, s.state().TruePosition)
}

func TestHandMoveRejectsBadArguments(t *testing.T) {
	for name, args := range map[string][]string{
		"no args":     {},
		"missing dy":  {"--dx", "1"},
		"not number":  {"--dx", "a", "--dy", "1"},
		"unknown arg": {"--dx", "1", "--dy", "1", "--dz", "1"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSim(t).run(append([]string{"sim", "hand-move"}, args...)...)
			assert.NotEqual(t, 0, r.code, r.out)
		})
	}
}

// Re-enabled after a hand move: (0, 0) is no longer the corner.
func TestHandMoveThenEnableMovesTheOrigin(t *testing.T) {
	s := newSim(t)
	s.ok(manual("enable_xy")...)
	s.ok(manual("walk_x", "--dist", "10")...)
	s.ok("--mode", "align")
	require.Equal(t, 0, s.run("sim", "hand-move", "--dx", "30", "--dy", "20").code)

	s.ok(manual("enable_xy")...)
	s.ok(manual("walk_y", "--dist", "5")...)
	s.ok(manual("walk_home")...)

	st := s.state()
	assert.Equal(t, point{40, 20}, st.Origin)
	assert.Equal(t, point{40, 20}, st.TruePosition)
}

func TestEachSetupCallIsLogged(t *testing.T) {
	s := newSim(t)
	calls := [][]string{
		{"--mode", "toggle"},
		{"--mode", "cycle"},
		{"--mode", "align"},
		manual("enable_xy"),
		manual("walk_x", "--dist", "1"),
		manual("walk_y", "--dist", "1"),
		manual("walk_home"),
		manual("disable_xy"),
	}
	for _, c := range calls {
		s.ok(c...)
	}

	logged := s.state().Calls
	require.Len(t, logged, len(calls))
	for i, c := range calls {
		assert.Equal(t, c, logged[i].Argv)
		assert.Equal(t, 0, logged[i].ExitCode)
	}
}
