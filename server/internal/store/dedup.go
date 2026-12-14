package store

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// MatchStrength 是匹配强度。
type MatchStrength string

const (
	// StrengthStrong 一方商户名包含另一方——几乎可以确定是同一笔。
	StrengthStrong MatchStrength = "strong"
	// StrengthMedium 归一化后相等——可以自动打标。
	StrengthMedium MatchStrength = "medium"
	// StrengthWeak 仅靠「支付通道名 + 金额时间吻合」——必须人工确认，
	// 因为同一分钟内两笔同额消费（如连续两次扫码）会被误判。
	StrengthWeak MatchStrength = "weak"
)

// DedupCandidate 是一组疑似重复。
type DedupCandidate struct {
	KeepID       int64
	DupID        int64
	Strength     MatchStrength
	SecondsApart int
	Amount       int64
	Direction    Direction
	KeepMerchant string
	DupMerchant  string
	KeepAccount  int64
	DupAccount   int64
	Reason       string
}

// 已知支付通道名。银行流水里常见，用来识别「弱匹配」。
var channelNames = []string{"支付宝", "财付通", "微信", "银联", "快捷支付", "网联", "京东支付"}

// ScanDuplicates 扫描疑似重复（需求 7.1.4 / 9.2）。
//
// 判定：金额一致 + 方向一致 + 时间差在窗口内 + 分属不同账户。
// 强制排除：转账成对（transfer_pair_id 非空）——它们天然满足前三个条件，
// 一旦纳入，用户每一笔转账都会被判成重复（见设计稿 02 第 2 节）。
//
// 自动打标：strong / medium；weak 只返回给人工确认。
func (s *Store) ScanDuplicates(window time.Duration) (autoMarked []DedupCandidate, pending []DedupCandidate, err error) {
	candidates, err := s.findDedupCandidates(window)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range candidates {
		if c.Strength == StrengthWeak {
			pending = append(pending, c)
			continue
		}
		if err := s.ApplyDedup(c.KeepID, c.DupID); err != nil {
			return autoMarked, pending, fmt.Errorf("打标失败（keep=%d dup=%d）: %w", c.KeepID, c.DupID, err)
		}
		autoMarked = append(autoMarked, c)
	}
	return autoMarked, pending, nil
}

// findDedupCandidates 只做计算，不写库。
func (s *Store) findDedupCandidates(window time.Duration) ([]DedupCandidate, error) {
	rows, err := s.db.Query(`
		SELECT id, account_id, occur_date, amount, direction, merchant, raw_description
		  FROM "transaction"
		 WHERE deleted_at IS NULL
		   AND transfer_pair_id IS NULL
		   AND duplicate_of IS NULL
		 ORDER BY amount, occur_date`)
	if err != nil {
		return nil, fmt.Errorf("查询待去重交易失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	type row struct {
		id         int64
		accountID  int64
		occurDate  time.Time
		amount     int64
		direction  Direction
		merchant   string
		hasRawDesc bool
	}
	var all []row
	for rows.Next() {
		var (
			r       row
			dateStr string
			dir     string
			rawDesc string
		)
		if err := rows.Scan(&r.id, &r.accountID, &dateStr, &r.amount, &dir, &r.merchant, &rawDesc); err != nil {
			return nil, err
		}
		r.occurDate, _ = time.Parse(timeLayout, dateStr)
		r.direction = Direction(dir)
		r.hasRawDesc = strings.TrimSpace(rawDesc) != ""
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 同一账户内的重复由 external_id 唯一索引负责，这里只比对跨账户的。
	var out []DedupCandidate
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			a, b := all[i], all[j]
			if a.amount != b.amount || a.direction != b.direction {
				continue
			}
			if a.accountID == b.accountID {
				continue
			}
			diff := a.occurDate.Sub(b.occurDate)
			if diff < 0 {
				diff = -diff
			}
			if diff > window {
				continue
			}

			strength, reason := merchantRelation(a.merchant, b.merchant)
			keep, dup := choosePrimary(a.id, a.hasRawDesc, b.id, b.hasRawDesc)
			out = append(out, DedupCandidate{
				KeepID:       keep,
				DupID:        dup,
				Strength:     strength,
				SecondsApart: int(diff.Seconds()),
				Amount:       a.amount,
				Direction:    a.direction,
				KeepMerchant: a.merchant,
				DupMerchant:  b.merchant,
				KeepAccount:  a.accountID,
				DupAccount:   b.accountID,
				Reason:       reason,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Strength != out[j].Strength {
			return out[i].Strength < out[j].Strength
		}
		return out[i].SecondsApart < out[j].SecondsApart
	})
	return out, nil
}

// choosePrimary 决定哪条作为主记录。
//
// 简化规则：带 raw_description 的优先（那是平台导入的行，信息更全）；
// 否则保留 id 较小的（导入更早）。
// 需求 7.2.2/7.1.4 希望「支付平台账单优先于银行流水」，
// 但 transaction 表本身不记录平台，只能靠这一近似判断，已在设计稿中标注。
func choosePrimary(idA int64, aHasDesc bool, idB int64, bHasDesc bool) (keep, dup int64) {
	switch {
	case aHasDesc && !bHasDesc:
		return idA, idB
	case !aHasDesc && bHasDesc:
		return idB, idA
	default:
		if idA < idB {
			return idA, idB
		}
		return idB, idA
	}
}

// merchantRelation 判断两条记录的商户关系。
func merchantRelation(a, b string) (MatchStrength, string) {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" {
		return StrengthWeak, "商户名为空，仅凭金额与时间疑似"
	}
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return StrengthStrong, "商户名互相包含"
	}
	if normalizeMerchant(a) == normalizeMerchant(b) {
		return StrengthMedium, "商户名归一化后相同"
	}
	if isChannelName(a) || isChannelName(b) {
		return StrengthWeak, "一方仅为支付通道名，需人工确认"
	}
	// 金额与时间都吻合但商户名毫无关系：仍可能是同一笔，
	// 但风险更高，交给人工判断而不是自动打标。
	return StrengthWeak, "金额与时间吻合但商户名无关，需人工确认"
}

