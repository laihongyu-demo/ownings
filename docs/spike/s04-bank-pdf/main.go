// Command s04-bank-pdf 是 M0 spike ④ 的验证程序。
//
// 目标（需求文档 12.7 ④）：对工行 / 中信 / 招行各一份真实流水，
// 验证「文本提取 + 表格结构识别」，并给出「可行 / 不可行 + 建议里程碑」的结论。
//
// 选型：github.com/ledongthuc/pdf（BSD-3-Clause，纯 Go，无需 CGO）。
// 它提供按「行」聚合的 GetTextByRow，能拿到每个文本片段的 X/Y 坐标，
// 这是把表格还原成列的前提。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/ledongthuc/pdf"
)

func main() {
	file := flag.String("file", "", "PDF 路径")
	pages := flag.Int("pages", 2, "最多解析前 N 页")
	show := flag.Int("rows", 12, "每页打印前 N 行")
	yTol := flag.Float64("ytol", 3.0, "按 Y 聚类成行的容差（磅）")
	debug := flag.Bool("debug", false, "打印每个文本片段的坐标")
	flag.Parse()

	if *file == "" {
		fmt.Fprintln(os.Stderr, "用法: s04-bank-pdf -file <PDF>")
		os.Exit(2)
	}

	info, err := inspect(*file, *pages, *show, *yTol, *debug)
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析失败: %v\n", err)
		os.Exit(1)
	}
	info.print(*file)
}

type pageInfo struct {
	Index     int
	Rows      int
	Runes     int
	CJK       int
	Digits    int
	DateRows  int
	MoneyRows int
	Sample    [][]string
}

type docInfo struct {
	PageCount  int
	Pages      []pageInfo
	TotalRows  int
	TotalRunes int
	TotalCJK   int
	DateRows   int
	MoneyRows  int
	ParseErrs  []string
}

func inspect(path string, maxPages, showRows int, yTol float64, debug bool) (*docInfo, error) {
	f, r, err := pdf.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	di := &docInfo{PageCount: r.NumPage()}
	limit := maxPages
	if limit <= 0 || limit > di.PageCount {
		limit = di.PageCount
	}

	for i := 1; i <= limit; i++ {
		pi := readPage(r, i, showRows, yTol, debug, &di.ParseErrs)
		di.Pages = append(di.Pages, pi)
		di.TotalRows += pi.Rows
		di.TotalRunes += pi.Runes
		di.TotalCJK += pi.CJK
		di.DateRows += pi.DateRows
		di.MoneyRows += pi.MoneyRows
	}
	return di, nil
}

// readPage 单独包一层 recover：第三方 PDF 库遇到畸形对象会 panic，
// 一个坏页不应该让整份文档解析中断。
func readPage(r *pdf.Reader, index, showRows int, yTol float64, debug bool, errs *[]string) (pi pageInfo) {
	pi.Index = index
	defer func() {
		if rec := recover(); rec != nil {
			*errs = append(*errs, fmt.Sprintf("第 %d 页 panic: %v", index, rec))
			pi.Sample = append(pi.Sample, []string{"(该页解析崩溃)"})
		}
	}()

	page := r.Page(index)
	if page.V.IsNull() {
		*errs = append(*errs, fmt.Sprintf("第 %d 页为空", index))
		return pi
	}

	// 不用库自带的 GetTextByRow：它对「多行单元格」和「整页一个文本块」都无能为力。
	// 这里拿全部文本片段，按 Y 坐标自己聚类成行，容差可调。
	content := page.Content().Text
	items := make([]pdf.Text, 0, len(content))
	for _, t := range content {
		if strings.TrimSpace(t.S) == "" {
			continue
		}
		items = append(items, t)
	}
	if debug {
		for i, t := range items {
			if i >= 40 {
				fmt.Printf("  … 共 %d 个文本片段\n", len(items))
				break
			}
			fmt.Printf("  [%3d] X=%7.2f Y=%7.2f S=%q\n", i, t.X, t.Y, t.S)
		}
	}

	for _, texts := range clusterRows(items, yTol) {
		cells := joinByX(texts)
		line := strings.Join(cells, " ")
		if strings.TrimSpace(line) == "" {
			continue
		}
		pi.Rows++
		for _, ru := range line {
			pi.Runes++
			switch {
			case unicode.Is(unicode.Han, ru):
				pi.CJK++
			case unicode.IsDigit(ru):
				pi.Digits++
			}
		}
		if looksLikeDate(line) {
			pi.DateRows++
		}
		if looksLikeMoney(line) {
			pi.MoneyRows++
		}
		if len(pi.Sample) < showRows {
			pi.Sample = append(pi.Sample, cells)
		}
	}
	return pi
}

