package mdpage

// A template is the shape of the page, as a theme is its colour: the same
// Markdown laid out for a different way of reading.
type template struct {
	key  string
	name string // the dictionary key of its name
	// serif sets the page in a serif face, for long reads.
	serif bool
	// titleBlock centres the title and puts a rule under it, as a magazine
	// page opens.
	titleBlock bool
	// dropCap swells the first letter of the opening paragraph.
	dropCap bool
	// sectionCards puts each section in a card of its own.
	sectionCards bool
	// numberedSections marks each section with its number, as 01, 02.
	numberedSections bool
	// tight closes the gaps, for a page read on a phone.
	tight bool
}

// templates are the choices, the plain one first.
func templates() []template {
	return []template{
		{key: "article", name: "Template Article"},
		{key: "magazine", name: "Template Magazine", serif: true, titleBlock: true, dropCap: true},
		{key: "cards", name: "Template Cards", sectionCards: true},
		{key: "guide", name: "Template Guide", numberedSections: true, tight: true},
	}
}

// templateCount is how many there are.
func templateCount() int { return len(templates()) }

// templateAt is one of them, the plain one for an unknown index.
func templateAt(i int) template {
	all := templates()
	if i < 0 || i >= len(all) {
		return all[0]
	}
	return all[i]
}

// gap is the room between blocks, in points, as the template sets it.
func (tp template) gap() float32 {
	if tp.tight {
		return 14
	}
	return 20
}
