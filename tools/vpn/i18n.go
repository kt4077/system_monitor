package vpn

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// The page's words, in the app's two languages.
var texts = map[string][2]string{
	"Reconnect to switch":    {"重连以切换节点", "Reconnect to switch"},
	"Connect first":          {"请先连接节点", "Connect first"},
	"VPN":                    {"虚拟专用网络", "VPN"},
	"VPN Subtitle":           {"订阅、节点与全局接管", "Subscriptions, nodes and a full tunnel"},
	"Subscriptions":          {"订阅", "Subscriptions"},
	"Add Subscription":       {"添加订阅", "Add subscription"},
	"Subscription URL":       {"订阅链接", "Subscription URL"},
	"Subscription Name":      {"名称", "Name"},
	"Refresh Subscription":   {"更新订阅", "Refresh"},
	"Delete Subscription":    {"删除订阅", "Delete"},
	"Manual Nodes":           {"手动节点", "Manual nodes"},
	"Add Node":               {"添加节点", "Add node"},
	"Manual Hint":            {"服务器、端口与密码，不走订阅", "Server, port and password, without a subscription"},
	"Nodes":                  {"节点", "Nodes"},
	"Search Nodes":           {"搜索节点", "Search nodes"},
	"Test Latency":           {"TCP 延迟", "TCP latency"},
	"Testing":                {"测速中", "Testing"},
	"Log Connected":          {"已连接 · %s", "Connected · %s"},
	"Log Disconnected":       {"已断开", "Disconnected"},
	"Log Failed":             {"连接失败 · %s", "Connection failed · %s"},
	"Log Proxy Set":          {"系统代理 127.0.0.1:%d 已写入", "System proxy 127.0.0.1:%d set"},
	"Log Proxy Cleared":      {"系统代理已取消", "System proxy cleared"},
	"Log Proxy Failed":       {"系统代理设置失败 · %s", "System proxy failed · %s"},
	"Log Sub Added":          {"已添加订阅 · %s（%d 个节点）", "Subscription added · %s (%d nodes)"},
	"Log Sub Updated":        {"已更新订阅 · %s（%d 个节点）", "Subscription updated · %s (%d nodes)"},
	"Log Sub Deleted":        {"已删除订阅", "Subscription deleted"},
	"Log Node Added":         {"已添加节点 · %s", "Node added · %s"},
	"Log Node Updated":       {"已修改节点 · %s", "Node changed · %s"},
	"Log Pinged":             {"测速完成 · %d 个节点", "Latency tested · %d nodes"},
	"Log Tun On":             {"TUN 已开启", "TUN on"},
	"Log Tun Off":            {"TUN 已关闭", "TUN off"},
	"Log Tun Failed":         {"TUN %s", "TUN %s"},
	"Err No Node":            {"先选一个节点", "Choose a node first"},
	"Err Need URL":           {"请填写订阅链接", "The subscription URL is needed"},
	"Err Need Address":       {"请填写服务器和端口", "The server and port are needed"},
	"Err Bad Port":           {"端口无效", "That port is not valid"},
	"Err No Sub":             {"订阅不存在", "No such subscription"},
	"Err Bad URL":            {"订阅链接无效", "That subscription URL is not valid"},
	"Err Sub Status":         {"订阅返回 %s", "The subscription answered %s"},
	"Err Sub Empty":          {"订阅内容为空", "The subscription is empty"},
	"Err No Nodes":           {"没有解析出节点", "No node could be read"},
	"Err Unsupported Proto":  {"不支持的协议: %s", "Unsupported protocol: %s"},
	"Err Bad Config":         {"配置无效: %s", "The engine rejected the configuration: %s"},
	"Err Core Start":         {"内核启动失败: %s", "The engine did not start: %s"},
	"Err No Port":            {"没有空闲端口", "No free local port"},
	"Err No Address":         {"节点缺少地址", "The node has no address"},
	"Err No Method":          {"SS 节点缺少加密方式", "The SS node has no cipher"},
	"Err No Helper":          {"找不到 vpn-helper，请先构建它", "vpn-helper is missing, build it first"},
	"Err Helper Down":        {"连不上特权服务: %s", "The privileged service is not answering: %s"},
	"Err Canceled":           {"已取消授权", "Authorisation was cancelled"},
	"Err Denied":             {"授权被系统拒绝，请从「访达」里直接打开应用后重试", "The system refused the authorisation, open the app from Finder and try again"},
	"Err Install":            {"安装特权服务失败: %s", "Installing the privileged service failed: %s"},
	"Err Helper Start":       {"特权服务没有启动", "The privileged service did not start"},
	"Err No Network Service": {"找不到活动网络服务", "No active network service"},
	"Err TUN Unsupported":    {"TUN 模式目前只在 macOS 上可用", "TUN mode is macOS only for now"},
	"Ago Now":                {"刚刚", "just now"},
	"Ago Minutes":            {"%d 分钟前", "%d min ago"},
	"Ago Hours":              {"%d 小时前", "%d h ago"},
	"Ago Days":               {"%d 天前", "%d d ago"},
	"No Nodes":               {"还没有节点，先添加订阅", "No nodes yet, add a subscription"},
	"No Subs":                {"还没有订阅，点右上角添加", "No subscriptions yet, add one"},
	"No Match":               {"没有匹配的节点", "No node matches"},
	"Connection":             {"连接", "Connection"},
	"Connect":                {"连接", "Connect"},
	"Disconnect":             {"断开", "Disconnect"},
	"Connecting":             {"连接中", "Connecting"},
	"Connected":              {"核心运行中", "Core running"},
	"Disconnected":           {"未连接", "Not connected"},
	"Not Selected":           {"未选择节点", "No node chosen"},
	"TUN Mode":               {"TUN 模式", "TUN mode"},
	"TUN Hint":               {"macOS · 连接后接管 IPv4，需要授权", "macOS · IPv4 after connection, requires permission"},
	"System Proxy":           {"系统代理", "System proxy"},
	"System Proxy Hint":      {"只接管遵循系统代理的程序", "Only apps that follow the system proxy"},
	"CN Direct":              {"国内直连", "China direct"},
	"CN Direct Hint":         {"重连后生效", "Applies on reconnect"},
	"Multiplex":              {"多路复用", "Multiplexing"},
	"Multiplex Hint":         {"多个连接共用一个隧道，重连后生效", "Share a tunnel on next connection"},
	"Log Mux On":             {"多路复用已开启", "Multiplexing on"},
	"Log Mux Off":            {"多路复用已关闭", "Multiplexing off"},
	"Log CnDirect On":        {"国内流量改为直连", "Chinese traffic goes direct"},
	"Log CnDirect Off":       {"国内流量也走节点", "Chinese traffic goes through the node"},
	"Traffic":                {"流量", "Traffic"},
	"Uptime":                 {"已用", "Uptime"},
	"Activity":               {"动态", "Activity"},
	"No Logs":                {"暂无动态", "Nothing yet"},
	"Save":                   {"保存", "Save"},
	"Cancel":                 {"取消", "Cancel"},
	"Delete":                 {"删除", "Delete"},
	"ms":                     {"毫秒", "ms"},
	"Never":                  {"从未更新", "Never"},
	"Expires":                {"到期", "Expires"},
	"Service Missing":        {"特权服务未安装", "Service not installed"},
	"Install Service":        {"安装服务", "Install service"},
	"Service Hint":           {"TUN 模式需要一次管理员授权，安装后常驻", "TUN needs one admin approval, then it stays installed"},
	"Search Placeholder":     {"名称、协议或地址", "Name, protocol or address"},
	"Sub Hint":               {"粘贴服务商给的订阅链接，节点会在添加后解析", "Paste the link your provider gave you, nodes are parsed after adding"},
	"Node Hint":              {"直接填服务器信息，不经过订阅", "Fill in the server directly, without a subscription"},
	"Edit Node":              {"修改节点", "Edit node"},
	"UUID":                   {"UUID", "UUID"},
	"Flow":                   {"Flow", "Flow"},
	"Network":                {"传输", "Transport"},
	"Path":                   {"路径", "Path"},
	"Host Header":            {"Host", "Host"},
	"SNI":                    {"SNI", "SNI"},
	"TLS":                    {"TLS", "TLS"},
	"Public Key":             {"公钥", "Public key"},
	"Short ID":               {"短 ID", "Short ID"},
	"Edit Node Hint":         {"改完保存，正在使用的连接不受影响", "Saving does not touch a connection already running"},
	"Protocol":               {"协议", "Protocol"},
	"Server":                 {"服务器", "Server"},
	"Port":                   {"端口", "Port"},
	"Username":               {"用户名", "Username"},
	"Password":               {"密码", "Password"},
	"Method":                 {"加密方式", "Method"},
	"Need URL":               {"请填写订阅链接", "The subscription URL is needed"},
	"Need Address":           {"请填写服务器和端口", "The server and port are needed"},
}

// The language the tool writes its errors and messages in: the page sets it
// as it draws, and the parts without an Env read it.
var currentLang atomic.Value

func setLang(lang string) { currentLang.Store(lang) }

func langNow() string {
	if v, ok := currentLang.Load().(string); ok {
		return v
	}
	return "zh"
}

// trs is a word in the language in use.
func trs(key string, args ...any) string {
	return fmt.Sprintf(lookup(langNow(), key), args...)
}

// errf is an error in the language in use.
func errf(key string, args ...any) error { return errors.New(trs(key, args...)) }

// T is a word of the page in the app's language.
func (e Env) T(key string) string { return lookup(e.Lang, key) }

// lookup is T without an Env, for the messages the tool writes itself.
func lookup(lang, key string) string {
	t, ok := texts[key]
	if !ok {
		return key
	}
	if lang == "en" {
		return t[1]
	}
	return t[0]
}
