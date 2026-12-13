// Package adapter 实现账单适配器的接口与注册表（需求 7.1.3 / D34）。
//
// 设计要点：
//   - 两个接口族里，M1 只实现 BillAdapter（账单类）；OrderAdapter 属 M5。
//   - 识别只按**内容指纹**，不看文件名（中信银行导出文件名是乱码，见 ADR-0003）。
//   - 适配器自己决定怎么从文件里划出行与列，接口不假设输入是规整二维表。
package adapter

import (
	"fmt"
	"sort"
	"time"
)

// Record 是归一后的账单记录，字段与 transaction 表对应。
type Record struct {
	OccurDate      time.Time
	AmountCents    int64
	Direction      string // income | expense | neutral
	Merchant       string
	RawDescription string // 平台原始商品名，不清洗（ADR-0004）
	RawCategory    string // 平台交易类型，如「转账」「微信红包」「商户消费」
	Memo           string
	Status         string
	ExternalID     string // <平台>:<平台交易号>（ADR-0007）
}

// SkippedRow 是不入库但必须让用户看见的行（ADR-0004：不入库 ≠ 丢弃）。
type SkippedRow struct {
	Line    int
	Reason  string
	Preview string
}

// Stats 汇总一次解析的结果，用于导入预览页。
type Stats struct {
	TotalRows int
	Parsed    int
	Skipped   int
	Footer    int
	BadTime   int
	BadAmount int
	Closed    int // 交易关闭
	UnknownSt int // 未知状态
	DateFrom  time.Time
	DateTo    time.Time
}

// SkipReasons 返回可直接展示给用户的原因分布。
func (s Stats) SkipReasons() string {
	return fmt.Sprintf("表尾汇总 %d / 交易关闭 %d / 状态未知 %d / 时间不可解析 %d / 金额不可解析 %d",
		s.Footer, s.Closed, s.UnknownSt, s.BadTime, s.BadAmount)
}

// Parsed 是一次解析的完整产物。
type Parsed struct {
	AdapterID string
	Platform  string
	Records   []Record
	Skipped   []SkippedRow
	Stats     Stats
	Warnings  []string
}

// BillAdapter 是账单类适配器接口。
type BillAdapter interface {
	// ID 形如 "alipay/csv"，写入 import_file.adapter_id。
	ID() string
	// Platform 是展示用平台名。
	Platform() string
	// Recognize 按内容指纹判断能否处理该文件。
	Recognize(data []byte) bool
	// Parse 解析出记录。
	Parse(data []byte) (Parsed, error)
}

var registry []BillAdapter

// Register 由各适配器在 init 中调用。
func Register(a BillAdapter) {
	registry = append(registry, a)
	sort.Slice(registry, func(i, j int) bool { return registry[i].ID() < registry[j].ID() })
}

// All 返回已注册的全部适配器。
func All() []BillAdapter {
	out := make([]BillAdapter, len(registry))
	copy(out, registry)
	return out
}

// Detect 按内容指纹依次尝试，返回第一个匹配的适配器。
func Detect(data []byte) (BillAdapter, bool) {
	for _, a := range registry {
		if a.Recognize(data) {
			return a, true
		}
	}
	return nil, false
}

// ByID 按 ID 查找适配器。
func ByID(id string) (BillAdapter, bool) {
	for _, a := range registry {
		if a.ID() == id {
			return a, true
		}
	}
	return nil, false
}
