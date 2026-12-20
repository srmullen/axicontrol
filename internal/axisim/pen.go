//go:build unix

package axisim

// Pen modes: the print page's Toggle, Cycle and Align.

// toggle flips the pen.
func toggle(req deviceRequest) error {
	return req.st.update(func(s *State) error {
		if s.Pen == PenUp {
			s.Pen = PenDown
		} else {
			s.Pen = PenUp
		}
		return nil
	})
}

// cycle lowers then raises the pen, so it always ends up.
func cycle(req deviceRequest) error {
	return req.st.update(func(s *State) error {
		s.Pen = PenUp
		return nil
	})
}

// align powers down the motors and raises the pen, so the carriage can be
// pushed by hand.
func align(req deviceRequest) error {
	return req.st.update(func(s *State) error {
		s.MotorsOn = false
		s.Pen = PenUp
		return nil
	})
}