// clusterRows 按 Y 坐标把文本片段聚成行，行内再按 X 排序。
// 不同银行的「行」定义不同：招行的行是标准表格行；工行一条流水跨 4 个视觉行
// （日期 / 户名 / 明细 / 时间各占一行）；中信银行整页内容几乎同一个 Y。
// 容差因此做成可调参数，由各适配器按自己的版面设置。
func clusterRows(items []pdf.Text, yTol float64) [][]pdf.Text {
	if len(items) == 0 {
		return nil
	}
	sortedItems := append([]pdf.Text(nil), items...)
	sort.SliceStable(sortedItems, func(i, j int) bool {
		if sortedItems[i].Y != sortedItems[j].Y {
			return sortedItems[i].Y > sortedItems[j].Y // PDF 的 Y 向上为正
		}
		return sortedItems[i].X < sortedItems[j].X
	})

	var rows [][]pdf.Text
	var cur []pdf.Text
	var curY float64
	for i, t := range sortedItems {
		if i == 0 {
			curY = t.Y
			cur = append(cur, t)
			continue
		}
		if curY-t.Y <= yTol {
			cur = append(cur, t)
			continue
		}
		rows = append(rows, sortByX(cur))
		cur = []pdf.Text{t}
		curY = t.Y
	}
	if len(cur) > 0 {
		rows = append(rows, sortByX(cur))
	}
	return rows
}

func sortByX(texts []pdf.Text) []pdf.Text {
	out := append([]pdf.Text(nil), texts...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].X < out[j].X })
	return out
}

// joinByX 把同一行里的片段按 X 间距合并成单元格。
//
// 关键点：汉字常被拆成「一字一个片段」，此时若在片段之间补空格，
// 「交易日期」会变成「交 易 日 期」。所以只在**间距明显大于零**时才切断单元格，
// 相邻（或共用同一坐标）的片段直接拼接。
func joinByX(texts []pdf.Text) []string {
	const gap = 1.5
	var cells []string
	var cur strings.Builder
	var endX float64
	started := false

	for _, t := range texts {
		s := strings.TrimSpace(t.S)
		if s == "" {
			continue
		}
		right := t.X + t.W
		if !started {
			cur.WriteString(s)
			endX = right
			started = true
			continue
		}
		if t.X-endX > gap {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			cur.WriteString(s)
			endX = right
			continue
		}
		cur.WriteString(s)
		if right > endX {
			endX = right
		}
	}
	if started {
		cells = append(cells, strings.TrimSpace(cur.String()))
	}
	return cells
}

func looksLikeDate(s string) bool {
	for _, sep := range []string{"-", "/", "年"} {
		_ = sep
	}
	// 粗略判断：包含 4 位年份 + 分隔符。够用即可，正式实现由适配器按格式声明。
	hasYear := false
	for i := 0; i+4 <= len(s); i++ {
		if isAllDigits(s[i : i+4]) {
			hasYear = true
			break
		}
	}
	if !hasYear {
		return false
	}
	return strings.ContainsAny(s, "-/年月")
}

func looksLikeMoney(s string) bool {
	// 金额特征：存在小数点后两位的数字
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '.' && isDigit(s[i+1]) && isDigit(s[i+2]) {
			return true
		}
	}
	return false
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func (d *docInfo) print(path string) {
	fmt.Printf("文件      : %s（%s）\n", filepath.Base(path), humanSize(path))
	fmt.Printf("总页数    : %d（本次解析前 %d 页）\n", d.PageCount, len(d.Pages))
	fmt.Printf("文本行数  : %d\n", d.TotalRows)
	fmt.Printf("字符统计  : 共 %d 字符，其中汉字 %d、数字 %d\n", d.TotalRunes, d.TotalCJK, d.TotalDigits())
	fmt.Printf("疑似交易行: 含日期 %d 行 / 含金额 %d 行\n", d.DateRows, d.MoneyRows)
	fmt.Printf("判定      : %s\n", d.verdict())

	if len(d.ParseErrs) > 0 {
		fmt.Printf("\n解析异常 %d 条：\n", len(d.ParseErrs))
		for i, e := range d.ParseErrs {
			if i >= 5 {
				fmt.Printf("  … 其余 %d 条省略\n", len(d.ParseErrs)-5)
				break
			}
			fmt.Printf("  - %s\n", e)
		}
	}

	for _, p := range d.Pages {
		fmt.Printf("\n--- 第 %d 页（%d 行，汉字 %d）---\n", p.Index, p.Rows, p.CJK)
		for _, cells := range p.Sample {
			fmt.Printf("  %s\n", strings.Join(cells, " | "))
		}
	}
}

func (d *docInfo) TotalDigits() int {
	n := 0
	for _, p := range d.Pages {
		n += p.Digits
	}
	return n
}

// verdict 给出可判定结论：纯文本可提取 / 疑似扫描件 / 提取异常。
func (d *docInfo) verdict() string {
	switch {
	case d.TotalRows == 0:
		return "❌ 提取不到任何文本行 —— 疑似纯扫描件"
	case d.TotalCJK == 0 && d.TotalRunes > 0:
		return "⚠️ 有文本但无汉字 —— 字体缺少 ToUnicode，中文变乱码"
	case d.DateRows > 0 && d.MoneyRows > 0:
		return "✅ 文本层可提取，且能识别出交易行特征"
	default:
		return "⚠️ 能提取文本，但未识别出交易行特征，需人工核对"
	}
}

func humanSize(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "未知大小"
	}
	return fmt.Sprintf("%.0f KB", float64(st.Size())/1024)
}
