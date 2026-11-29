package perfmetrics

import (
	"strings"
	"sync"
	"time"
)

// lastSample 保存某个 model+group 最近一次真正测到首字（TTFT）的样本。
// 模型广场的卡片展示“最近一次测量”的首字延迟，而不是窗口（24 小时）的加权
// 平均，所以 Record 采样时顺带保留最新一条，供 summary 接口使用。
type lastSample struct {
	ts      int64 // 采样时刻（Unix 毫秒），并发请求按它取最新
	ttftMs  int64
	hasTtft bool
}

type lastSampleEntry struct {
	mu     sync.Mutex
	sample lastSample
}

const lastSampleKeySeparator = "\x00"

// lastSamples 的键是 model + "\x00" + group，这样 summary 能按调用方可访问的
// 分组取值，不会把别的分组的延迟混进来。
var lastSamples sync.Map

func lastSampleKey(modelName string, group string) string {
	return modelName + lastSampleKeySeparator + group
}

func loadLastSampleEntry(key string) *lastSampleEntry {
	actual, _ := lastSamples.LoadOrStore(key, &lastSampleEntry{})
	return actual.(*lastSampleEntry)
}

// trackLastSample 记录一次完成的请求样本。只有真的测到首字的样本才入表：非流式
// 请求和失败请求本身没有首字测量值，不能覆盖掉上一条有意义的测量。
func trackLastSample(sample Sample) {
	if !sample.HasTtft || sample.TtftMs < 0 {
		return
	}
	entry := loadLastSampleEntry(lastSampleKey(sample.Model, sample.Group))
	sampleTs := time.Now().UnixMilli()
	entry.mu.Lock()
	if sampleTs >= entry.sample.ts {
		entry.sample = lastSample{ts: sampleTs, ttftMs: sample.TtftMs, hasTtft: true}
	}
	entry.mu.Unlock()
}

// latestTtftSample 返回最新的首字延迟测量值，ts 为 Unix 秒，方便接口带回测量
// 时间。groups 为 nil 表示不按分组过滤。
func latestTtftSample(modelName string, groups []string) (ttftMs int64, ts int64, ok bool) {
	var best lastSample
	consider := func(entry *lastSampleEntry) {
		entry.mu.Lock()
		candidate := entry.sample
		entry.mu.Unlock()
		if !candidate.hasTtft || candidate.ts <= best.ts {
			return
		}
		best = candidate
	}

	if groups != nil {
		for _, group := range groups {
			if actual, found := lastSamples.Load(lastSampleKey(modelName, group)); found {
				consider(actual.(*lastSampleEntry))
			}
		}
	} else {
		prefix := modelName + lastSampleKeySeparator
		lastSamples.Range(func(key, value any) bool {
			name, isString := key.(string)
			if !isString || !strings.HasPrefix(name, prefix) {
				return true
			}
			consider(value.(*lastSampleEntry))
			return true
		})
	}

	if !best.hasTtft {
		return 0, 0, false
	}
	return best.ttftMs, best.ts / 1000, true
}

// pruneLastSamples 丢掉过期条目，避免长期运行后按模型无限堆积。摘要查询只关心
// 窗口内的模型，超过保留期的样本不会再被用到。
func pruneLastSamples(maxAge time.Duration) {
	if maxAge <= 0 {
		return
	}
	cutoff := time.Now().Add(-maxAge).UnixMilli()
	lastSamples.Range(func(key, value any) bool {
		entry := value.(*lastSampleEntry)
		entry.mu.Lock()
		stale := entry.sample.ts < cutoff
		entry.mu.Unlock()
		if stale {
			lastSamples.Delete(key)
		}
		return true
	})
}

func resetLastSamples() {
	lastSamples.Clear()
}

// latestModelTtft 是模型摘要用的“最近一次首字延迟”：优先取本进程内最新的样本；
// 进程刚重启还没有新样本时，退回窗口内最近一个测到首字的小时均值，它比 24 小时
// 加权平均更接近当前状态。
func latestModelTtft(modelName string, groups []string, buckets map[int64]counters) (int64, int64) {
	if ttftMs, ts, ok := latestTtftSample(modelName, groups); ok {
		return ttftMs, ts
	}
	var latestTs int64
	for bucketTs, value := range buckets {
		if value.ttftCount > 0 && bucketTs > latestTs {
			latestTs = bucketTs
		}
	}
	if latestTs == 0 {
		return 0, 0
	}
	return avg(buckets[latestTs].ttftSumMs, buckets[latestTs].ttftCount), latestTs
}
