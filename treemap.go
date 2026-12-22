package main

type tmTile struct {
	X, Y, W, H float32
	Node       *diskNode
}

type tmItem struct {
	n    *diskNode
	area float32
}

// layoutTreemap lays nodes out as squarified rectangles filling w×h, largest
// first, as disk analyzers draw a folder.
func layoutTreemap(nodes []*diskNode, w, h float32) []tmTile {
	if w <= 0 || h <= 0 || len(nodes) == 0 {
		return nil
	}
	var items []tmItem
	var total int64
	for _, n := range nodes {
		if n.Size > 0 {
			items = append(items, tmItem{n: n})
			total += n.Size
		}
	}
	if total == 0 {
		return nil
	}
	area := w * h
	for i := range items {
		items[i].area = float32(float64(items[i].n.Size) / float64(total) * float64(area))
	}
	var out []tmTile
	var rec func(items []tmItem, x, y, w, h float32)
	rec = func(items []tmItem, x, y, w, h float32) {
		if len(items) == 0 || w <= 0 || h <= 0 {
			return
		}
		if len(items) == 1 {
			out = append(out, tmTile{X: x, Y: y, W: w, H: h, Node: items[0].n})
			return
		}
		row := []tmItem{items[0]}
		rowArea := items[0].area
		best := tmWorst(row, rowArea, w, h)
		i := 1
		for i < len(items) {
			cand := append(append([]tmItem{}, row...), items[i])
			candArea := rowArea + items[i].area
			worst := tmWorst(cand, candArea, w, h)
			if worst > best {
				break
			}
			row = cand
			rowArea = candArea
			best = worst
			i++
		}
		if w >= h {
			colW := rowArea / h
			if colW <= 0 {
				return
			}
			yy := y
			for _, it := range row {
				hh := it.area / colW
				out = append(out, tmTile{X: x, Y: yy, W: colW, H: hh, Node: it.n})
				yy += hh
			}
			rec(items[i:], x+colW, y, w-colW, h)
		} else {
			rowH := rowArea / w
			if rowH <= 0 {
				return
			}
			xx := x
			for _, it := range row {
				ww := it.area / rowH
				out = append(out, tmTile{X: xx, Y: y, W: ww, H: rowH, Node: it.n})
				xx += ww
			}
			rec(items[i:], x, y+rowH, w, h-rowH)
		}
	}
	rec(items, 0, 0, w, h)
	return out
}

func tmWorst(row []tmItem, rowArea, w, h float32) float32 {
	if rowArea <= 0 {
		return 1e9
	}
	worst := float32(0)
	if w >= h {
		colW := rowArea / h
		if colW <= 0 {
			return 1e9
		}
		for _, it := range row {
			hh := it.area / colW
			if hh <= 0 {
				return 1e9
			}
			a := max(colW/hh, hh/colW)
			if a > worst {
				worst = a
			}
		}
		return worst
	}
	rowH := rowArea / w
	if rowH <= 0 {
		return 1e9
	}
	for _, it := range row {
		ww := it.area / rowH
		if ww <= 0 {
			return 1e9
		}
		a := max(ww/rowH, rowH/ww)
		if a > worst {
			worst = a
		}
	}
	return worst
}
