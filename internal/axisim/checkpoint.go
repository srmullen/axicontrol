//go:build unix

package axisim

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/beevik/etree"
)

// Checkpoints: what -o receives. The format is axisim's own: the source
// SVG with one extra <axisim:progress> element as the root's first child,
// so it's still a valid SVG document.

const (
	checkpointNS     = "https://github.com/srmullen/axicontrol/axisim"
	checkpointPrefix = "axisim"
	progressTag      = "progress"
)

// checkpointProgress is the progress metadata a checkpoint carries.
type checkpointProgress struct {
	Scope      plotScope
	File       string
	UnitsDone  int
	UnitsTotal int
}

// complete reports whether every unit was drawn.
func (p checkpointProgress) complete() bool { return p.UnitsDone >= p.UnitsTotal }

// writeCheckpoint writes run's checkpoint to its -o path (if any).
func writeCheckpoint(run plotRun) error {
	if run.outputFile == "" {
		return nil
	}
	data, err := encodeCheckpoint(run.source, checkpointProgress{
		Scope: run.scope, File: run.file, UnitsDone: run.unitsDone, UnitsTotal: run.unitsTotal,
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(run.outputFile, data, 0o644); err != nil {
		return fmt.Errorf("write checkpoint: %w", err)
	}
	return nil
}

// encodeCheckpoint returns source with p added as progress metadata.
func encodeCheckpoint(source []byte, p checkpointProgress) ([]byte, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(source); err != nil {
		return nil, fmt.Errorf("checkpoint: parse source: %w", err)
	}
	root := doc.Root()
	if root == nil {
		return nil, errors.New("checkpoint: source has no root element")
	}
	root.CreateAttr("xmlns:"+checkpointPrefix, checkpointNS)
	el := etree.NewElement(checkpointPrefix + ":" + progressTag)
	el.CreateAttr("mode", p.Scope.Mode)
	if p.Scope.layered() {
		el.CreateAttr("layer", strconv.Itoa(p.Scope.Layer))
	}
	el.CreateAttr("file", p.File)
	el.CreateAttr("units-done", strconv.Itoa(p.UnitsDone))
	el.CreateAttr("units-total", strconv.Itoa(p.UnitsTotal))
	el.CreateAttr("complete", strconv.FormatBool(p.complete()))
	root.InsertChildAt(0, el)
	return doc.WriteToBytes()
}

// decodeCheckpoint is encodeCheckpoint's inverse: it returns the source
// document (progress metadata removed) and the progress it carried.
// res_plot (resume) is its caller.
func decodeCheckpoint(data []byte) ([]byte, checkpointProgress, error) {
	var p checkpointProgress
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(data); err != nil {
		return nil, p, fmt.Errorf("checkpoint: parse: %w", err)
	}
	root := doc.Root()
	if root == nil {
		return nil, p, errors.New("checkpoint: no root element")
	}
	el := root.SelectElement(checkpointPrefix + ":" + progressTag)
	if el == nil {
		return nil, p, errors.New("checkpoint: no axisim progress metadata")
	}
	p.Scope.Mode = el.SelectAttrValue("mode", "")
	p.File = el.SelectAttrValue("file", "")
	var err error
	ints := map[string]*int{"units-done": &p.UnitsDone, "units-total": &p.UnitsTotal}
	if p.Scope.layered() {
		ints["layer"] = &p.Scope.Layer
	}
	for name, dst := range ints {
		if *dst, err = strconv.Atoi(el.SelectAttrValue(name, "")); err != nil {
			return nil, p, fmt.Errorf("checkpoint: bad %s: %w", name, err)
		}
	}
	root.RemoveChild(el)
	root.RemoveAttr("xmlns:" + checkpointPrefix)
	source, err := doc.WriteToBytes()
	return source, p, err
}
