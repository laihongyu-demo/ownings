package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/adapter"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func rec(day int, amount int64, dir, extID string) adapter.Record {
	return adapter.Record{
		OccurDate:   time.Date(2026, 10, day, 12, 0, 0, 0, time.UTC),
		AmountCents: amount,
		Direction:   dir,
		Merchant:    "某商户",
		ExternalID:  extID,
	}
}

func TestCommitImport_InsertsRecords(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)

	res, err := s.CommitImport("alipay/csv", "hash-a", acc.ID, []adapter.Record{
		rec(1, 1000, "expense", "alipay:1"),
		rec(2, 2000, "income", "alipay:2"),
	})
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if res.Inserted != 2 || res.Duplicated != 0 {
		t.Errorf("inserted=%d duplicated=%d，期望 2/0", res.Inserted, res.Duplicated)
	}

	list, err := s.ListTransactions(store.TransactionFilter{})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 条流水，实际 %d", len(list))
	}
	for _, tx := range list {
		if tx.Source != "import" {
			t.Errorf("source 应为 import，实际 %q", tx.Source)
		}
	}
}

// 同一份文件重复导入必须被文件哈希挡住。
func TestCommitImport_RejectsSameFileHash(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)
	records := []adapter.Record{rec(1, 1000, "expense", "alipay:1")}

	if _, err := s.CommitImport("alipay/csv", "same-hash", acc.ID, records); err != nil {
		t.Fatalf("首次导入失败: %v", err)
	}
	if _, err := s.CommitImport("alipay/csv", "same-hash", acc.ID, records); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同一文件哈希应被拒绝，实际 %v", err)
	}
}

// 换了文件（哈希不同）但交易号相同 —— 靠 external_id 唯一索引挡重复。
// 这是「文件变了但交易没变」的真实场景：逐月导出、滚动区间重叠。
func TestCommitImport_ExternalIDDedupesAcrossFiles(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)
	records := []adapter.Record{
		rec(1, 1000, "expense", "alipay:1"),
		rec(2, 2000, "expense", "alipay:2"),
	}

	if _, err := s.CommitImport("alipay/csv", "hash-1", acc.ID, records); err != nil {
		t.Fatalf("首次导入失败: %v", err)
	}
	res, err := s.CommitImport("alipay/csv", "hash-2", acc.ID, records)
	if err != nil {
		t.Fatalf("二次导入失败: %v", err)
	}
	if res.Inserted != 0 {
		t.Errorf("不应重复插入，实际 inserted=%d", res.Inserted)
	}
	if res.Duplicated != 2 {
		t.Errorf("重复计数 = %d，期望 2", res.Duplicated)
	}
}

func TestCommitImport_RejectsInactiveAccount(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)
	if err := s.SetActive(acc.ID, false); err != nil {
		t.Fatalf("停用失败: %v", err)
	}
	if _, err := s.CommitImport("alipay/csv", "h", acc.ID, []adapter.Record{
		rec(1, 100, "expense", "alipay:1"),
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("停用账户应拒绝导入，实际 %v", err)
	}
}

func TestCommitImport_RejectsEmptyRecords(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)
	if _, err := s.CommitImport("alipay/csv", "h", acc.ID, nil); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("空记录应被拒绝，实际 %v", err)
	}
}

func TestRevokeImport_SoftDeletesAndIsIdempotent(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)

	res, err := s.CommitImport("alipay/csv", "hash-r", acc.ID, []adapter.Record{
		rec(1, 1000, "expense", "alipay:1"),
		rec(2, 2000, "expense", "alipay:2"),
	})
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}

	revoked, err := s.RevokeImport(res.ImportFileID)
	if err != nil {
		t.Fatalf("撤销失败: %v", err)
	}
	if revoked.Revoked != 2 {
		t.Errorf("撤销条数 = %d，期望 2", revoked.Revoked)
	}

	// 撤销是软删除：列表里看不到，但余额不再计入
	list, err := s.ListTransactions(store.TransactionFilter{})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("撤销后不应有可见流水，实际 %d", len(list))
	}

	// 重复撤销应被拒绝
	if _, err := s.RevokeImport(res.ImportFileID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("重复撤销应被拒绝，实际 %v", err)
	}

	// 不存在的批次
	if _, err := s.RevokeImport(999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的批次应返回 ErrNotFound，实际 %v", err)
	}
}

func TestListImportFiles(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountAlipay, 0)

	if _, err := s.CommitImport("alipay/csv", "h1", acc.ID, []adapter.Record{
		rec(1, 100, "expense", "alipay:1"),
	}); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if _, err := s.CommitImport("wechat/xlsx", "h2", acc.ID, []adapter.Record{
		rec(2, 200, "expense", "wechat:1"),
	}); err != nil {
		t.Fatalf("导入失败: %v", err)
	}

	files, err := s.ListImportFiles()
	if err != nil {
		t.Fatalf("列出批次失败: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("应有 2 个批次，实际 %d", len(files))
	}
	// 最新的在前
	if files[0].AdapterID != "wechat/xlsx" {
		t.Errorf("应按导入时间倒序，首条实际 %q", files[0].AdapterID)
	}
	if files[0].DateFrom.IsZero() {
		t.Error("批次应记录时间范围")
	}
}
