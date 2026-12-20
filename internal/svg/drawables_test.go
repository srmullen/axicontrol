package svg

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const drawablesFixture = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape">
  <defs><path id="unused" d="M0 0"/></defs>
  <rect width="1" height="1"/>
  <g inkscape:groupmode="layer" inkscape:label="1 black">
    <path d="M0 0 L1 1"/>
    <g><circle r="1"/><text>not drawable</text></g>
    <g inkscape:groupmode="layer" inkscape:label="1-sub"><line x2="1"/></g>
    <g inkscape:groupmode="layer" inkscape:label="2 nested"><ellipse rx="1" ry="1"/></g>
  </g>
  <g inkscape:groupmode="layer" inkscape:label="2 red"><polyline points="0,0 1,1"/><polygon points="0,0 1,1 1,0"/></g>
  <g inkscape:groupmode="layer" inkscape:label="unnumbered"><path d="M0 0"/></g>
</svg>`

func TestDrawablesListsEachDrawableElementWithItsLayer(t *testing.T) {
	got, err := Drawables([]byte(drawablesFixture))

	require.NoError(t, err)
	require.Equal(t, []Drawable{
		{Tag: "rect"},
		{Tag: "path", Layer: 1, InLayer: true},
		{Tag: "circle", Layer: 1, InLayer: true},
		{Tag: "line", Layer: 1, InLayer: true},
		// Under Layer 1 but in a sublayer numbered 2: IsolateLayer keeps it
		// for neither, so it belongs to neither.
		{Tag: "ellipse"},
		{Tag: "polyline", Layer: 2, InLayer: true},
		{Tag: "polygon", Layer: 2, InLayer: true},
		{Tag: "path"},
	}, got)
}

// Layer membership agrees with IsolateLayer: Layer N's drawables are
// exactly the drawables inside layer groups that survive isolating N.
func TestDrawablesAgreeWithIsolateLayer(t *testing.T) {
	all, err := Drawables([]byte(drawablesFixture))
	require.NoError(t, err)

	for _, n := range []int{1, 2} {
		isolated, err := IsolateLayer([]byte(drawablesFixture), n)
		require.NoError(t, err)
		kept, err := Drawables(isolated)
		require.NoError(t, err)

		require.Equal(t, inLayer(all, n), inLayer(kept, n), "layer %d", n)
	}
}

func inLayer(ds []Drawable, n int) []string {
	var tags []string
	for _, d := range ds {
		if d.InLayer && d.Layer == n {
			tags = append(tags, d.Tag)
		}
	}
	return tags
}
