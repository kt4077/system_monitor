package vpn

import (
	_ "embed"
	"strings"
)

// chinaIPs is the set of address ranges that belong to mainland China,
// taken from APNIC's delegation file. Traffic to them goes direct, the way
// the other clients do it: a Chinese site should not take a detour through
// Tokyo.
//
//go:embed assets/china_ip.txt
var chinaIPs string

var cnCIDRs = parseCIDRList(chinaIPs)

func parseCIDRList(text string) []string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// cnDomains are the sites that answer from abroad as often as from home:
// CDNs, mirrors, and the big portals. They go direct by name, without
// waiting for a lookup.
var cnDomains = []string{
	"domain:cn",
	"domain:baidu.com", "domain:bdstatic.com", "domain:bdimg.com",
	"domain:qq.com", "domain:qpic.cn", "domain:qlogo.cn", "domain:gtimg.cn",
	"domain:weixin.qq.com", "domain:wechat.com",
	"domain:taobao.com", "domain:tmall.com", "domain:alicdn.com", "domain:aliyun.com",
	"domain:alipay.com", "domain:aliyuncs.com", "domain:aliimg.com",
	"domain:jd.com", "domain:360buyimg.com", "domain:jd.hk",
	"domain:bilibili.com", "domain:hdslb.com", "domain:biliapi.net",
	"domain:weibo.com", "domain:sina.com.cn", "domain:sinaimg.cn", "domain:weibo.cn",
	"domain:zhihu.com", "domain:zhimg.com",
	"domain:douyin.com", "domain:bytedance.com", "domain:snssdk.com",
	"domain:ixigua.com", "domain:douban.com", "domain:doubanio.com",
	"domain:163.com", "domain:126.net", "domain:127.net", "domain:netease.com",
	"domain:youku.com", "domain:ykimg.com", "domain:iqiyi.com", "domain:qiyipic.com",
	"domain:meituan.com", "domain:dianping.com", "domain:meituan.net",
	"domain:ctrip.com", "domain:qunar.com", "domain:trip.com",
	"domain:pinduoduo.com", "domain:yangkeduo.com", "domain:pddpic.com",
	"domain:xiaomi.com", "domain:mi.com", "domain:miui.com",
	"domain:huawei.com", "domain:hicloud.com", "domain:vmall.com",
	"domain:csdn.net", "domain:cnblogs.com", "domain:gitee.com",
	"domain:alipayobjects.com", "domain:tencent.com", "domain:myqcloud.com",
	"domain:wechatpay.com", "domain:unionpay.com", "domain:95516.com",
	"domain:gov.cn", "domain:edu.cn", "domain:org.cn", "domain:com.cn",
	"domain:net.cn", "domain:ac.cn", "domain:mil.cn",
	"domain:chinanetcenter.com", "domain:cnzz.com", "domain:umeng.com",
	"domain:jpush.cn", "domain:getui.com", "domain:umengcloud.com",
	"domain:xhscdn.com", "domain:xiaohongshu.com",
	"domain:huya.com", "domain:douyu.com", "domain:kuaishou.com",
	"domain:cmbchina.com", "domain:icbc.com.cn", "domain:ccb.com",
}
