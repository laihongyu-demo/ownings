package adapter_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"github.com/laihongyu-demo/ownings/server/internal/adapter"
)

// buildAlipayCSV 造一份结构真实的支付宝账单：4 行导言 + 表头 + 数据 + 表尾汇总。
func buildAlipayCSV(rows ...string) string {
	var b strings.Builder
	b.WriteString("支付宝交易记录明细查询\n")
	b.WriteString("账号:[00000000000]\n")
	b.WriteString("起始日期:[2026-09-12 00:00:00]    终止日期:[2026-12-12 17:07:53]\n")
	b.WriteString("---------------------------------交易记录明细列表------------------------------------\n")
	b.WriteString("交易号,商家订单号,交易创建时间,付款时间,最近修改时间,交易来源地,类型,交易对方,商品名称,金额（元）,收/支,交易状态,服务费（元）,成功退款（元）,备注,资金状态,\n")
	for _, r := range rows {
		b.WriteString(r + "\n")
	}
	b.WriteString("共2笔记录\n")
	b.WriteString("已收入:1笔\n")
	b.WriteString("已支出:1笔\n")
	b.WriteString("导出时间:[2026-12-12 17:07:53]\n")
	return b.String()
}

const rowExpense = "2026121223001196731417028021,13130600726121267399433422190,2026-12-12 13:00:34,2026-12-12 13:00:38,2026-12-12 13:26:53,淘宝,支付宝担保交易,淘宝闪购,肯德基宅急送外卖订单,31.80,支出,交易成功,0.00,0.00,,已支出,"
const rowIncome = "2026121123001196731408548289,13190600726121125301094422190,2026-12-11 19:30:50,2026-12-11 19:30:53,2026-12-11 20:02:44,淘宝,支付宝担保交易,淘宝闪购,退款,24.69,收入,交易成功,0.00,0.00,,已收入,"
const rowClosed = "20261209019130100000730076514341,20261209009360020000730096385354,2026-12-09 09:10:47,,2026-12-09 09:10:47,支付宝网站,即时到账交易,余额宝,余额宝-小猪攒钱罐,100.00,不计收支,交易关闭,0.00,0.00,,,"
const rowNeutral = "20261210110000110000730004593770,,2026-12-10 08:30:04,,2026-12-11 12:18:14,支付宝网站,即时到账交易,蚂蚁财富-基金,蚂蚁财富-定投转入,200.00,不计收支,交易成功,0.00,0.00,,已支出,"

// rowRefund 是真实样本里出现过的「退款成功」行：平台把它标成「不计收支」，
// 但按需求 7.1.2 必须记为收入方向，否则原支出与退款不会互相抵消。
const rowRefund = "2026121123001496731408422618,351266000048180000T51003468179697918119,2026-12-11 08:53:01,2026-12-11 08:53:02,2026-12-11 08:53:02,其他,即时到账交易,杭州宇谷科技有限公司,充电订单支付,1.30,不计收支,退款成功,0.00,0.00,,,"

func TestAlipayRecognize(t *testing.T) {
	csv := buildAlipayCSV(rowExpense)
	if !adapter.All()[0].Recognize([]byte(csv)) && !detectCSV([]byte(csv)) {
		t.Fatal("应识别为支付宝账单")
	}
	if detectCSV([]byte("a,b,c\n1,2,3\n")) {
		t.Error("普通 CSV 不应被识别")
	}
}

func detectCSV(data []byte) bool {
	a, ok := adapter.Detect(data)
	return ok && a.ID() == "alipay/csv"
}

func TestAlipayParse_UTF8(t *testing.T) {
	csv := buildAlipayCSV(rowExpense, rowIncome, rowNeutral, rowClosed, rowRefund)
	p, err := parseCSV([]byte(csv))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if p.Stats.Parsed != 4 {
		t.Errorf("可入库记录 = %d，期望 4（关闭的那笔不入库）", p.Stats.Parsed)
	}
	if p.Stats.Closed != 1 {
		t.Errorf("交易关闭计数 = %d，期望 1", p.Stats.Closed)
	}
	if p.Stats.Footer == 0 {
		t.Error("表尾行未被识别")
	}
	if p.Stats.Skipped != p.Stats.Closed+p.Stats.UnknownSt+p.Stats.BadTime+p.Stats.BadAmount {
		t.Errorf("Skipped 应等于各类跳过之和：Skipped=%d, 关闭=%d 未知=%d 时间=%d 金额=%d",
			p.Stats.Skipped, p.Stats.Closed, p.Stats.UnknownSt, p.Stats.BadTime, p.Stats.BadAmount)
	}

	// 方向三态
	var neutral int
	var refunds int
	for _, r := range p.Records {
		if r.Direction == "neutral" {
			neutral++
		}
		if r.Status == "退款成功" {
			refunds++
			if r.Direction != "income" {
				t.Errorf("退款应记为收入方向，实际 %q", r.Direction)
			}
		}
		if r.ExternalID == "" || !strings.HasPrefix(r.ExternalID, "alipay:") {
			t.Errorf("external_id 应带平台前缀，实际 %q", r.ExternalID)
		}
	}
	if neutral != 1 {
		t.Errorf("中性交易 = %d，期望 1", neutral)
	}
	if refunds != 1 {
		t.Errorf("退款记录 = %d，期望 1", refunds)
	}

	// 平台交易类型必须被保留（V0007），流水列表靠它标注「这笔钱是什么性质」
	for _, r := range p.Records {
		if r.RawCategory == "" {
			t.Errorf("记录 %s 缺少 raw_category", r.ExternalID)
		}
	}

	// 跳过清单必须能让人看懂为什么没进来
	if len(p.Skipped) != 1 || p.Skipped[0].Reason != "交易关闭" {
		t.Errorf("跳过清单不符: %+v", p.Skipped)
	}
}