func isChannelName(s string) bool {
	for _, c := range channelNames {
		if strings.Contains(s, c) {
			return true
		}
	}
	return false
}

func normalizeMerchant(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r == ' ' || r == '-' || r == '_' || r == '（' || r == '）' || r == '(' || r == ')' || r == '·' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ApplyDedup 把 dup 标记为 keep 的重复（打标不删除，需求 7.1.4）。
func (s *Store) ApplyDedup(keepID, dupID int64) error {
	if keepID == dupID {
		return fmt.Errorf("%w: 主记录与重复记录不能是同一条", ErrInvalid)
	}
	// 校验两条都不是转账：转账绝不参与去重。
	var transferPair sql.NullInt64
	err := s.db.QueryRow(
		`SELECT transfer_pair_id FROM "transaction" WHERE id = ? AND deleted_at IS NULL`, dupID).Scan(&transferPair)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: 记录 %d 不存在或已删除", ErrNotFound, dupID)
	}
	if err != nil {
		return err
	}
	if transferPair.Valid {
		return fmt.Errorf("%w: 转账不参与去重（transfer_pair_id 非空）", ErrInvalid)
	}

	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM "transaction" WHERE id = ? AND deleted_at IS NULL`, keepID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("%w: 主记录 %d 不存在或已删除", ErrNotFound, keepID)
	}

	res, err := s.db.Exec(
		`UPDATE "transaction" SET duplicate_of = ? WHERE id = ? AND deleted_at IS NULL`, keepID, dupID)
	if err != nil {
		return fmt.Errorf("打标失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: 记录 %d 未被标记", ErrNotFound, dupID)
	}
	return nil
}

// UndoDedup 撤销打标（需求 7.1.4：可人工撤销打标）。
func (s *Store) UndoDedup(dupID int64) error {
	res, err := s.db.Exec(
		`UPDATE "transaction" SET duplicate_of = NULL WHERE id = ? AND duplicate_of IS NOT NULL`, dupID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: 记录 %d 未被标记为重复", ErrNotFound, dupID)
	}
	return nil
}

// InOut 是收支合计，用于统计口径（需求 7.1.4：打标后统计去重）。
type InOut struct {
	Income  int64
	Expense int64
}

// SumForStatistics 汇总指定账户区间内的收支。
//
// 口径（三处过滤缺一不可）：
//   - deleted_at IS NULL   软删除不计
//   - duplicate_of IS NULL 去重后只算一条
//   - transfer_pair_id IS NULL 转账不是收支
//
// neutral 也不计入收支。这条口径由任务包 7.1.5 的报表复用。
func (s *Store) SumForStatistics(accountID *int64, from, to time.Time) (InOut, error) {
	where := []string{
		"deleted_at IS NULL",
		"duplicate_of IS NULL",
		"transfer_pair_id IS NULL",
		"occur_date >= ?", "occur_date <= ?",
	}
	args := []any{from.UTC().Format(timeLayout), to.UTC().Format(timeLayout)}
	if accountID != nil {
		where = append(where, "account_id = ?")
		args = append(args, *accountID)
	}

	query := `SELECT
	    COALESCE(SUM(CASE WHEN direction = 'income' AND refund_of IS NULL THEN amount ELSE 0 END), 0),
	    COALESCE(SUM(CASE WHEN direction = 'expense' THEN amount ELSE 0 END), 0)
	      - COALESCE(SUM(CASE WHEN direction = 'income' AND refund_of IS NOT NULL THEN amount ELSE 0 END), 0)
	  FROM "transaction"
	 WHERE ` + strings.Join(where, " AND ")

	var out InOut
	if err := s.db.QueryRow(query, args...).Scan(&out.Income, &out.Expense); err != nil {
		return InOut{}, fmt.Errorf("统计失败: %w", err)
	}
	return out, nil
}
