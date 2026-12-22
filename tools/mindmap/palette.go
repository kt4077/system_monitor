package mindmap

import "github.com/egoist/mygo/ui"

// A palette colours the branches of a map: every child of the root takes the
// next colour, and everything under it keeps it, so a reader can follow one
// branch with the eye. The sets follow the ones the mind map apps ship, toned
// to keep their tint readable on a white page and on a dark one.
type palette struct {
	key  string
	name string // the dictionary key of its name
	hues []ui.Color
}

var (
	blue   = ui.Hex("#3b82f6")
	indigo = ui.Hex("#6366f1")
	violet = ui.Hex("#8b5cf6")
	pink   = ui.Hex("#ec4899")
	red    = ui.Hex("#ef4444")
	orange = ui.Hex("#f97316")
	amber  = ui.Hex("#f59e0b")
	green  = ui.Hex("#10b981")
	teal   = ui.Hex("#14b8a6")
	cyan   = ui.Hex("#06b6d4")
	gray   = ui.Hex("#8e8e93")
)

// palettes are the choices, in the order the menu shows them. The first
// follows the app's accent, so the map belongs to the app it lives in.
func palettes(e Theme) []palette {
	return []palette{
		{"accent", "Palette Accent", []ui.Color{e.Accent}},
		{"rainbow", "Palette Rainbow", []ui.Color{blue, green, amber, pink, violet, teal}},
		{"ocean", "Palette Ocean", []ui.Color{
			ui.Hex("#1e6fd9"), ui.Hex("#2ea3c4"), ui.Hex("#14b8a6"), ui.Hex("#4c6ef5"),
		}},
		{"forest", "Palette Forest", []ui.Color{
			ui.Hex("#2f9e44"), ui.Hex("#66a80f"), ui.Hex("#0ca678"), ui.Hex("#74b816"),
		}},
		{"sunset", "Palette Sunset", []ui.Color{
			ui.Hex("#f76707"), ui.Hex("#e8590c"), ui.Hex("#f03e3e"), ui.Hex("#e64980"),
		}},
		{"candy", "Palette Candy", []ui.Color{
			ui.Hex("#ff8fab"), ui.Hex("#ffb703"), ui.Hex("#4dabf7"), ui.Hex("#b197fc"), ui.Hex("#63e6be"),
		}},
		{"morandi", "Palette Morandi", []ui.Color{
			ui.Hex("#8d9aa8"), ui.Hex("#a89b8c"), ui.Hex("#93a89a"), ui.Hex("#b09aa0"), ui.Hex("#9a9ac4"),
		}},
		{"neon", "Palette Neon", []ui.Color{
			ui.Hex("#00b8d9"), ui.Hex("#d63384"), ui.Hex("#7cb518"), ui.Hex("#f77f00"),
		}},
		{"retro", "Palette Retro", []ui.Color{
			ui.Hex("#a0522d"), ui.Hex("#8d6346"), ui.Hex("#6b8e23"), ui.Hex("#b5651d"),
		}},
		{"business", "Palette Business", []ui.Color{
			ui.Hex("#1c3d5a"), ui.Hex("#2f6690"), ui.Hex("#3a7ca5"), ui.Hex("#5c8aa8"),
		}},
		{"mono", "Palette Mono", []ui.Color{gray}},
	}
}

// hues returns the colours of the palette chosen, the accent being read from
// the app each frame.
func hues(e Theme, index int) []ui.Color {
	all := palettes(e)
	if index < 0 || index >= len(all) {
		index = 0
	}
	return all[index].hues
}

// branchHue is the colour of the branch a node belongs to: the root's first
// child decides, and every node under it shares it.
func branchHue(colors []ui.Color, root, n *node) ui.Color {
	if len(colors) == 0 {
		return blue
	}
	if n == root || n.parent == nil {
		return colors[0]
	}
	// Climb to the child of the root.
	top := n
	for top.parent != nil && top.parent != root {
		top = top.parent
	}
	if top.parent != root {
		return colors[0]
	}
	for i, c := range root.children {
		if c == top {
			return colors[i%len(colors)]
		}
	}
	return colors[0]
}
