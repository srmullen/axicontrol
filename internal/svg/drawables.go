package svg

import (
	"strings"

	"github.com/beevik/etree"
)

// drawableTags are the elements a plotter draws.
var drawableTags = map[string]bool{
	"path": true, "line": true, "polyline": true, "polygon": true,
	"rect": true, "circle": true, "ellipse": true,
}

// nonRenderedTags hold content that's only referenced, never drawn where
// it sits, so drawables inside them aren't counted.
var nonRenderedTags = map[string]bool{
	"defs": true, "clippath": true, "mask": true, "marker": true,
	"pattern": true, "symbol": true, "metadata": true,
}

// Drawable is one drawable element (path, line, polyline, polygon, rect,
// circle or ellipse), in document order, with the Layer it belongs to.
// InLayer is false for an element outside every layer group, or one whose
// layer-group ancestors don't all carry the same number (an unnumbered
// layer, or a sublayer numbered differently from its parent) — the same
// rule IsolateLayer applies, so Layer N's drawables are exactly the
// layered drawables IsolateLayer(N) keeps (both walks decide membership
// with layerScope).
type Drawable struct {
	Tag     string
	Layer   int
	InLayer bool
}

// Drawables parses data and lists its drawable elements with their Layer.
func Drawables(data []byte) ([]Drawable, error) {
	doc, err := parseSVGDocument(data)
	if err != nil {
		return nil, err
	}
	var out []Drawable
	collectDrawables(doc.Root(), layerScope{}, &out)
	return out, nil
}

func collectDrawables(e *etree.Element, scope layerScope, out *[]Drawable) {
	for _, child := range e.ChildElements() {
		tag := lowerTag(child)
		if nonRenderedTags[tag] {
			continue
		}
		if drawableTags[tag] {
			d := Drawable{Tag: tag}
			d.Layer, d.InLayer = scope.layer()
			*out = append(*out, d)
			continue
		}
		childScope := scope
		if isLayerGroup(child) {
			childScope = scope.enter(child)
		}
		collectDrawables(child, childScope, out)
	}
}

func lowerTag(e *etree.Element) string { return strings.ToLower(e.Tag) }
