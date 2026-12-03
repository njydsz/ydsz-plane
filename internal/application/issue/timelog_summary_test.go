package issue

import (
	"strings"
	"testing"
	"time"

	"github.com/njydsz/ydsz-plane/pkg/errs"
)

func TestParseTimeLogSummaryGroupBy(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", TimeLogSummaryByMember, false},
		{"member", TimeLogSummaryByMember, false},
		{"work_item", TimeLogSummaryByWorkItem, false},
		{"work-item", "", true},
		{"member ", "", true},
		{"foo", "", true},
	}
	for _, c := range cases {
		got, err := ParseTimeLogSummaryGroupBy(c.in)
		if c.wantErr {
			if err == nil {
				t.Fatalf("ParseTimeLogSummaryGroupBy(%q) 期望错误，实际 nil", c.in)
			}
			var appErr *errs.AppError
			if !errs.As(err, &appErr) {
				t.Fatalf("ParseTimeLogSummaryGroupBy(%q) 返回错误类型 %T，期望 *errs.AppError", c.in, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseTimeLogSummaryGroupBy(%q) 意外错误: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("ParseTimeLogSummaryGroupBy(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

func TestParseSummaryDateRange(t *testing.T) {
	t.Run("缺省默认近 30 天", func(t *testing.T) {
		start, end, err := ParseSummaryDateRange("", "")
		if err != nil {
			t.Fatalf("意外错误: %v", err)
		}
		if start == "" || end == "" {
			t.Fatalf("期望非空日期范围，实际 %q ~ %q", start, end)
		}
		sd, err1 := time.Parse("2006-01-02", start)
		ed, err2 := time.Parse("2006-01-02", end)
		if err1 != nil || err2 != nil {
			t.Fatalf("默认范围格式非法: %q ~ %q", start, end)
		}
		if int(ed.Sub(sd).Hours()/24) != 29 {
			t.Fatalf("默认范围应为 30 天（含今天），实际跨度 %v 天", ed.Sub(sd).Hours()/24)
		}
	})

	t.Run("合法自定义范围", func(t *testing.T) {
		start, end, err := ParseSummaryDateRange("2026-01-01", "2026-01-31")
		if err != nil {
			t.Fatalf("意外错误: %v", err)
		}
		if start != "2026-01-01" || end != "2026-01-31" {
			t.Fatalf("回显不符: %q ~ %q", start, end)
		}
	})

	t.Run("非法格式", func(t *testing.T) {
		for _, c := range [][2]string{
			{"2026/01/01", "2026-01-31"},
			{"2026-01-01", "01-31-2026"},
			{"not-a-date", "2026-01-31"},
		} {
			if _, _, err := ParseSummaryDateRange(c[0], c[1]); err == nil {
				t.Fatalf("ParseSummaryDateRange(%q, %q) 期望错误", c[0], c[1])
			}
		}
	})

	t.Run("起始晚于结束", func(t *testing.T) {
		_, _, err := ParseSummaryDateRange("2026-02-01", "2026-01-01")
		if err == nil {
			t.Fatal("期望 start > end 时报错")
		}
	})
}

func TestBuildTimeLogSummary(t *testing.T) {
	t.Run("分钟换算小时并按工时降序", func(t *testing.T) {
		rows := []summaryRow{
			{Key: "1001", Name: "张三", TotalMinutes: 90, Count: 2},
			{Key: "1002", Name: "李四", TotalMinutes: 480, Count: 5},
			{Key: "1003", Name: "王五", TotalMinutes: 30, Count: 1},
		}
		got := BuildTimeLogSummary(TimeLogSummaryByMember, "2026-01-01", "2026-01-07", rows)
		if got.Start != "2026-01-01" || got.End != "2026-01-07" || got.GroupBy != TimeLogSummaryByMember {
			t.Fatalf("元信息不符: %+v", got)
		}
		if len(got.Items) != 3 {
			t.Fatalf("期望 3 条，实际 %d", len(got.Items))
		}
		wantOrder := []string{"1002", "1001", "1003"}
		wantHours := []float64{8.0, 1.5, 0.5}
		for i, item := range got.Items {
			if item.Key != wantOrder[i] {
				t.Fatalf("第 %d 条 key = %q, 期望 %q（应按工时降序）", i, item.Key, wantOrder[i])
			}
			if item.Hours != wantHours[i] {
				t.Fatalf("第 %d 条 hours = %v, 期望 %v", i, item.Hours, wantHours[i])
			}
		}
		if got.Items[1].Name != "张三" || got.Items[1].Count != 2 {
			t.Fatalf("名称/条数映射错误: %+v", got.Items[1])
		}
	})

	t.Run("空行返回非 nil 空列表", func(t *testing.T) {
		got := BuildTimeLogSummary(TimeLogSummaryByWorkItem, "2026-01-01", "2026-01-07", nil)
		if got.Items == nil {
			t.Fatal("Items 应为非 nil 空切片，便于前端统一处理")
		}
		if len(got.Items) != 0 {
			t.Fatalf("期望空列表，实际 %d 条", len(got.Items))
		}
	})
}

// TestTimelogUnionSQLPlaceholderCount 确保并集 SQL 的占位符数量与传参一致（编译期无法发现，回归用）。
func TestTimelogUnionSQLPlaceholderCount(t *testing.T) {
	n := strings.Count(timelogUnionSQL, "$")
	if n != 12 { // 3 个分表 × 4 个占位符
		t.Fatalf("timelogUnionSQL 占位符数量 = %d, 期望 12", n)
	}
}
