package adapter

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// alipayAdapter 解析支付宝导出的 CSV 账单。
//
// 文件形态（M0 spike ② 实测）：
//   - GB18030 编码，不是 UTF-8
//   - 前 4 行是导言，第 5 行才是表头
//   - 每行末尾多一个逗号，字段两侧有空格填充
type alipayAdapter struct{}

func init() { Register(alipayAdapter{}) }

func (alipayAdapter) ID() string       { return "alipay/csv" }
func (alipayAdapter) Platform() string { return "支付宝" }

// Recognize 只看内容指纹：表头必须同时含 交易号 / 交易创建时间 / 金额（元）。
// 不看文件名——文件名可被用户改名，不构成识别依据（ADR-0003）。
func (alipayAdapter) Recognize(data []byte) bool {
	text, err := decodeBytes(data)
	if err != nil {
		return false
	}
	rdr := csv.NewReader(bytes.NewReader(text))
	rdr.FieldsPerRecord = -1
	rdr.LazyQuotes = true
	for i := 0; i < 30; i++ {
		row, err := rdr.Read()
		if err != nil {
			return false
		}
		for j := range row {
			row[j] = strings.TrimSpace(row[j])
		}
		if isAlipayHeader(row) {
			return true
		}
	}
	return false
}

func (alipayAdapter) Parse(data []byte) (Parsed, error) {
	text, err := decodeBytes(data)
	if err != nil {
		return Parsed{}, err
	}

	rdr := csv.NewReader(bytes.NewReader(text))
	rdr.FieldsPerRecord = -1
	rdr.LazyQuotes = true
	rdr.TrimLeadingSpace = true

	out := Parsed{AdapterID: "alipay/csv", Platform: "支付宝"}
	var col map[string]int
	line := 0

	for {
		row, err := rdr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return out, fmt.Errorf("读取 CSV 失败（第 %d 行）: %w", line, err)
		}
		line++
		for i := range row {
			row[i] = strings.TrimSpace(row[i])
		}

		if col == nil {
			if isAlipayHeader(row) {
				col = indexByHeader(row)
			}
			continue // 导言行
		}
		if allEmpty(row) {
			continue
		}
		if isFooterRow(row) {
			out.Stats.Footer++
			continue
		}

		out.Stats.TotalRows++
		rec, skip, reason := alipayRecord(row, col)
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
		return out, errors.New("未找到支付宝表头行（需要包含 交易号 / 交易创建时间 / 金额（元））")
	}
	finalize(&out)
	return out, nil
}

func isAlipayHeader(row []string) bool {
	has := func(name string) bool {
		for _, c := range row {
			if c == name {
				return true
			}
		}
		return false
	}
	return has("交易号") && has("交易创建时间") && has("金额（元）")
}

const (
	reasonClosed        = "交易关闭"
	reasonUnknownStatus = "状态未知"
	reasonBadTime       = "时间不可解析"
	reasonBadAmount     = "金额不可解析"
	reasonBadDirection  = "方向无法识别"
)

func countSkip(s *Stats, reason string) {
	switch reason {
	case reasonClosed:
		s.Closed++
	case reasonUnknownStatus:
		s.UnknownSt++
	case reasonBadTime:
		s.BadTime++
	case reasonBadAmount:
		s.BadAmount++
	}
}

func alipayRecord(row []string, col map[string]int) (Record, bool, string) {
	get := func(name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return row[i]
	}

	// 状态决定是否入库（ADR-0004）：交易关闭不入库，但会计数并出现在跳过清单里。
	status := get("交易状态")
	// 退款是收入方向交易（需求 7.1.2）：平台在「收/支」列把它标成「不计收支」，
	// 但钱确实回来了。若按中性入库，原始支出与退款不会互相抵消，余额会少算一笔。
	refund := false
	switch status {
	case "交易成功", "还款成功":
		// 可入库
	case "退款成功":
		refund = true
	case "交易关闭":
		return Record{}, true, reasonClosed
	case "":
		return Record{}, true, reasonUnknownStatus
	default:
		return Record{}, true, reasonUnknownStatus
	}

	// 付款时间可能为空（如余额宝类），回退到交易创建时间。
	var occur time.Time
	for _, key := range []string{"付款时间", "交易创建时间"} {
		if s := get(key); s != "" {
			if t, ok := parseTime(s); ok {
				occur = t
				break
			}
		}
	}
	if occur.IsZero() {
		return Record{}, true, reasonBadTime
	}

	cents, err := parseAmountCents(get("金额（元）"))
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
		OccurDate:      occur,
		AmountCents:    cents,
		Direction:      dir,
		Merchant:       get("交易对方"),
		RawDescription: get("商品名称"),
		RawCategory:    get("类型"),
		Memo:           "",
		Status:         status,
		ExternalID:     "alipay:" + get("交易号"),
	}, false, ""
}
