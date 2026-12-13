package adapter

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// dateLayout 是两家账单共同的时间格式。
const dateLayout = "2006-01-02 15:04:05"

// decodeBytes 处理导出文件编码：支付宝是 GB18030，微信 XLSX 内部是 UTF-8。
// 不假定 UTF-8 是 M0 spike ② 的实测结论。
func decodeBytes(raw []byte) ([]byte, error) {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return raw[3:], nil
	}
	if utf8.Valid(raw) {
		return raw, nil
	}
	out, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), raw)
	if err != nil {
		return nil, fmt.Errorf("GB18030 解码失败: %w", err)
	}
	return out, nil
}

// parseAmountCents 把 "31.80"、"￥54.53"、"1,200.00" 统一成「分」。
// 一律整数运算，避免浮点在钱上丢精度。
func parseAmountCents(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("空金额")
	}
	neg := false
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.':
			b.WriteRune(r)
		case r == '-' || r == '−':
			neg = true
		case r == ',' || r == '，' || r == '￥' || r == '¥' || r == ' ' || r == '\u00a0':
			// 忽略千分位与货币符号
		default:
			return 0, fmt.Errorf("金额含非法字符 %q: %s", r, s)
		}
	}
	clean := b.String()
	if clean == "" {
		return 0, errors.New("金额为空")
	}
	intPart, fracPart, _ := strings.Cut(clean, ".")
	if fracPart == "" {
		fracPart = "00"
	}
	if len(fracPart) > 2 {
		return 0, fmt.Errorf("金额小数超过两位: %s", s)
	}
	for len(fracPart) < 2 {
		fracPart += "0"
	}
	yuan, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("整数部分解析失败: %s", s)
	}
	frac, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("小数部分解析失败: %s", s)
	}
	total := yuan*100 + frac
	if neg {
		total = -total
	}
	return total, nil
}

// normalizeDirection 把两家各自的方向词归一到三态（ADR-0005）。
// 「不计收支」（支付宝）与「/」（微信）都是中性：转账、理财申赎、信用卡还款。
func normalizeDirection(s string) string {
	switch strings.TrimSpace(s) {
	case "收入":
		return "income"
	case "支出":
		return "expense"
	case "不计收支", "/", "中性交易":
		return "neutral"
	default:
		return ""
	}
}

// indexByHeader 建立「列名 → 下标」映射，是 D34 声明式映射的最小形态。
func indexByHeader(row []string) map[string]int {
	m := make(map[string]int, len(row))
	for i, c := range row {
		if c == "" {
			continue
		}
		if _, dup := m[c]; !dup {
			m[c] = i
		}
	}
	return m
}

func allEmpty(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// isFooterRow 识别表尾汇总行：两家都会在表格末尾附分隔线与统计。
func isFooterRow(row []string) bool {
	first := ""
	if len(row) > 0 {
		first = strings.TrimSpace(row[0])
	}
	if first == "" {
		return false
	}
	if strings.HasPrefix(first, "---") ||
		strings.Contains(first, "以上是") ||
		strings.Contains(first, "账单明细") {
		return true
	}
	if strings.HasPrefix(first, "共") && strings.Contains(first, "笔记录") {
		return true
	}
	for _, prefix := range []string{"已收入", "已支出", "待收入", "待支出", "导出时间", "导出类型"} {
		if strings.HasPrefix(first, prefix) {
			return true
		}
	}
	return false
}

// summarize 把一行压成便于展示的摘要，用于「跳过行」清单。
func summarize(cells []string) string {
	var parts []string
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		parts = append(parts, c)
		if len(parts) >= 4 {
			break
		}
	}
	s := strings.Join(parts, " | ")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

func parseTime(s string) (time.Time, bool) {
	t, err := time.ParseInLocation(dateLayout, s, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// finalize 补全统计信息：按时间正序排列记录，并算出行程范围。
func finalize(p *Parsed) {
	if len(p.Records) == 0 {
		return
	}
	sort.SliceStable(p.Records, func(i, j int) bool {
		return p.Records[i].OccurDate.Before(p.Records[j].OccurDate)
	})
	p.Stats.Parsed = len(p.Records)
	p.Stats.DateFrom = p.Records[0].OccurDate
	p.Stats.DateTo = p.Records[len(p.Records)-1].OccurDate
}
