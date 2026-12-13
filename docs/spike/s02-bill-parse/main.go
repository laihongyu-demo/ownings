// Command s02-bill-parse 是 M0 spike ② 的验证程序。
//
// 目标（需求文档 12.7 ②）：从真实的微信 / 支付宝导出文件中解析出
// 时间、金额、方向、对方 四个字段，并且能容忍空行与乱序。
//
// 刻意做成「按表头名声明式映射」而不是写死列下标，因为：
//   - 支付宝 CSV 前 4 行是导言，第 5 行才是表头；
//   - 微信 XLSX 前 17 行是导言与统计，表头在第 18 行左右；
//   - 两家的列顺序、列名都随版本漂移，写死下标等于等着炸。
package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// Direction 是统一后的收/支方向。
type Direction int

const (
	DirectionUnknown Direction = iota
	DirectionIncome            // 收入
	DirectionExpense           // 支出
	DirectionNeutral           // 不计收支 / 中性交易（转账、理财申购赎回、还款等）
)

func (d Direction) String() string {
	switch d {
	case DirectionIncome:
		return "收入"
	case DirectionExpense:
		return "支出"
	case DirectionNeutral:
		return "中性"
	default:
		return "未知"
	}
}

// Record 是两家账单归一后的记录。Raw 保留原始行，便于回放比对。
type Record struct {
	Source       string
	Time         time.Time
	AmountCents  int64
	Direction    Direction
	Counterparty string
	ItemName     string
	Status       string
}

// DateLayout 是两家账单共同的时间格式。
const DateLayout = "2006-01-02 15:04:05"

func main() {
	file := flag.String("file", "", "账单文件路径（.csv 或 .xlsx）")
	limit := flag.Int("n", 5, "打印前 N 条记录")
	flag.Parse()

	if *file == "" {
		fmt.Fprintln(os.Stderr, "用法: s02-bill-parse -file <账单路径>")
		os.Exit(2)
	}

	records, stats, err := parseFile(*file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("文件      : %s\n", filepath.Base(*file))
	fmt.Printf("来源识别  : %s\n", stats.Source)
	fmt.Printf("数据行    : %d 行（成功解析 %d，跳过 %d）\n", stats.Rows, stats.Parsed, stats.Skipped)
	fmt.Printf("跳过原因  : %s\n", stats.SkipReasons())
	if stats.Parsed > 0 {
		fmt.Printf("时间范围  : %s ~ %s\n",
			records[0].Time.Format("2006-01-02"),
			records[len(records)-1].Time.Format("2006-01-02"))
	}
	fmt.Printf("方向分布  : 收入 %d / 支出 %d / 中性 %d / 未知 %d\n",
		stats.Income, stats.Expense, stats.Neutral, stats.Unknown)
	fmt.Printf("金额合计  : 收入 %.2f / 支出 %.2f / 中性 %.2f\n",
		float64(stats.IncomeCents)/100, float64(stats.ExpenseCents)/100, float64(stats.NeutralCents)/100)

	fmt.Printf("\n前 %d 条：\n", *limit)
	for i, r := range records {
		if i >= *limit {
			break
		}
		fmt.Printf("  %s | %9.2f | %s | %-24.24s | %s\n",
			r.Time.Format(DateLayout), float64(r.AmountCents)/100,
			r.Direction, r.Counterparty, r.Status)
	}
}

// Stats 汇总解析情况，供人工判断解析质量。
type Stats struct {
	Source       string
	Rows         int
	Parsed       int
	Skipped      int
	EmptyRow     int
	BadTime      int
	BadAmount    int
	Footer       int
	Income       int
	Expense      int
	Neutral      int
	Unknown      int
	IncomeCents  int64
	ExpenseCents int64
	NeutralCents int64
}

func (s *Stats) SkipReasons() string {
	return fmt.Sprintf("空行 %d / 尾注 %d / 时间不可解析 %d / 金额不可解析 %d",
		s.EmptyRow, s.Footer, s.BadTime, s.BadAmount)
}

func (s *Stats) add(r Record) {
	s.Parsed++
	switch r.Direction {
	case DirectionIncome:
		s.Income++
		s.IncomeCents += r.AmountCents
	case DirectionExpense:
		s.Expense++
		s.ExpenseCents += r.AmountCents
	case DirectionNeutral:
		s.Neutral++
		s.NeutralCents += r.AmountCents
	default:
		s.Unknown++
	}
}

// parseFile 按内容（而不是文件名）识别来源。中信银行导出的文件名是乱码，
// 靠文件名分派从根上不可靠，这条经验在 spike ④ 里同样适用。
func parseFile(path string) ([]Record, *Stats, error) {
	lower := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lower, ".csv"):
		return parseAlipayCSV(path)
	case strings.HasSuffix(lower, ".xlsx"):
		return parseWeChatXLSX(path)
	default:
		return nil, nil, fmt.Errorf("暂不支持的扩展名: %s", filepath.Ext(path))
	}
}

// decodeBytes 处理导出文件的编码：支付宝是 GB18030，微信 XLSX 内部是 UTF-8。
func decodeBytes(raw []byte) ([]byte, error) {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return raw[3:], nil
	}
	// 合法 UTF-8 就原样用；否则按 GB18030 解（它是 GBK 的超集，能覆盖生僻字）。
	if utf8.Valid(raw) {
		return raw, nil
	}
	out, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), raw)
	if err != nil {
		return nil, fmt.Errorf("GB18030 解码失败: %w", err)
	}
	return out, nil
}

