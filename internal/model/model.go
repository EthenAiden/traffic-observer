package model

import (
	"time"
)

// TrafficRecord 表示一条完整的HTTP流量记录，包含请求和响应信息
type TrafficRecord struct {
	ID        string            `json:"id"`         // 唯一标识
	Timestamp time.Time         `json:"timestamp"`  // 捕获时间
	Request   RequestSnapshot   `json:"request"`    // 请求快照
	Response  ResponseSnapshot  `json:"response"`   // 响应快照
	Latency   time.Duration     `json:"latency"`    // 响应耗时
	Tags      map[string]string `json:"tags"`       // 自定义标签
}

// RequestSnapshot 保存HTTP请求的完整快照
type RequestSnapshot struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    []byte            `json:"body"`
}

// ResponseSnapshot 保存HTTP响应的完整快照
type ResponseSnapshot struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       []byte            `json:"body"`
}

// ReplayTask 表示一个流量回放任务
type ReplayTask struct {
	ID          string         `json:"id"`           // 任务ID
	TargetURL   string         `json:"target_url"`   // 回放目标地址
	RecordIDs   []string       `json:"record_ids"`   // 要回放的流量记录ID列表
	SpeedFactor float64        `json:"speed_factor"` // 回放速率倍数(1.0=原速)
	Status      ReplayStatus   `json:"status"`       // 任务状态
	Results     []ReplayResult `json:"results"`      // 回放结果
	CreatedAt   time.Time      `json:"created_at"`
}

// ReplayStatus 回放任务状态
type ReplayStatus string

const (
	StatusPending  ReplayStatus = "pending"
	StatusRunning  ReplayStatus = "running"
	StatusDone     ReplayStatus = "done"
	StatusFailed   ReplayStatus = "failed"
)

// ReplayResult 单条流量回放的结果及与原始响应的对比
type ReplayResult struct {
	RecordID       string           `json:"record_id"`
	OriginalResp   ResponseSnapshot `json:"original_resp"`
	ReplayedResp   ResponseSnapshot `json:"replayed_resp"`
	StatusMatch    bool             `json:"status_match"`    // 状态码是否一致
	HeadersMatch   bool             `json:"headers_match"`   // 关键Header是否一致
	BodyMatch      bool             `json:"body_match"`      // Body是否一致
	LatencyDiff    time.Duration    `json:"latency_diff"`    // 延迟差异
	Error          string           `json:"error,omitempty"` // 回放错误信息
}

// QueryFilter 流量查询过滤条件
type QueryFilter struct {
	Method    string    `json:"method,omitempty"`
	PathLike  string    `json:"path_like,omitempty"`
	StartTime time.Time `json:"start_time,omitempty"`
	EndTime   time.Time `json:"end_time,omitempty"`
	Limit     int       `json:"limit,omitempty"`
	Offset    int       `json:"offset,omitempty"`
}

