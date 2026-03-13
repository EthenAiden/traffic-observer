package api

import (
	"encoding/json"
	"net/http"
	"traffic-observer/internal/capture"
	"traffic-observer/internal/model"
	"traffic-observer/internal/replay"
	"traffic-observer/internal/storage"
)

// Handler 提供REST API用于流量查询、回放控制和系统管理
type Handler struct {
	store   *storage.FileStorage
	capture *capture.ReverseProxyCapture
	engine  *replay.Engine
	mux     *http.ServeMux
}

// NewHandler 创建API处理器并注册路由
func NewHandler(store *storage.FileStorage, cap *capture.ReverseProxyCapture, engine *replay.Engine) *Handler {
	h := &Handler{
		store:   store,
		capture: cap,
		engine:  engine,
		mux:     http.NewServeMux(),
	}
	h.mux.HandleFunc("/api/records", h.handleRecords)
	h.mux.HandleFunc("/api/records/", h.handleRecordByID)
	h.mux.HandleFunc("/api/replay", h.handleReplay)
	h.mux.HandleFunc("/api/replay/", h.handleReplayByID)
	h.mux.HandleFunc("/api/capture/toggle", h.handleCaptureToggle)
	h.mux.HandleFunc("/api/stats", h.handleStats)
	return h
}

// ServeHTTP 实现http.Handler接口
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,DELETE,OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	h.mux.ServeHTTP(w, r)
}

// handleRecords 查询流量记录列表 GET /api/records?method=GET&path=/api
func (h *Handler) handleRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "仅支持GET", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	filter := model.QueryFilter{
		Method:   q.Get("method"),
		PathLike: q.Get("path"),
	}
	records, total := h.store.Query(filter)
	writeJSON(w, map[string]interface{}{"total": total, "records": records})
}

// handleRecordByID 获取/删除单条记录 GET|DELETE /api/records/{id}
func (h *Handler) handleRecordByID(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Path[len("/api/records/"):]
	if id == "" {
		http.Error(w, "缺少记录ID", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		rec, err := h.store.Get(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, rec)
	case http.MethodDelete:
		if err := h.store.Delete(id); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]string{"status": "deleted"})
	default:
		http.Error(w, "仅支持GET/DELETE", http.StatusMethodNotAllowed)
	}
}

// handleReplay 创建并启动回放任务 POST /api/replay
func (h *Handler) handleReplay(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			TargetURL   string   `json:"target_url"`
			RecordIDs   []string `json:"record_ids"`
			SpeedFactor float64  `json:"speed_factor"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "请求体解析失败", http.StatusBadRequest)
			return
		}
		task, err := h.engine.CreateTask(req.TargetURL, req.RecordIDs, req.SpeedFactor)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := h.engine.RunTask(task.ID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, task)
	case http.MethodGet:
		writeJSON(w, h.engine.ListTasks())
	default:
		http.Error(w, "仅支持GET/POST", http.StatusMethodNotAllowed)
	}
}

// handleReplayByID 查询回放任务详情 GET /api/replay/{id}
func (h *Handler) handleReplayByID(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Path[len("/api/replay/"):]
	task, err := h.engine.GetTask(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, task)
}

// handleCaptureToggle 开关流量捕获 POST /api/capture/toggle
func (h *Handler) handleCaptureToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "仅支持POST", http.StatusMethodNotAllowed)
		return
	}
	current := h.capture.IsEnabled()
	h.capture.SetEnabled(!current)
	writeJSON(w, map[string]bool{"capture_enabled": !current})
}

// handleStats 返回系统统计信息 GET /api/stats
func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, h.store.Stats())
}

// writeJSON 将数据序列化为JSON并写入响应
func writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(data)
}