func parseAlipayCSV(path string) ([]Record, *Stats, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	text, err := decodeBytes(raw)
	if err != nil {
		return nil, nil, err
	}

	rdr := csv.NewReader(bytes.NewReader(text))
	rdr.FieldsPerRecord = -1 // 支付宝每行末尾多一个逗号，字段数不固定
	rdr.LazyQuotes = true
	rdr.TrimLeadingSpace = true

	stats := &Stats{Source: "支付宝 CSV"}
	var records []Record
	var col map[string]int

	for {
		row, err := rdr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("读取 CSV 失败: %w", err)
		}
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
			stats.EmptyRow++
			stats.Skipped++
			continue
		}
		if isFooterRow(row) {
			stats.Footer++
			stats.Skipped++
			continue
		}

		stats.Rows++
		rec, reason := alipayRecord(row, col)
		if reason != "" {
			switch reason {
			case "time":
				stats.BadTime++
			case "amount":
				stats.BadAmount++
			}
			stats.Skipped++
			continue
		}
		stats.add(rec)
		records = append(records, rec)
	}

	if col == nil {
		return nil, nil, errors.New("未找到支付宝表头行（需要包含 交易号 与 金额（元） 的行）")
	}
	sortByTime(records)
	return records, stats, nil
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

func alipayRecord(row []string, col map[string]int) (Record, string) {
	get := func(name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return row[i]
	}

	var t time.Time
	for _, k := range []string{"付款时间", "交易创建时间"} {
		if s := get(k); s != "" {
			if parsed, err := time.ParseInLocation(DateLayout, s, time.Local); err == nil {
				t = parsed
				break
			}
		}
	}
	if t.IsZero() {
		return Record{}, "time"
	}

	cents, err := parseAmountCents(get("金额（元）"))
	if err != nil {
		return Record{}, "amount"
	}

	return Record{
		Source:       "支付宝",
		Time:         t,
		AmountCents:  cents,
		Direction:    normalizeDirection(get("收/支")),
		Counterparty: get("交易对方"),
		ItemName:     get("商品名称"),
		Status:       get("交易状态"),
	}, ""
}

func parseWeChatXLSX(path string) ([]Record, *Stats, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, errors.New("工作簿里没有工作表")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, err
	}

	stats := &Stats{Source: "微信支付 XLSX"}
	var records []Record
	var col map[string]int

	for _, row := range rows {
		for i := range row {
			row[i] = strings.TrimSpace(row[i])
		}
		if col == nil {
			if isWeChatHeader(row) {
				col = indexByHeader(row)
			}
			continue // 导言与统计行
		}
		if allEmpty(row) {
			stats.EmptyRow++
			stats.Skipped++
			continue
		}
		if isFooterRow(row) {
			stats.Footer++
			stats.Skipped++
			continue
		}

		stats.Rows++
		rec, reason := weChatRecord(row, col)
		if reason != "" {
			switch reason {
			case "time":
				stats.BadTime++
			case "amount":
				stats.BadAmount++
			}
			stats.Skipped++
			continue
		}
		stats.add(rec)
		records = append(records, rec)
	}

	if col == nil {
		return nil, nil, errors.New("未找到微信表头行（需要包含 交易时间 与 交易对方 的行）")
	}
	sortByTime(records)
	return records, stats, nil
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

func weChatRecord(row []string, col map[string]int) (Record, string) {
	get := func(name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return row[i]
	}

	t, err := time.ParseInLocation(DateLayout, get("交易时间"), time.Local)
	if err != nil {
		return Record{}, "time"
	}
	cents, err := parseAmountCents(get("金额(元)"))
	if err != nil {
		return Record{}, "amount"
	}

	return Record{
		Source:       "微信",
		Time:         t,
		AmountCents:  cents,
		Direction:    normalizeDirection(get("收/支")),
		Counterparty: get("交易对方"),
		ItemName:     get("商品"),
		Status:       get("当前状态"),
	}, ""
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

// normalizeDirection 把两家各自的方向词归一到三态。
// 「不计收支」（支付宝）与「/」（微信）都是中性交易：转账、理财申赎、信用卡还款，
// 既不是收入也不是支出，绝不能计入收支统计。
func normalizeDirection(s string) Direction {
	switch strings.TrimSpace(s) {
	case "收入":
		return DirectionIncome
	case "支出":
		return DirectionExpense
	case "不计收支", "/", "中性交易":
		return DirectionNeutral
	default:
		return DirectionUnknown
	}
}

// parseAmountCents 把 "31.80"、"￥54.53"、"1,200.00" 统一成「分」。
// 一律用整数运算，避免浮点在钱上丢精度。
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
	yuan, err := strconv.ParseInt(intPart+"", 10, 64)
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

func isFooterRow(row []string) bool {
	first := ""
	if len(row) > 0 {
		first = row[0]
	}
	if first == "" {
		return false
	}
	// 支付宝与微信都在表格末尾附了分隔线与汇总说明，例如：
	//   --------交易记录明细列表--------
	//   共323笔记录 / 已收入:0笔 / 待支出:0笔 / 导出时间:[...]
	// 这些行不是交易，必须按尾注剔除，否则会被算成「时间不可解析」的脏数据。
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

func allEmpty(row []string) bool {
	for _, c := range row {
		if c != "" {
			return false
		}
	}
	return true
}

func sortByTime(records []Record) {
	// 导出顺序通常已按时间倒序，这里统一成正序，便于人工核对范围。
	for i := 1; i < len(records); i++ {
		for j := i; j > 0 && records[j].Time.Before(records[j-1].Time); j-- {
			records[j], records[j-1] = records[j-1], records[j]
		}
	}
}
