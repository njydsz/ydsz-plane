// Package idgen 生成进程内唯一、趋势递增的雪花风格 ID。
//
// 格式：(ms << 22) | seq，seq 为同一毫秒内的自增序列（22 bit）。
// 相比「同毫秒随机低 22 位」的实现，本实现保证**同进程内绝不碰撞**
// （随机方案在批量生成时有可观的生日碰撞概率，例如 1000 次/毫秒量级下约 12%）。
package idgen

import (
	"sync"
	"time"
)

const seqBits = 22
const seqMask = (int64(1) << seqBits) - 1

var (
	mu      sync.Mutex
	lastMs  int64
	lastSeq int64
	started bool
)

// Next 返回下一个唯一 ID（正数，同进程内趋势递增）。
func Next() int64 {
	mu.Lock()
	defer mu.Unlock()

	ms := time.Now().UnixMilli()
	if !started {
		started = true
		lastMs = ms
		lastSeq = 0
		return ms << seqBits
	}
	switch {
	case ms == lastMs:
		lastSeq++
	case ms > lastMs:
		lastMs = ms
		lastSeq = 0
	default:
		// 时钟回拨：沿用上一时间戳继续自增，保持单调与唯一
		lastMs++
		lastSeq = 0
	}
	if lastSeq > seqMask {
		// 极端情况：单毫秒内耗尽序列（>419 万），推进到下一毫秒
		lastMs++
		lastSeq = 0
	}
	return (lastMs << seqBits) | lastSeq
}
