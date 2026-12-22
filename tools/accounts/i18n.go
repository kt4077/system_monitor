package accounts

import "fmt"

// The tool's words, in the app's two languages.
var texts = map[string][2]string{
	"Accounts":          {"账号管理", "Accounts"},
	"Set Pass Hint":     {"第一次使用，先设一个主密码：账号会用它加密，只靠数据库打不开", "First time: set a master password. The accounts are sealed with it, so the database alone opens nothing"},
	"Unlock Hint":       {"输入主密码才能查看", "The master password opens the list"},
	"Password":          {"主密码", "Master password"},
	"Show Pass":         {"显示密码", "Show password"},
	"Hide Pass":         {"隐藏密码", "Hide password"},
	"Password Again":    {"再输一次", "Again"},
	"Password Field":    {"密码", "Password"},
	"Create":            {"设置并进入", "Set and enter"},
	"Unlock":            {"解锁", "Unlock"},
	"Lock":              {"锁定", "Lock"},
	"Lock Hint":         {"离开前锁上，密钥从内存里清掉", "Lock before leaving: the key leaves memory"},
	"Lock Remember":     {"密码只用于派生密钥，不会保存；忘记后无法恢复，只能清空重设", "The password is never stored: forgetting it leaves only a reset"},
	"Search":            {"搜索", "Search"},
	"All Accounts":      {"全部账号", "All"},
	"New Group":         {"新建分组", "New group"},
	"Group Name":        {"分组名", "Group name"},
	"New Account":       {"新增账号", "New account"},
	"Edit Account":      {"编辑账号", "Edit account"},
	"Title":             {"名称，例如 阿里云", "Title, as Aliyun"},
	"Login":             {"账号 / 手机号 / 邮箱", "Login"},
	"URL":               {"网址", "URL"},
	"Note":              {"备注", "Note"},
	"Generate":          {"生成", "Generate"},
	"Generate Hint":     {"生成 20 位随机密码", "A random 20-character password"},
	"Save":              {"保存", "Save"},
	"Cancel":            {"取消", "Cancel"},
	"Add":               {"添加", "Add"},
	"Copy":              {"复制", "Copy"},
	"Copy Pass Hint":    {"复制密码到剪贴板", "Copy the password"},
	"Edit":              {"编辑", "Edit"},
	"Delete":            {"删除", "Delete"},
	"Copied":            {"密码已复制", "Password copied"},
	"Saved":             {"已保存", "Saved"},
	"Changed":           {"更新于", "Changed"},
	"No Accounts":       {"还没有账号，右上角新增", "No accounts yet: add one"},
	"Err No Password":   {"还没有设置主密码", "No master password yet"},
	"Err Wrong Pass":    {"主密码不对", "Wrong password"},
	"Err Short Pass":    {"至少 4 位", "At least 4 characters"},
	"Err Pass Mismatch": {"两次输入不一致", "The two do not match"},
	"Err Already Set":   {"主密码已设置", "A password is already set"},
	"Err Locked":        {"已锁定", "Locked"},
	"Err No Title":      {"名称不能为空", "A title is needed"},
}

var currentLang = "zh"

func setLang(lang string) { currentLang = lang }

// T is a word of the tool in the app's language.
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

// Tf is T with the arguments filled in.
func Tf(key string, args ...any) string { return fmt.Sprintf(T(key), args...) }
