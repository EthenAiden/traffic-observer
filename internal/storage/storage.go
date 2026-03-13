package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"traffic-observer/internal/model"
)

// FileStorage 基于JSON文件的流量记录存储实现
type FileStorage struct {
	dir     string
	mu      sync.RWMutex
	records map[string]*model.TrafficRecord
}

// NewFileStorage 创建文件存储实例，dataDir为数据目录路径
func NewFileStorage(dataDir string) (*FileStorage, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	fs := &FileStorage{
		dir:     dataDir,
		records: make(map[string]*model.TrafficRecord),
	}
	if err := fs.loadAll(); err != nil {
		return nil, err
	}
	return fs, nil
}

// Save 持久化保存一条流量记录到文件
func (fs *FileStorage) Save(record *model.TrafficRecord) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化记录失败: %w", err)
	}
	path := filepath.Join(fs.dir, record.ID+".json")
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("写入文件失败: %w", err)
	}
	fs.records[record.ID] = record
	return nil
}

// Get 根据ID获取单条流量记录
func (fs *FileStorage) Get(id string) (*model.TrafficRecord, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	r, ok := fs.records[id]
	if !ok {
		return nil, fmt.Errorf("记录不存在: %s", id)
	}
	return r, nil
}

// Query 根据过滤条件查询流量记录列表
func (fs *FileStorage) Query(filter model.QueryFilter) ([]*model.TrafficRecord, int) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	var results []*model.TrafficRecord
	for _, r := range fs.records {
		if filter.Method != "" && r.Request.Method != strings.ToUpper(filter.Method) {
			continue
		}
		if filter.PathLike != "" && !strings.Contains(r.Request.Path, filter.PathLike) {
			continue
		}
		if !filter.StartTime.IsZero() && r.Timestamp.Before(filter.StartTime) {
			continue
		}
		if !filter.EndTime.IsZero() && r.Timestamp.After(filter.EndTime) {
			continue
		}
		results = append(results, r)
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].Timestamp.After(results[j].Timestamp)
	})
	total := len(results)
	if filter.Offset > 0 && filter.Offset < len(results) {
		results = results[filter.Offset:]
	}
	if filter.Limit > 0 && filter.Limit < len(results) {
		results = results[:filter.Limit]
	}
	return results, total
}

// Delete 根据ID删除一条流量记录
func (fs *FileStorage) Delete(id string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	if _, ok := fs.records[id]; !ok {
		return fmt.Errorf("记录不存在: %s", id)
	}
	path := filepath.Join(fs.dir, id+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除文件失败: %w", err)
	}
	delete(fs.records, id)
	return nil
}

// loadAll 启动时从磁盘加载所有已有的流量记录
func (fs *FileStorage) loadAll() error {
	entries, err := os.ReadDir(fs.dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(fs.dir, e.Name()))
		if err != nil {
			continue
		}
		var r model.TrafficRecord
		if err := json.Unmarshal(data, &r); err != nil {
			continue
		}
		fs.records[r.ID] = &r
	}
	return nil
}

// Stats 返回存储统计信息
func (fs *FileStorage) Stats() map[string]interface{} {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	methods := make(map[string]int)
	var earliest, latest time.Time
	for _, r := range fs.records {
		methods[r.Request.Method]++
		if earliest.IsZero() || r.Timestamp.Before(earliest) {
			earliest = r.Timestamp
		}
		if latest.IsZero() || r.Timestamp.After(latest) {
			latest = r.Timestamp
		}
	}
	return map[string]interface{}{
		"total_records": len(fs.records),
		"methods":       methods,
		"earliest":      earliest,
		"latest":        latest,
	}
}

