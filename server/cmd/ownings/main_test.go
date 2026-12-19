package main

import (
	"reflect"
	"testing"
)

// 回归测试：flag 出现在位置参数之后时不能被静默丢弃。
// 事故背景：`migrate down 1 --data X` 里的 --data 被丢弃，
// 导致回滚跑在默认 data 目录（真实数据库）上。
func TestSplitMigrateArgs(t *testing.T) {
	cases := []struct {
		args     []string
		wantSub  string
		wantRest []string
	}{
		{
			args:     []string{"down", "1", "--data", "C:\\tmp\\x"},
			wantSub:  "down",
			wantRest: []string{"--data", "C:\\tmp\\x", "1"},
		},
		{
			args:     []string{"up", "--data", "X"},
			wantSub:  "up",
			wantRest: []string{"--data", "X"},
		},
		{
			args:     []string{"--data", "X", "status"},
			wantSub:  "status",
			wantRest: []string{"--data", "X"},
		},
		{
			args:     []string{"down", "2"},
			wantSub:  "down",
			wantRest: []string{"2"},
		},
		{
			args:     []string{"status"},
			wantSub:  "status",
			wantRest: []string{},
		},
	}
	for _, c := range cases {
		sub, rest := splitMigrateArgs(c.args)
		if sub != c.wantSub {
			t.Errorf("args=%v: sub=%q，期望 %q", c.args, sub, c.wantSub)
		}
		if len(rest) != len(c.wantRest) || (len(rest) > 0 && !reflect.DeepEqual(rest, c.wantRest)) {
			t.Errorf("args=%v: rest=%v，期望 %v", c.args, rest, c.wantRest)
		}
	}
}