func TestAlipayParse_GB18030(t *testing.T) {
	csv := buildAlipayCSV(rowExpense)
	utf8Bytes := []byte(csv)
	gbk, _, err := transform.Bytes(simplifiedchinese.GB18030.NewEncoder(), utf8Bytes)
	if err != nil {
		t.Fatalf("编码为 GB18030 失败: %v", err)
	}
	if bytes.Equal(gbk, utf8Bytes) {
		t.Fatal("测试数据未被真正转码，GB18030 路径未覆盖")
	}

	a, ok := adapter.Detect(gbk)
	if !ok || a.ID() != "alipay/csv" {
		t.Fatalf("GB18030 文件应被识别为支付宝账单，实际 %v", ok)
	}
	p, err := a.Parse(gbk)
	if err != nil {
		t.Fatalf("GB18030 解析失败: %v", err)
	}
	if p.Stats.Parsed != 1 {
		t.Errorf("可入库 = %d，期望 1", p.Stats.Parsed)
	}
	if p.Records[0].AmountCents != 3180 {
		t.Errorf("金额 = %d 分，期望 3180", p.Records[0].AmountCents)
	}
	if !strings.Contains(p.Records[0].Merchant, "淘宝") {
		t.Errorf("商户未正确解码: %q", p.Records[0].Merchant)
	}
}

func parseCSV(data []byte) (adapter.Parsed, error) {
	a, ok := adapter.ByID("alipay/csv")
	if !ok {
		return adapter.Parsed{}, nil
	}
	return a.Parse(data)
}

// buildWeChatXLSX 造一份结构真实的微信账单：17 行导言 + 表头 + 数据。
func buildWeChatXLSX(t *testing.T, rows [][]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)

	preamble := []string{
		"微信支付账单明细", "微信昵称：[测试]", "起始时间：[2026-09-12]", "导出类型：[全部账单]",
		"导出时间：[2026-12-12]", "", "共2笔记录", "收入：1笔 2.52元", "支出：1笔 100.00元",
		"中性交易：0笔", "注：", "1. 充值/提现", "2. 若交易记录明细无有效内容", "3. 仅供个人对账",
		"4. 时间为UTC+08:00", "", "----------------------",
	}
	header := []string{"交易时间", "交易类型", "交易对方", "商品", "收/支", "金额(元)", "支付方式", "当前状态", "交易单号", "商户单号", "备注"}

	write := func(idx int, values []string) {
		for j, v := range values {
			cell, _ := excelize.CoordinatesToCellName(j+1, idx)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	for i, line := range preamble {
		write(i+1, []string{line})
	}
	write(len(preamble)+1, header)
	for i, r := range rows {
		write(len(preamble)+2+i, r)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("生成 xlsx 失败: %v", err)
	}
	return buf.Bytes()
}

func TestWeChatParse(t *testing.T) {
	data := buildWeChatXLSX(t, [][]string{
		{"2026-12-11 14:16:50", "微信红包", "Aurelius-Zhu", "/", "收入", "1.72", "/", "已存入零钱", "1000039901002612117403", "1000039901202612117403", "/"},
		{"2026-11-07 14:19:16", "转账", "某人", "转账备注:安装费", "支出", "80", "工商银行储蓄卡(8100)", "对方已收钱", "5301000349402020261107", "1000050001202611070628", "/"},
		{"2026-10-06 11:33:22", "零钱提现", "工商银行(8100)", "/", "/", "500.4", "工商银行储蓄卡(8100)", "提现已到账", "2072610061899123420790", "/", "服务费¥0.40"},
		{"2026-10-01 16:40:48", "扫二维码付款", "四季如春", "收款方备注", "支出", "75", "零钱", "已转账", "5311000234402520261001", "1000107301202610010093", "/"},
	})

	a, ok := adapter.Detect(data)
	if !ok || a.ID() != "wechat/xlsx" {
		t.Fatalf("应识别为微信账单，实际 %v", ok)
	}
	p, err := a.Parse(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if p.Stats.Parsed != 4 {
		t.Errorf("可入库 = %d，期望 4", p.Stats.Parsed)
	}

	var neutral int
	for _, r := range p.Records {
		if r.Direction == "neutral" {
			neutral++
		}
		if !strings.HasPrefix(r.ExternalID, "wechat:") {
			t.Errorf("external_id 前缀不对: %q", r.ExternalID)
		}
	}
	if neutral != 1 {
		t.Errorf("中性交易 = %d，期望 1", neutral)
	}
}

func TestWeChatParse_UnknownStatusSkipped(t *testing.T) {
	data := buildWeChatXLSX(t, [][]string{
		{"2026-12-11 14:16:50", "微信红包", "某人", "/", "收入", "1.72", "/", "已挂起", "1000039901002612117403", "x", "/"},
	})
	a, _ := adapter.ByID("wechat/xlsx")
	p, err := a.Parse(data)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if p.Stats.Parsed != 0 {
		t.Errorf("未知状态不应入库，实际入库 %d", p.Stats.Parsed)
	}
	if p.Stats.UnknownSt != 1 {
		t.Errorf("未知状态计数 = %d，期望 1", p.Stats.UnknownSt)
	}
	if len(p.Skipped) != 1 {
		t.Errorf("未知状态应进跳过清单，实际 %d 条", len(p.Skipped))
	}
}

func TestDetect_RejectsUnknown(t *testing.T) {
	if _, ok := adapter.Detect([]byte("hello world")); ok {
		t.Error("无关内容不应被识别")
	}
	if _, ok := adapter.Detect([]byte{0x00, 0x01, 0x02}); ok {
		t.Error("二进制垃圾不应被识别")
	}
}
