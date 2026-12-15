package search

import (
	"strings"

	"github.com/zriyox/memrc/internal/text"
)

// chatter says whether a word is part of how people talk and not of what they
// talk about. How few memories have a word can't tell: in a store that is all
// Chinese, "the most common cause" in a pasted page is four rare words.
func chatter(t string) bool {
	if everyday[t] || filler[t] || glue(t) {
		return true
	}
	r := []rune(t)
	if text.Wide(r[0]) {
		return len(r) < 2 // the 时 between two English words
	}
	// A letter by itself, or a count, a line number, the seconds of a log.
	return len(r) < 2 || len(r) <= 3 && strings.Trim(t, "0123456789") == ""
}

// glueWords are the characters Chinese holds sentences together with. Two
// characters with one of them are mostly where one word ends and the next
// begins, which is rare and means nothing: 的决 in 的决定.
const glueWords = "的了是我你他她它们这那个一吗呢吧啊呀把被给得地着和与就都也还再又很"

func glue(t string) bool {
	r := []rune(t)
	return len(r) == 2 && text.Wide(r[0]) && strings.ContainsAny(t, glueWords)
}

var everyday = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(everydayEnglish + everydayChinese) {
		m[w] = true
	}
	return m
}()

const everydayEnglish = `
	able about above accept across act active actually add added adding address after again against ago ahead all
	allow allowed allows almost alone along already also although always among another answer anything apply
	around ask asked asking available away back bad based basic because become before begin behind below best
	better between big bit both bring broken build built but by call called calls came cannot case cases cause
	caused causes certain change changed changes check checked choose clean clear close closed come comes coming
	common complete completely copies copy correct could couple create created current currently data date day
	days debug default define depend depends describe detail details did different direct directly done down due
	during each early easy edit either else empty end enough ensure entire error errors even ever every everything
	exactly example except exist existing exists exit expect expected explain extra fact fail failed fails failure
	false far fast fatal few field file files fill final finally find fine finish first fix fixed follow followed
	following found free full further gave get gets getting give given gives go goes going gone good got great
	group had half hand handle happen happened happens hard having hello help here high hold home hour hours
	however idea ignore image important improve include included includes info information inside instead issue
	issues item items its itself keep kept key kind know known large last late later latest least leave left less
	let level like likely limit line lines list little local long longer look looking looks lot low made main make
	makes making many matter maybe mean means message might minute minutes miss missing mode moment month move
	moved must name names near need needed needs never new next nice none normal note nothing now number off often
	ok old once one ones only open option options order original other others out output over own page part parts
	pass past path people per perhaps place plain please point possible problem process provide put question quick
	quickly quite rather read ready real really reason receive recent related release remain remember remove
	removed report request require required requires rest result results return returns right run running runs
	safe same save saw say says second seconds section see seem seems seen send sent separate set sets setting
	settings several short show shown shows side similar simple simply since single size skip small something
	sometimes soon sorry sort specific start started starting starts state status stay step steps still stop
	stopped stops such support supported sure system take taken takes talk task tasks tell test tests text thank
	thanks their thing things think though thought three through time times today together told too took top total
	touch toward tried true try trying turn two type unable under understand unless until up update updated upon
	usage use used user users uses using usual usually value values various version very via wait waiting want
	wanted wants warn warning was way ways week well went were whether while whole why wide will wish within
	without word words work worked working works worse worth wrong yes yesterday yet you
`

const everydayChinese = `
	一下 一个 一些 一句 一定 一样 一次 一步 一点 一直 一起 一遍 上午 上去 上次 上面 下午 下来 下次 下面 不会 不同 不多 不对 不是 不然 不用 不管 不能 不行
	不要 不过 不错 东西 两个 中午 中间 为什 为何 么样 之前 之后 也要 事情 于是 什么 今天 他们 以前 以及 以后 似乎 但是 你们 使用 例如 保持 做一 做个 做好
	做完 先把 先看 先说 全部 关于 其他 其它 其实 具体 再说 写一 写个 几个 几次 出来 刚刚 刚才 别人 别的 到底 前面 办法 加上 加个 包括 千万 去掉 反正 另外
	只是 只有 只能 只要 可以 可是 可能 右边 后面 告诉 咱们 哪个 哪些 哪里 回去 回复 回来 回答 因为 地方 处理 复杂 外面 多少 大家 大概 太多 好像 好吗 好的
	如何 如果 完成 实现 对于 对吗 就是 就行 尽快 尽量 居然 左右 左边 差不 已经 帮忙 帮我 并且 应该 开始 弄好 当然 很多 很少 必须 忽然 怎么 怎样 总之 总结
	情况 想要 意思 感觉 我们 或者 所以 所有 才能 按照 换成 搞定 支持 改一 改成 放在 整个 方面 旁边 早上 时候 时间 明天 明白 昨天 是不 晚上 更多 更好 曾经
	最后 最好 最近 有些 有时 有没 有点 有的 根据 正在 每个 每次 比如 比较 没事 没有 没法 没用 没问 清楚 然后 特别 现在 用来 用的 目前 直接 相关 看一 看下
	看到 看看 真的 知道 确实 究竟 突然 立刻 竟然 简单 终于 经常 结束 给出 给我 继续 而且 肯定 能不 自己 虽然 行吗 觉得 解释 认为 试一 试试 说一 说明 谢谢
	起来 辛苦 过去 过来 还是 还有 还能 还要 这么 这些 这样 这次 这种 这边 这里 进去 进行 通过 那么 那些 那样 那种 那边 那里 都有 都要 里面 重新 问题 随便
	随时 需要 非常 首先 马上 麻烦
`
