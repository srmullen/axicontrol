//go:build unix

package axisim

// Motors, moves and the Origin rule (see Origin in CONTEXT.md).

// enableMotors powers the motors and makes the current True Position the
// Origin, as the hardware does whenever its motors are enabled.
func (s *State) enableMotors() {
	s.MotorsOn = true
	s.Origin = s.TruePosition
}

// startMove readies the motors for any move (walk, walk_home, plot or
// resume): with the motors off it powers them first, which makes the
// current True Position the Origin. Every move must call it before
// changing the True Position.
func (s *State) startMove() {
	if !s.MotorsOn {
		s.enableMotors()
	}
}

// moveBy moves the carriage by (dx, dy). Positions aren't clamped to
// machine travel.
func (s *State) moveBy(dx, dy float64) {
	s.startMove()
	s.TruePosition.X += dx
	s.TruePosition.Y += dy
}

// manualCommand simulates one --manual_cmd.
type manualCommand func(s *State, c call)

// manualCommands maps each simulated --manual_cmd to its handler.
var manualCommands = map[string]manualCommand{
	"enable_xy":  func(s *State, _ call) { s.enableMotors() },
	"disable_xy": func(s *State, _ call) { s.MotorsOn = false },
	"walk_x":     func(s *State, c call) { s.moveBy(c.dist, 0) },
	"walk_y":     func(s *State, c call) { s.moveBy(0, c.dist) },
	"walk_home": func(s *State, _ call) {
		s.startMove()
		s.TruePosition = s.Origin
	},
}

// manual runs --mode manual's --manual_cmd.
func manual(req deviceRequest) error {
	cmd, ok := manualCommands[req.call.manualCmd]
	if !ok {
		return notSimulated("--manual_cmd %q", req.call.manualCmd)
	}
	return req.st.update(func(s *State) error {
		cmd(s, req.call)
		return nil
	})
}
