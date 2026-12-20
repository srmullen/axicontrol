package axisim_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDisconnectedDeviceCallsFailAsNotFound(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "disconnect")

	for _, args := range [][]string{
		{"--mode", "toggle"},
		manual("enable_xy"),
		{writeSVG(t, layeredSVG), "--mode", "plot"},
	} {
		r := s.run(args...)
		assert.NotEqual(t, 0, r.code, "%v: %s", args, r.out)
		assert.Contains(t, r.out, "AxiDraw not found", args)
	}
	st := s.state()
	assert.False(t, st.Connected)
	assert.False(t, st.MotorsOn)
	assert.Equal(t, "up", st.Pen)
}

func TestSysinfoReportsNotConnectedAndFails(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "disconnect")

	r := s.run("--mode", "sysinfo")

	assert.NotEqual(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "not connected")
}

func TestReconnectRestoresBehaviourWithoutResettingState(t *testing.T) {
	s := newSim(t)
	s.ok(manual("enable_xy")...)
	s.ok(manual("walk_x", "--dist", "12")...)
	s.ok("sim", "disconnect")

	s.ok("sim", "reconnect")

	st := s.state()
	assert.True(t, st.Connected)
	assert.True(t, st.MotorsOn)
	assert.Equal(t, point{X: 12}, st.TruePosition)
	s.ok("--mode", "toggle")
}

func TestFailNextFailsOnlyTheNextCallWithNoStateChange(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "fail-next", "--message", "servo jammed")

	r := s.run(manual("enable_xy")...)

	assert.NotEqual(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "servo jammed")
	assert.False(t, s.state().MotorsOn)

	s.ok(manual("enable_xy")...)
	assert.True(t, s.state().MotorsOn)
}

func TestFailNextHasADefaultMessage(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "fail-next")

	r := s.run("--mode", "toggle")

	assert.NotEqual(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "fail-next")
	assert.Equal(t, "up", s.state().Pen)
}

func TestFailNextAfterFailsAPlotPartwayAwayFromTheOrigin(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "fail-next", "--after", "2", "--message", "lost steps")

	r := s.run(writeSVG(t, layeredSVG), "--mode", "plot")

	assert.NotEqual(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "lost steps")
	st := s.state()
	assert.Equal(t, "up", st.Pen)
	assert.NotEqual(t, st.Origin, st.TruePosition)
	assert.Nil(t, st.Plot)
	assert.Contains(t, r.out, "2 of 5", "should fail after exactly 2 units")

	s.ok(writeSVG(t, layeredSVG), "--mode", "plot")
}

func TestFailNextAfterIsIgnoredOnANonPlotCall(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "fail-next", "--after", "3")

	r := s.run(manual("enable_xy")...)

	assert.NotEqual(t, 0, r.code, r.out)
	assert.False(t, s.state().MotorsOn)
	s.ok(manual("enable_xy")...)
}

func TestSimCommandsAreNeverBlocked(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "disconnect")
	s.ok("sim", "fail-next")

	s.ok("sim", "state")
	s.ok("sim", "hand-move", "--dx", "1", "--dy", "1")
	s.ok("sim", "reconnect")
	s.ok("sim", "reset")
}
