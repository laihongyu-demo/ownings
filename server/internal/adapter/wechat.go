package adapter

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// wechatAdapter 解析微信支付导出的 XLSX 账单。
//
// 文件形态（M0 spike ② 实测）：
//   - UTF-8，Sheet1
//   - 前 17 行是导言与收支统计，表头在第 18 行左右
//   - 金额是裸数字，无货币符号
type wechatAdapter struct{}

func init() { Register(wechatAdapter{}) }

func (wechatAdapter) ID() string       { return "wechat/xlsx" }
func (wechatAdapter) Platform() string { return "微信支付" }

func (wechatAdapter) Recognize(data []byte) bool {
	rows, err := readXLSXRows(data)
	if err != nil {
		return false
	}
	for i, row := range rows {
		if i > 30 {
			break
		}
		trimmed := trimRow(row)
		if isWeChatHeader(trimmed) {
			return true
		}
	}
	return false
}

func (wechatAdapter) Parse(data []byte) (Parsed, error) {
	rows, err := readXLSXRows(data)
	if err != nil {
		return Parsed{}, err
	}

	out := Parsed{AdapterID: "wechat/xlsx", Platform: "微信支付"}
	var col map[string]int

	for i, raw := range rows {
		row := trimRow(raw)
		line := i + 1

		if col == nil {
			if isWeChatHeader(row) {
				col = indexByHeader(row)
			}
			continue // 导言与统计行
		}
		if allEmpty(row) {
			continue
		}
		if isFooterRow(row) {
			out.Stats.Footer++
			continue
		}

		out.Stats.TotalRows++
		rec, skip, reason := weChatRecord(row, col)
		if skip {
			out.Stats.Skipped++
			countSkip(&out.Stats, reason)
			if len(out.Skipped) < 50 {
				out.Skipped = append(out.Skipped, SkippedRow{
					Line: line, Reason: reason, Preview: summarize(row),
				})
			}
			continue
		}
		out.Records = append(out.Records, rec)
		out.Stats.Parsed++
	}

	if col == nil {
		return out, errors.New("未找到微信表头行（需要包含 交易时间 / 交易对方 / 收/支）")
	}
	finalize(&out)
	return out, nil
}

func isWeChatHeader(row []string) bool {
	has := func(name string) bool {
		for _, c := range row {
			if c == name {
				return true
			}
		}
		return false
	}
	return has("交易时间") && has("交易对方") && has("收/支")
}

func weChatRecord(row []string, col map[string]int) (Record, bool, string) {
	get := func(name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return row[i]
	}

	status := get("当前状态")
	// 退款是收入方向交易（需求 7.1.2），与支付宝同口径。
	refund := false
	switch status {
	case "支付成功", "已转账", "已收钱", "对方已收钱", "已到账",
		"已存入零钱", "提现已到账":
		// 可入库
	case "已全额退款", "已退款", "对方已退还":
		refund = true
	default:
		return Record{}, true, reasonUnknownStatus
	}

	t, ok := parseTime(get("交易时间"))
	if !ok {
		return Record{}, true, reasonBadTime
	}

	cents, err := parseAmountCents(get("金额(元)"))
	if err != nil {
		return Record{}, true, reasonBadAmount
	}

	dir := normalizeDirection(get("收/支"))
	if refund {
		dir = "income"
	}
	if dir == "" {
		return Record{}, true, reasonBadDirection
	}

	return Record{
		OccurDate:      t,
		AmountCents:    cents,
		Direction:      dir,
		Merchant:       get("交易对方"),
		RawDescription: get("商品"),
		RawCategory:    get("交易类型"),
		Memo:           get("备注"),
		Status:         status,
		ExternalID:     "wechat:" + get("交易单号"),
	}, false, ""
}

func readXLSXRows(data []byte) ([][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("打开 XLSX 失败: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("工作簿里没有工作表")
	}
	return f.GetRows(sheets[0])
}

func trimRow(row []string) []string {
	out := make([]string, len(row))
	for i, c := range row {
		out[i] = strings.TrimSpace(c)
	}
	return out
}
