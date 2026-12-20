//go:build unix

package axisim

import (
	"fmt"
	"strconv"
	"strings"
)

// call is a parsed axicli-style argv: exactly the options axicontrol
// builds today. Values that don't change the simulation (Plot Settings,
// --model, --penlift, ...) are type-checked and otherwise dropped.
type call struct {
	inputFile  string // optional leading positional
	mode       string
	manualCmd  string
	dist       float64
	layer      int
	outputFile string // -o
	preview    bool
	reportTime bool
	port       string
}

// optionKind is how an option's value is checked.
type optionKind int

const (
	kindBool   optionKind = iota // a flag with no value
	kindString                   // any value
	kindInt                      // a whole number
	kindFloat                    // a number
)

// option describes one accepted axicli option: how its value is checked,
// and (for those the simulation uses) where it's stored.
type option struct {
	kind optionKind
	set  func(c *call, raw string, n float64)
}

// options lists every option axisim accepts, keyed by its spelling on the
// command line. Anything else is rejected as not simulated.
var options = map[string]option{
	"--mode":        {kindString, func(c *call, raw string, _ float64) { c.mode = raw }},
	"--manual_cmd":  {kindString, func(c *call, raw string, _ float64) { c.manualCmd = raw }},
	"--dist":        {kindFloat, func(c *call, _ string, n float64) { c.dist = n }},
	"--layer":       {kindInt, func(c *call, _ string, n float64) { c.layer = int(n) }},
	"-o":            {kindString, func(c *call, raw string, _ float64) { c.outputFile = raw }},
	"--preview":     {kindBool, func(c *call, _ string, _ float64) { c.preview = true }},
	"--report_time": {kindBool, func(c *call, _ string, _ float64) { c.reportTime = true }},
	"--port":        {kindString, func(c *call, raw string, _ float64) { c.port = raw }},
	"--const_speed": {kindBool, nil},
	"--model":       {kindInt, nil},
	"--penlift":     {kindInt, nil},
	// Plot Settings (see plotSettingsIntFields in internal/api).
	"--speed_pendown":  {kindInt, nil},
	"--speed_penup":    {kindInt, nil},
	"--accel":          {kindInt, nil},
	"--pen_pos_down":   {kindInt, nil},
	"--pen_pos_up":     {kindInt, nil},
	"--pen_rate_lower": {kindInt, nil},
	"--pen_rate_raise": {kindInt, nil},
	"--pen_delay_down": {kindInt, nil},
	"--pen_delay_up":   {kindInt, nil},
}

// parseCall parses axicli-style args. An unknown option, a stray
// positional or a missing --mode is errNotSimulated; a badly typed value
// is a plain error.
func parseCall(args []string) (call, error) {
	var c call
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		c.inputFile = args[0]
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		name, raw, hasValue := strings.Cut(args[i], "=")
		opt, ok := options[name]
		if !ok {
			if strings.HasPrefix(name, "-") {
				return c, notSimulated("option %s", name)
			}
			return c, notSimulated("argument %q", args[i])
		}
		if opt.kind == kindBool {
			if hasValue {
				return c, fmt.Errorf("option %s takes no value", name)
			}
		} else if !hasValue {
			if i+1 >= len(args) {
				return c, fmt.Errorf("option %s needs a value", name)
			}
			i++
			raw = args[i]
		}
		n, err := checkValue(opt.kind, raw)
		if err != nil {
			return c, fmt.Errorf("option %s: %w", name, err)
		}
		if opt.set != nil {
			opt.set(&c, raw, n)
		}
	}
	if c.mode == "" {
		return c, notSimulated("call without --mode")
	}
	return c, nil
}

// touchesDevice reports whether the call talks to the device. A --preview
// only simulates: it never touches device state, never waits, and is
// never refused as busy, disconnected or by fail-next.
func (c call) touchesDevice() bool {
	return !c.preview
}

func checkValue(kind optionKind, raw string) (float64, error) {
	switch kind {
	case kindInt:
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 0, fmt.Errorf("%q is not a whole number", raw)
		}
		return float64(n), nil
	case kindFloat:
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a number", raw)
		}
		return n, nil
	}
	return 0, nil
}
