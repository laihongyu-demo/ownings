// Command s01-fts5 是 M0 spike ① 的验证程序。
//
// 目标（需求文档 12.7 ①）：FTS5 虚表能建成功；中文样例（物品名/别名）检索 P95 < 100ms。
//
// 真正的难点不在性能，而在**中文怎么切词**。SQLite 自带的 unicode61 分词器把一整串
// 连续汉字当成一个 token，也就是说「蒙牛纯牛奶250ml」整体是一个词，搜「牛奶」永远搜不到。
// 所以本程序同时建了四种索引策略做对比，用数据决定 M2 用哪一种：
//
//	A. LIKE '%kw%'            基线，不用索引
//	B. FTS5 unicode61 原始文本  验证「不切词会怎样」
//	C. FTS5 trigram            三元组，验证短词（2 字中文）是否失效
//	D. FTS5 unicode61 + 逐字切分 把汉字拆成单字 token，靠短语查询还原相邻关系
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	_ "modernc.org/sqlite"
)

// item 是造数用的物品档案，字段对应需求文档 8.3 的 item 表里参与检索的部分。
type item struct {
	ID    int
	Name  string
	Alias string
	Brand string
	Spec  string
}

var brands = []string{
	"蒙牛", "伊利", "光明", "维达", "心相印", "清风", "蓝月亮", "立白", "清扬", "海飞丝",
	"小米", "华为", "罗技", "倍思", "三只松鼠", "良品铺子", "得力", "晨光", "苏泊尔", "九阳",
}

var products = []string{
	"纯牛奶", "酸奶", "抽纸", "卷纸", "洗手液", "洗衣液", "洗面奶", "牙膏", "洗发水", "沐浴露",
	"蓝牙耳机", "数据线", "机械键盘", "无线鼠标", "充电宝", "坚果", "饼干", "咖啡豆", "矿泉水", "食用油",
}

var specs = []string{
	"250ml×12盒", "500ml", "3层100抽×24包", "1.5L", "500g", "2kg", "5kg", "128GB", "20000mAh", "750ml",
}

var aliases = []string{
	"", "", "", "奶", "纸巾", "抽纸纸", "耳机子", "键盘子", "日用品", "零食",
}

// queryCases 是检索场景，全部取自真实使用习惯。
type queryCase struct {
	Name string
	Kw   string // 用户输入的关键词
}

var queryCases = []queryCase{
	{"二字中文词", "牛奶"},
	{"二字中文词(非词首)", "耳机"},
	{"三字中文词", "洗面奶"},
	{"品牌词", "蒙牛"},
	{"商品词", "抽纸"},
	{"单字", "纸"},
}

func main() {
	n := flag.Int("n", 10000, "造数条数")
	rounds := flag.Int("rounds", 200, "每个策略的查询次数（取 P95 需要足够样本）")
	flag.Parse()

	dbPath := filepath.Join(os.TempDir(), fmt.Sprintf("spike01-%d.db", time.Now().UnixNano()))
	defer func() { _ = os.Remove(dbPath) }()

	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		fatal("打开数据库失败", err)
	}
	defer func() { _ = db.Close() }()

	fmt.Printf("SQLite 版本: %s\n", scalar(db, "SELECT sqlite_version()"))
	fmt.Printf("FTS5 编译选项: %s\n", fts5Status(db))

	items := generate(*n)

	start := time.Now()
	if err := setup(db, items); err != nil {
		fatal("建表与写入失败", err)
	}
	fmt.Printf("建表 + 写入 %d 条 + 建 3 个 FTS5 索引: %.2fs\n\n", len(items), time.Since(start).Seconds())

	fmt.Printf("%-22s %6s %6s %6s %8s %8s %8s %8s\n",
		"策略", "命中数", "P50ms", "P95ms", "最大ms", "合格", "验证词", "样例")
	fmt.Println(strings.Repeat("-", 92))

	for _, strategy := range []struct {
		name string
		run  func(*sql.DB, string) (int, error)
	}{
		{"A. LIKE '%kw%'（基线）", searchLike},
		{"B. FTS5 unicode61 原始", searchFTSText},
		{"C. FTS5 trigram", searchFTSTrigram},
		{"D. FTS5 unicode61 逐字", searchFTSChars},
	} {
		report(db, strategy.name, strategy.run, *rounds)
	}

	fmt.Println()
	fmt.Println("命中数说明：0 表示该策略对该关键词**根本搜不到**，不是性能问题。")
}

