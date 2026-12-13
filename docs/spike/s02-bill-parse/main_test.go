package main

import "testing"

func TestParseAmountCents(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"31.80", 3180, false},
		{"  31.80   ", 3180, false},
		{"￥54.53", 5453, false},
		{"¥54.53", 5453, false},
		{"1,200.00", 120000, false},
		{"45.60", 4560, false},
		{"0.01", 1, false},
		{"100", 10000, false},
		{"-30.80", -3080, false},
		{"", 0, true},
		{"abc", 0, true},
		{"1.234", 0, true},
	}
	for _, c := range cases {
		got, err := parseAmountCents(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("parseAmountCents(%q) 期望报错，实际得到 %d", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseAmountCents(%q) 意外报错: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("parseAmountCents(%q) = %d，期望 %d", c.in, got, c.want)
		}
	}
}

func TestNormalizeDirection(t *testing.T) {
	cases := map[string]Direction{
		"收入":   DirectionIncome,
		"支出":   DirectionExpense,
		"不计收支": DirectionNeutral,
		"/":    DirectionNeutral,
		"":     DirectionUnknown,
		"其他":   DirectionUnknown,
	}
	for in, want := range cases {
		if got := normalizeDirection(in); got != want {
			t.Errorf("normalizeDirection(%q) = %v，期望 %v", in, got, want)
		}
	}
}

func TestIndexByHeader(t *testing.T) {
	row := []string{"交易号", "交易创建时间", "交易对方", "金额（元）", "", "交易号"}
	m := indexByHeader(row)
	if m["交易号"] != 0 {
		t.Errorf("重复列名应保留首个下标，得到 %d", m["交易号"])
	}
	if m["金额（元）"] != 3 {
		t.Errorf("金额（元） 下标 = %d，期望 3", m["金额（元）"])
	}
	if _, ok := m[""]; ok {
		t.Error("空列名不应进入映射")
	}
}

func TestIsAlipayHeader(t *testing.T) {
	header := []string{"交易号", "商家订单号", "交易创建时间", "付款时间", "交易对方", "金额（元）", "收/支"}
	if !isAlipayHeader(header) {
		t.Error("应识别为支付宝表头")
	}
	if isAlipayHeader([]string{"交易时间", "交易对方", "收/支"}) {
		t.Error("微信表头不应被识别为支付宝表头")
	}
}

func TestIsWeChatHeader(t *testing.T) {
	header := []string{"交易时间", "交易类型", "交易对方", "商品", "收/支", "金额(元)"}
	if !isWeChatHeader(header) {
		t.Error("应识别为微信表头")
	}
	if isWeChatHeader([]string{"交易号", "交易创建时间", "金额（元）"}) {
		t.Error("支付宝表头不应被识别为微信表头")
	}
}

func TestIsFooterRow(t *testing.T) {
	if !isFooterRow([]string{"-----------------------------------------------------------------"}) {
		t.Error("分隔线应被识别为尾注")
	}
	if isFooterRow([]string{"2026121223001196731417028021"}) {
		t.Error("数据行不应被识别为尾注")
	}
	footerLines := []string{
		"共323笔记录",
		"已收入:0笔",
		"已支出:223笔",
		"待收入:0笔",
		"待支出:0笔",
		"导出时间:[2026-12-12 17:07:53]",
		"导出类型:[全部账单]",
	}
	for _, line := range footerLines {
		if !isFooterRow([]string{line}) {
			t.Errorf("%q 应被识别为尾注", line)
		}
	}
}
