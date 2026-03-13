package replay

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
	"traffic-observer/internal/model"
	"traffic-observer/internal/storage"

	"github.com/google/uuid"
)

// Engine 流量回放引擎，负责将已记录的流量重新发送到目标服务并对比结果
type Engine struct {
	store  *storage.FileStorage
	client *http.Client
	mu     sync.RWMutex
	tasks  map[string]*model.ReplayTask
}

// NewEngine 创建回放引擎实例
func NewEngine(store *storage.FileStorage) *Engine {
	return &Engine{
		store: store,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		tasks: make(map[string]*model.ReplayTask),
	}
}

// CreateTask 创建一个新的回放任务
func (e *Engine) CreateTask(targetURL string, recordIDs []string, speedFactor float64) (*model.ReplayTask, error) {
	if targetURL == "" {
		return nil, fmt.Errorf("目标URL不能为空")
	}
	if len(recordIDs) == 0 {
		return nil, fmt.Errorf("至少需要一条流量记录")
	}
	if speedFactor <= 0 {
		speedFactor = 1.0
	}

	task := &model.ReplayTask{
		ID:          uuid.New().String(),
		TargetURL:   targetURL,
		RecordIDs:   recordIDs,
		SpeedFactor: speedFactor,
		Status:      model.StatusPending,
		CreatedAt:   time.Now(),
	}

	e.mu.Lock()
	e.tasks[task.ID] = task
	e.mu.Unlock()

	return task, nil
}

// RunTask 异步执行回放任务
func (e *Engine) RunTask(taskID string) error {
	e.mu.Lock()
	task, ok := e.tasks[taskID]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("任务不存在: %s", taskID)
	}
	task.Status = model.StatusRunning
	e.mu.Unlock()

	go e.executeTask(task)
	return nil
}

// GetTask 获取回放任务详情
func (e *Engine) GetTask(taskID string) (*model.ReplayTask, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	task, ok := e.tasks[taskID]
	if !ok {
		return nil, fmt.Errorf("任务不存在: %s", taskID)
	}
	return task, nil
}

// ListTasks 列出所有回放任务
func (e *Engine) ListTasks() []*model.ReplayTask {
	e.mu.RLock()
	defer e.mu.RUnlock()
	list := make([]*model.ReplayTask, 0, len(e.tasks))
	for _, t := range e.tasks {
		list = append(list, t)
	}
	return list
}

// executeTask 执行回放任务的核心逻辑
func (e *Engine) executeTask(task *model.ReplayTask) {
	defer func() {
		e.mu.Lock()
		if task.Status == model.StatusRunning {
			task.Status = model.StatusDone
		}
		e.mu.Unlock()
	}()

	var prevTime time.Time
	for i, rid := range task.RecordIDs {
		record, err := e.store.Get(rid)
		if err != nil {
			task.Results = append(task.Results, model.ReplayResult{
				RecordID: rid,
				Error:    err.Error(),
			})
			continue
		}

		// 按原始时间间隔控制回放速率
		if i > 0 && !prevTime.IsZero() {
			gap := record.Timestamp.Sub(prevTime)
			adjusted := time.Duration(float64(gap) / task.SpeedFactor)
			if adjusted > 0 {
				time.Sleep(adjusted)
			}
		}
		prevTime = record.Timestamp

		result := e.replayOne(record, task.TargetURL)
		e.mu.Lock()
		task.Results = append(task.Results, result)
		e.mu.Unlock()
	}
	log.Printf("[replay] 任务 %s 完成, 共回放 %d 条记录", task.ID, len(task.Results))
}

// replayOne 回放单条流量记录并与原始响应对比
func (e *Engine) replayOne(record *model.TrafficRecord, targetURL string) model.ReplayResult {
	result := model.ReplayResult{
		RecordID:     record.ID,
		OriginalResp: record.Response,
	}

	fullURL := targetURL + record.Request.Path
	req, err := http.NewRequest(record.Request.Method, fullURL, bytes.NewReader(record.Request.Body))
	if err != nil {
		result.Error = fmt.Sprintf("构建请求失败: %v", err)
		return result
	}
	for k, v := range record.Request.Headers {
		req.Header.Set(k, v)
	}
	// 移除可能导致问题的Host头
	req.Header.Del("Host")

	start := time.Now()
	resp, err := e.client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		result.Error = fmt.Sprintf("请求失败: %v", err)
		return result
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	respHeaders := make(map[string]string)
	for k, v := range resp.Header {
		if len(v) > 0 {
			respHeaders[k] = v[0]
		}
	}

	result.ReplayedResp = model.ResponseSnapshot{
		StatusCode: resp.StatusCode,
		Headers:    respHeaders,
		Body:       body,
	}
	result.StatusMatch = record.Response.StatusCode == resp.StatusCode
	result.BodyMatch = bytes.Equal(record.Response.Body, body)
	result.HeadersMatch = compareHeaders(record.Response.Headers, respHeaders)
	result.LatencyDiff = elapsed - record.Latency

	return result
}

// compareHeaders 对比两组Header中的关键字段是否一致
func compareHeaders(original, replayed map[string]string) bool {
	keys := []string{"Content-Type", "Content-Length"}
	for _, k := range keys {
		if original[k] != replayed[k] {
			return false
		}
	}
	return true
}