// report 跑一个策略的全部查询场景，打印每个场景的统计。
func report(db *sql.DB, label string, run func(*sql.DB, string) (int, error), rounds int) {
	for _, qc := range queryCases {
		hits, err := run(db, qc.Kw)
		if err != nil {
			fmt.Printf("%-22s  错误: %v\n", label, err)
			continue
		}

		samples := make([]time.Duration, 0, rounds)
		for i := 0; i < rounds; i++ {
			t0 := time.Now()
			if _, err := run(db, qc.Kw); err != nil {
				fmt.Printf("%-22s  查询失败: %v\n", label, err)
				break
			}
			samples = append(samples, time.Since(t0))
		}
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		p50 := percentile(samples, 50)
		p95 := percentile(samples, 95)
		maxv := samples[len(samples)-1]

		pass := "否"
		if hits > 0 && p95 < 100*time.Millisecond {
			pass = "是"
		}
		fmt.Printf("%-22s %6d %6.2f %6.2f %8.2f %8s %8s %8s\n",
			label, hits,
			float64(p50.Microseconds())/1000,
			float64(p95.Microseconds())/1000,
			float64(maxv.Microseconds())/1000,
			pass, qc.Name, qc.Kw)
	}
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := (len(sorted) - 1) * p / 100
	return sorted[idx]
}

// ---------- 四种策略 ----------

// searchLike 是基线：不用索引的朴素子串匹配。
func searchLike(db *sql.DB, kw string) (int, error) {
	return countRows(db,
		`SELECT COUNT(*) FROM items WHERE name LIKE ? OR alias LIKE ? OR brand LIKE ?`,
		"%"+kw+"%", "%"+kw+"%", "%"+kw+"%")
}

// searchFTSText 直接把原文喂给 unicode61，用来证明「不切词搜不到中间的字」。
func searchFTSText(db *sql.DB, kw string) (int, error) {
	return countRows(db, `SELECT COUNT(*) FROM items_fts_text WHERE items_fts_text MATCH ?`, kw)
}

// searchFTSTrigram 用三元组分词器，看它对 2 字中文是否失效。
func searchFTSTrigram(db *sql.DB, kw string) (int, error) {
	return countRows(db, `SELECT COUNT(*) FROM items_fts_trigram WHERE items_fts_trigram MATCH ?`, kw)
}

// searchFTSChars 先把查询词逐字拆开，再作为短语查询，还原「相邻才算命中」的语义。
func searchFTSChars(db *sql.DB, kw string) (int, error) {
	phrase := `"` + strings.TrimSpace(splitCJK(kw)) + `"`
	return countRows(db, `SELECT COUNT(*) FROM items_fts_char WHERE items_fts_char MATCH ?`, phrase)
}

// ---------- 建表与造数 ----------

