package rule

import "strings"

// knownTLDText 已知顶级域白名单（小写、空格分隔）：ISO 3166-1 两位国家/地区顶级域
// 加上常用通用顶级域。用于拒绝把配置键、版本号等「伪域名」误判为 DOMAIN
// （如 batch.schema.version 的 version 不是顶级域，对齐 docs/07 NG-06）。
const knownTLDText = `
ac ad ae af ag ai al am ao aq ar as at au aw ax az
ba bb bd be bf bg bh bi bj bm bn bo br bs bt bw by bz
ca cc cd cf cg ch ci ck cl cm cn co cr cu cv cw cx cy cz
de dj dk dm do dz
ec ee eg er es et eu
fi fj fk fm fo fr
ga gb gd ge gf gg gh gi gl gm gn gp gq gr gs gt gu gw gy
hk hm hn hr ht hu
id ie il im in io iq ir is it
je jm jo jp
ke kg kh ki km kn kp kr kw ky kz
la lb lc li lk lr ls lt lu lv ly
ma mc md me mg mh mk ml mm mn mo mp mq mr ms mt mu mv mw mx my mz
na nc ne nf ng ni nl no np nr nu nz
om
pa pe pf pg ph pk pl pm pn pr ps pt pw py
qa
re ro rs ru rw
sa sb sc sd se sg sh si sk sl sm sn so sr ss st su sv sx sy sz
tc td tf tg th tj tk tl tm tn to tp tr tt tv tw tz
ua ug uk um us uy uz
va vc ve vg vi vn vu
wf ws
ye yt
za zm zw
aero app arpa art asia bank bar biz blog bot buzz cat cfd club cloud com coop cyou
date dev download edu email faith fun gov icu idv info insurance int jobs life live
loan ltd men mil mobile monster museum name net news online org page party post pro
racing rest review sbs science shop site space store stream tech tel today top
trade travel vip webcam website wiki win work world xyz zone
`

// knownTLDs 顶级域白名单集合。
var knownTLDs = func() map[string]bool {
	m := make(map[string]bool)
	for _, t := range strings.Fields(knownTLDText) {
		m[t] = true
	}
	return m
}()
