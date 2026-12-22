package mindmap

import "fmt"

// The page's words, in the app's two languages.
var texts = map[string][2]string{
	"Mindmap":              {"MD 转导图", "MD to map"},
	"Mindmap Sub":          {"把 Markdown 的标题层级画成图", "A markdown file as a map"},
	"Open File":            {"打开", "Open"},
	"Open Markdown":        {"打开 Markdown 文件", "Open a markdown file"},
	"No File Yet":          {"还没有打开文件", "No file open"},
	"Empty Hint":           {"先打开一个 Markdown 文件，标题和列表会变成图上的节点", "Open a markdown file: its headings and lists become nodes"},
	"Reload":               {"重读", "Reload"},
	"Close":                {"关闭", "Close"},
	"Expand All":           {"展开", "Expand"},
	"Collapse All":         {"折叠", "Collapse"},
	"Hint Collapse":        {"把各分支收起来，只留一级", "Fold the branches, keeping one level"},
	"Zoom In":              {"放大", "Zoom in"},
	"Zoom Out":             {"缩小", "Zoom out"},
	"Export":               {"导出", "Export"},
	"Palette Accent":       {"跟随主题色", "App accent"},
	"Palette Rainbow":      {"彩虹", "Rainbow"},
	"Palette Ocean":        {"深海", "Ocean"},
	"Palette Forest":       {"森林", "Forest"},
	"Palette Sunset":       {"日落", "Sunset"},
	"Palette Candy":        {"糖果", "Candy"},
	"Palette Morandi":      {"莫兰迪", "Morandi"},
	"Palette Neon":         {"霓虹", "Neon"},
	"Palette Retro":        {"复古", "Retro"},
	"Palette Business":     {"商务", "Business"},
	"Palette Mono":         {"极简灰", "Mono"},
	"Format SVG":           {"SVG 矢量图", "SVG vector"},
	"Format PNG":           {"PNG 图片", "PNG image"},
	"Format JPEG":          {"JPEG 图片", "JPEG image"},
	"Format HTML":          {"HTML 网页", "HTML page"},
	"Format Outline":       {"大纲 Markdown", "Markdown outline"},
	"Link Curve":           {"曲线", "Curve"},
	"Link Curve Dashed":    {"曲线 · 虚线", "Curve, dashed"},
	"Link Elbow":           {"直角折线", "Elbow"},
	"Link Elbow Dashed":    {"直角 · 虚线", "Elbow, dashed"},
	"Link Straight":        {"直线", "Straight"},
	"Link Straight Dashed": {"直线 · 虚线", "Straight, dashed"},
	"Err Format":           {"不支持的导出格式", "That format is not supported"},
	"Err No Render":        {"无法离屏渲染图片", "The picture could not be drawn"},
	"Recent":               {"最近打开", "Recent"},
	"Forget":               {"从列表里删除", "Remove from the list"},
	"Nodes Count":          {"%d 个节点", "%d nodes"},
	"Folded Count":         {"已折叠 %d 项", "%d folded"},
	"Err Read":             {"读取失败: %s", "Cannot read it: %s"},
	"Err Parse":            {"这个文件里没有可以画成图的内容", "There is nothing in this file to draw"},
	"Exported":             {"已导出到 %s", "Exported to %s"},
	"Err Export":           {"导出失败: %s", "The export failed: %s"},
	"Hint Fold":            {"点节点折叠或展开", "Click a node to fold it"},
	"Export Name":          {"导出的文件", "The exported file"},
	"Reload Hint":          {"文件改动后重新读取", "Read the file again after it changed"},
}

var currentLang = "zh"

func setLang(lang string) { currentLang = lang }

// T is a word of the page in the app's language.
func T(key string) string {
	t, ok := texts[key]
	if !ok {
		return key
	}
	if currentLang == "en" {
		return t[1]
	}
	return t[0]
}

// Tf is T with the format's arguments filled in.
func Tf(key string, args ...any) string { return fmt.Sprintf(T(key), args...) }
