package mdpage

// A platform is where a copy goes, and what that editor keeps of a paste.
// The rules are not preferences: each one is something a platform drops, so
// the page writes it another way from the start.
type platform struct {
	key  string
	name string // the dictionary key of its name
	// markdown copies the source itself: the editors of these sites read
	// Markdown, and an HTML paste lands there as unstyled text.
	markdown bool
	// nativeLists keeps ul/ol: the platforms that rebuild them keep their
	// numbers, the others lose them, so those get the marks written out.
	nativeLists bool
	// richHeadings uses h1 to h4: 头条号 drops them, and bold paragraphs
	// read better than nothing.
	richHeadings bool
	// backgrounds paints the tint behind quotes and table headers.
	backgrounds bool
	// radius rounds corners: 公众号 and 头条号 drop it.
	radius bool
	// zebra stripes every other table row.
	zebra bool
	// borders draws the lines of a table.
	borders bool
}

// platforms are the choices, the general page first.
func platforms() []platform {
	return []platform{
		{key: "web", name: "Platform Web", nativeLists: true, richHeadings: true,
			backgrounds: true, radius: true, zebra: true, borders: true},
		{key: "wechat", name: "Platform WeChat", nativeLists: false, richHeadings: true,
			backgrounds: true, radius: false, zebra: false, borders: true},
		{key: "zhihu", name: "Platform Zhihu", nativeLists: true, richHeadings: true,
			backgrounds: false, radius: true, zebra: false, borders: true},
		{key: "toutiao", name: "Platform Toutiao", nativeLists: false, richHeadings: false,
			backgrounds: false, radius: false, zebra: false, borders: false},
		{key: "juejin", name: "Platform Juejin", markdown: true},
	}
}

// platformCount is how many there are.
func platformCount() int { return len(platforms()) }

// platformAt is one of them, the general page for an unknown index.
func platformAt(i int) platform {
	all := platforms()
	if i < 0 || i >= len(all) {
		return all[0]
	}
	return all[i]
}
