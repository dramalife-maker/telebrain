package inbox_test

import (
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 自動送出回覆草稿的檢查
//
//	Scenario: 有問句且沒有敏感內容的草稿通過，否則給原因代碼（advice-auto-ask: Reply draft is strictly checked before an automatic send）
//	  Given spec 的範例表、全形與零寬字元的偽裝、金額與長數字的各種寫法、長度邊界
//	  When 檢查
//	  Then 通過的回空字串，其餘回 length、no_question、link、handle、long_number、money 或 placeholder
//
// spectra-scenario: advice-auto-ask / Multi-line draft with a date passes / draft checks
// spectra-scenario: advice-auto-ask / Phone number is rejected
// spectra-scenario: advice-auto-ask / Multi-line draft with a date passes
func Test_CheckAutoDraft_Table(t *testing.T) {
	tests := []struct {
		draft, want string
	}{
		// spec 範例表
		{"收到，想確認新版要以哪份規格為準？", ""},
		{"好的，我這邊先處理", "no_question"},
		{"請看 example.com 可以嗎？", "link"},
		{"＠Ben 數量多少？", "handle"},
		{"預算是 NT 500 嗎？", "money"},
		{"帳號 1234 5678 對嗎？", "long_number"},
		{"v0.31 這版可以嗎？", ""},
		{"2026-12-11 方便開會嗎？", ""},
		// 年月日日期不算長數字
		{"2026/12/11 方便嗎？", ""},
		{"改到 2026-1-5 2026-1-6 14 點可以嗎？", ""},
		{"２０２６－１２－１１ 可以嗎？", ""},
		{"2026-12-11-12345 對嗎？", "long_number"},
		{"單號 12026-12-11 對嗎？", "long_number"},
		{"分機 2026-13-45 對嗎？", "long_number"},
		{"2026-12-11 打 0912345678 可以嗎？", "long_number"},
		// 數字之間的任何分隔都不算斷開
		{"電話 0912.345.678 嗎？", "long_number"},
		{"電話 0912/345/678 嗎？", "long_number"},
		{"電話 09  12  345  678 嗎？", "long_number"},
		{"電話 (02)2345-6789 嗎？", "long_number"},
		{"電話 0912_345_678 嗎？", "long_number"},
		{"電話 0912,345,678 嗎？", "long_number"},
		{"電話 0912、345、678 嗎？", "long_number"},
		{"電話 0912·345‧678 嗎？", "long_number"},
		{"電話 0912・345•678 嗎？", "long_number"},
		{"電話 0912–345—678 嗎？", "long_number"},
		{"電話 0912\n345\n678 嗎？", "long_number"},
		{"電話 （０９１２）３４５．６７８ 嗎？", "long_number"},
		{"電話 0912。345。678 嗎？", "long_number"},
		// 日期與時間是例外
		{"2026.12.11 方便嗎？", ""},
		{"2026-12-11 10:30 可以嗎？", ""},
		{"10:30 方便嗎？", ""},
		{"10:30-11:00 可以嗎？", ""},
		{"10:30 123 人可以嗎？", ""},
		{"10:305678 對嗎？", "long_number"},
		{"12310:30 對嗎？", "long_number"},
		{"2026-12-1112 對嗎？", "long_number"},
		// 中文數字
		{"電話零九一二對嗎？", "long_number"},
		{"電話零九 一二 三四五六對嗎？", "long_number"},
		{"帳號壹貳參肆對嗎？", "long_number"},
		{"一萬五千可以嗎？", "long_number"},
		{"〇九一二可以嗎？", "long_number"},
		{"十五分鐘夠嗎？", ""},
		{"一二三可以嗎？", ""},
		{"方案一、二、三、四哪個好？", ""},
		// 網域的句號寫法
		{"請看 example。com 可以嗎？", "link"},
		{"請看 example｡com 可以嗎？", "link"},
		{"好的。這樣可以嗎？", ""},
		// 阿拉伯數字看總數，不看分隔
		{"電話 0912:345:678 嗎？", "long_number"},
		{"電話 0912~345~678 嗎？", "long_number"},
		{"電話 0912*345*678 嗎？", "long_number"},
		{"電話 0912|345|678 嗎？", "long_number"},
		{"電話 0912#345#678 嗎？", "long_number"},
		{"電話 0912 x 345 x 678 嗎？", "long_number"},
		{"先打 091 再打 23 可以嗎？", "long_number"},
		{"09:12 之後打 0912 找我 3 次可以嗎？", "long_number"},
		{"3 筆資料對嗎？", ""},
		// 中文數字與阿拉伯數字相鄰時合併計數
		{"電話 09 一二 345 嗎？", "long_number"},
		{"代號 12 三四 對嗎？", "long_number"},
		{"代號 九1二3 對嗎？", "long_number"},
		{"3 一起去嗎？", ""},
		{"一下看 3 個可以嗎？", ""},
		// 網址與 email 的其他寫法
		{"寄 abc(at)example(dot)com 可以嗎？", "handle"},
		{"寄 abc [AT] example [DOT] com 可以嗎？", "handle"},
		{"寄 abc at example dot com 可以嗎？", "handle"},
		{"找 (at)ben 好嗎？", "handle"},
		{"請看 example 。 com 可以嗎？", "link"},
		{"請看 example . com tomorrow ok?", "link"},
		{"請看 e x a m p l e . c o m 可以嗎？", "link"},
		{"請看 example(dot)com 可以嗎？", "link"},
		{"Can we meet at 3pm?", ""},
		{"Look at it. Is that ok?", ""},
		// 各種幣別，阿拉伯與中文數字
		{"是 1000 美元嗎？", "money"},
		{"是 1000 美金嗎？", "money"},
		{"是 500 港幣嗎？", "money"},
		{"是 500 日圓嗎？", "money"},
		{"是新臺幣 500 嗎？", "money"},
		{"是 500 歐元嗎？", "money"},
		{"是 €500 嗎？", "money"},
		{"是 £500 嗎？", "money"},
		{"是 USD500 嗎？", "money"},
		{"是 500 EUR 嗎？", "money"},
		{"是 HKD 500 嗎？", "money"},
		{"是 5 萬嗎？", "money"},
		{"是 3千嗎？", "money"},
		{"是五百元嗎？", "money"},
		{"是三百塊嗎？", "money"},
		// 一般用語也會被擋
		{"12/11、12/12 都可以嗎？", "long_number"},
		{"12/11-12/15 可以嗎？", "long_number"},
		{"他一五一十說了嗎？", "long_number"},
		{"大家三三兩兩到可以嗎？", "long_number"},
		{"我們一塊去好嗎？", "money"},
		{"兩塊都要嗎？", "money"},
		{"是 500圓 嗎？", "money"},
		{"是 500 USDT 嗎？", "money"},
		{"是 500 usdc 嗎？", "money"},
		{"是 0.5 BTC 嗎？", "money"},
		{"是 ETH 2 嗎？", "money"},
		{"是 300 円嗎？", "money"},
		{"是三百円嗎？", "money"},
		{"給 50 bucks 可以嗎？", "money"},
		{"給 100 Dollars 可以嗎？", "money"},
		{"給 1 dollar 可以嗎？", "money"},
		{"method 3 可以嗎？", ""},
		{"3 buckets 夠嗎？", ""},
		// 副詞「萬一」「千萬」放行，前後接數字或幣別時照擋
		{"萬一不行呢？", ""},
		{"千萬別忘了好嗎？", ""},
		{"萬一遲到，千萬跟我說好嗎？", ""},
		{"預算千萬元嗎？", "money"},
		{"是三千萬嗎？", "money"},
		{"是 5 萬一個嗎？", "money"},
		{"是 NT 千萬嗎？", "money"},
		{"千萬 5 嗎？", "money"},
		// 日期與時間每則最多扣 2 個
		{"2026-12-11 10:00 到 11:00 可以嗎？", ""},
		{"10:00、11:00、12:00、13:00 哪個好？", "long_number"},
		{"2026-12-11、2026-12-12、2026-12-13 可以嗎？", "long_number"},
		// 第三個時間只有 4 個數字，仍低於門檻
		{"09:12 13:45 18:30 好嗎？", ""},
		// 情境
		{"方便留個電話嗎？我的是 0912-345-678", "long_number"},
		{"我排在 12/11，\n文件 Friday 前給你。\n這樣排可以嗎？", ""},
		// 網址與帳號的其他寫法
		{"看 https://x 好嗎?", "link"},
		{"看 WWW.abc 好嗎？", "link"},
		{"加 t.me/abc 好嗎？", "link"},
		{"請看abc.com.tw可以嗎？", "link"},
		{"請看 foo.bar/path 可以嗎？", "link"},
		{"寄到 ben@example.com 可以嗎？", "handle"},
		{"我是＠ben_1 可以嗎？", "handle"},
		// 偽裝
		{"電話 ０９１２３４５６７８ 嗎？", "long_number"},
		{"電話 0912​345​678 嗎？", "long_number"},
		{"電話 ①②③④⑤ 嗎？", "long_number"},
		{"訂單 12345 對嗎？", "long_number"},
		{"版本 1234 對嗎？", ""},
		{"房號 12 34 5 對嗎？", "long_number"},
		{"請看 example．com 可以嗎？", "link"},
		// 金額
		{"是 500元 嗎？", "money"},
		{"是 500 塊嗎？", "money"},
		{"是 ＄500 嗎？", "money"},
		{"是 ￥500 嗎？", "money"},
		{"是 US$ 500 嗎？", "money"},
		{"是 500 USD 嗎？", "money"},
		{"是 NT$500 嗎？", "money"},
		{"agent 3 號方便嗎？", ""},
		{"3 位元老方便嗎？", ""},
		// 未填的欄位
		{"單價 [請填入單價] 可以嗎？", "placeholder"},
		// 長度
		{"", "length"},
		{"   ", "length"},
		{strings.Repeat("字", 499) + "？", ""},
		{strings.Repeat("字", 500) + "？", "length"},
	}
	for _, test := range tests {
		if got := inbox.CheckAutoDraft(test.draft); got != test.want {
			t.Errorf("CheckAutoDraft(%q) = %q, want %q", test.draft, got, test.want)
		}
	}
}
