package mdpage

import "fmt"

// The page's words, in the app's two languages.
var texts = map[string][2]string{
	"MD Page":           {"MD 渲染网页", "MD to page"},
	"Untitled":          {"未命名", "Untitled"},
	"Open":              {"打开", "Open"},
	"Open Markdown":     {"打开 Markdown 文件", "Open a markdown file"},
	"Markdown Files":    {"Markdown 文件", "Markdown files"},
	"All Files":         {"所有文件", "All files"},
	"Save":              {"保存", "Save"},
	"Empty Page":        {"还没有内容", "Nothing yet"},
	"Empty Page Hint":   {"左边写 Markdown，右边就会长出这一页", "Write Markdown on the left and the page appears here"},
	"Source Hint":       {"在这里粘贴 Markdown，右侧是粘贴到平台的样式", "Paste Markdown here: the right shows what a platform keeps"},
	"Copied To":         {"已复制（%s），去粘贴", "Copied for %s: paste it"},
	"Copy Rich":         {"复制富文本", "Copy rich"},
	"Copy Rich Hint":    {"粘到公众号/知乎/掘金的编辑器里，样式会保留", "Paste into WeChat, Zhihu or Juejin: the styles stay"},
	"Copy Text":         {"复制纯文本", "Copy text"},
	"Save HTML":         {"存为网页", "Save page"},
	"Copied Rich":       {"已复制，去编辑器里粘贴", "Copied: paste it in the editor"},
	"Copied Text":       {"已复制为纯文本", "Copied as text"},
	"Err Empty":         {"先写点内容", "Write something first"},
	"Err Read":          {"读取失败: %s", "Cannot read it: %s"},
	"Err Copy":          {"复制失败: %s", "The copy failed: %s"},
	"Err Export":        {"保存失败: %s", "The save failed: %s"},
	"Saved":             {"已保存 %s", "Saved %s"},
	"Platform Web":      {"网页（通用）", "Web (general)"},
	"Platform WeChat":   {"微信公众号", "WeChat"},
	"Platform Zhihu":    {"知乎", "Zhihu"},
	"Platform Toutiao":  {"头条号", "Toutiao"},
	"Platform Juejin":   {"掘金 / CSDN（Markdown）", "Juejin / CSDN (Markdown)"},
	"Template Article":  {"标准", "Article"},
	"Template Magazine": {"杂志", "Magazine"},
	"Template Cards":    {"卡片", "Cards"},
	"Template Guide":    {"清单", "Guide"},
	"Theme Plain":       {"极简白", "Plain"},
	"Theme Classic":     {"古典纸", "Classic"},
	"Theme Business":    {"商务蓝", "Business"},
	"Theme Warm":        {"暖橙", "Warm"},
	"Theme Forest":      {"森系绿", "Forest"},
	"Theme Night":       {"夜间", "Night"},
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