func setup(db *sql.DB, items []item) error {
	stmts := []string{
		`CREATE TABLE items (
			id     INTEGER PRIMARY KEY,
			name   TEXT NOT NULL,
			alias  TEXT NOT NULL DEFAULT '',
			brand  TEXT NOT NULL DEFAULT '',
			spec   TEXT NOT NULL DEFAULT ''
		)`,
		// 原始文本索引：验证不切词的效果
		`CREATE VIRTUAL TABLE items_fts_text USING fts5(name, alias, brand, tokenize='unicode61')`,
		`CREATE VIRTUAL TABLE items_fts_trigram USING fts5(name, alias, brand, tokenize='trigram')`,
		`CREATE VIRTUAL TABLE items_fts_char USING fts5(name, alias, brand, tokenize='unicode61')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("执行 %q 失败: %w", firstLine(s), err)
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	insItem, err := tx.Prepare(`INSERT INTO items (id, name, alias, brand, spec) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = insItem.Close() }()

	insText, err := tx.Prepare(`INSERT INTO items_fts_text (rowid, name, alias, brand) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = insText.Close() }()

	insTri, err := tx.Prepare(`INSERT INTO items_fts_trigram (rowid, name, alias, brand) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = insTri.Close() }()

	insChar, err := tx.Prepare(`INSERT INTO items_fts_char (rowid, name, alias, brand) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = insChar.Close() }()

	for _, it := range items {
		if _, err := insItem.Exec(it.ID, it.Name, it.Alias, it.Brand, it.Spec); err != nil {
			return err
		}
		if _, err := insText.Exec(it.ID, it.Name, it.Alias, it.Brand); err != nil {
			return err
		}
		if _, err := insTri.Exec(it.ID, it.Name, it.Alias, it.Brand); err != nil {
			return err
		}
		if _, err := insChar.Exec(it.ID, splitCJK(it.Name), splitCJK(it.Alias), splitCJK(it.Brand)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// generate 造 n 条拟真物品名：品牌 + 商品 + 规格 [+ 序号]，保证名称唯一。
func generate(n int) []item {
	rng := rand.New(rand.NewSource(20261213))
	out := make([]item, 0, n)
	for i := 0; i < n; i++ {
		b := brands[rng.Intn(len(brands))]
		p := products[rng.Intn(len(products))]
		s := specs[rng.Intn(len(specs))]
		a := aliases[rng.Intn(len(aliases))]
		name := fmt.Sprintf("%s%s %s", b, p, s)
		if i >= len(brands)*len(products)*len(specs) {
			name = fmt.Sprintf("%s%s %s #%d", b, p, s, i)
		}
		out = append(out, item{ID: i + 1, Name: name, Alias: a, Brand: b, Spec: s})
	}
	return out
}

// splitCJK 把汉字逐字拆开，其余字符（英文、数字、符号）原样保留成词。
// 这是「中文 simple 分词」的最小实现，不引入任何第三方分词库。
func splitCJK(s string) string {
	var b strings.Builder
	var ascii strings.Builder

	flush := func() {
		if ascii.Len() > 0 {
			b.WriteString(ascii.String())
			b.WriteByte(' ')
			ascii.Reset()
		}
	}
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			flush()
			b.WriteRune(r)
			b.WriteByte(' ')
			continue
		}
		if unicode.IsSpace(r) {
			flush()
			continue
		}
		ascii.WriteRune(r)
	}
	flush()
	return strings.TrimSpace(b.String())
}

// ---------- 小工具 ----------

func countRows(db *sql.DB, query string, args ...any) (int, error) {
	var n int
	err := db.QueryRow(query, args...).Scan(&n)
	return n, err
}

func scalar(db *sql.DB, query string) string {
	var s string
	if err := db.QueryRow(query).Scan(&s); err != nil {
		return "(读取失败)"
	}
	return s
}

// fts5Status 直接问 SQLite 有没有编进 FTS5，而不是相信文档。
func fts5Status(db *sql.DB) string {
	rows, err := db.Query(`PRAGMA compile_options`)
	if err != nil {
		return "(无法读取 compile_options)"
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var opt string
		if err := rows.Scan(&opt); err != nil {
			continue
		}
		if strings.Contains(opt, "FTS5") {
			return opt
		}
	}
	return "(未发现 FTS5 编译选项)"
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

func fatal(msg string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", msg, err)
	os.Exit(1)
}
