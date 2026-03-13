package capture

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
	"traffic-observer/internal/model"
	"traffic-observer/internal/storage"

	"github.com/google/uuid"
)

// ReverseProxyCapture 基于反向代理的流量捕获器
// 将请求转发到目标服务，同时记录请求和响应
type ReverseProxyCapture struct {
	target  *url.URL
	proxy   *httputil.ReverseProxy
	store   *storage.FileStorage
	enabled bool
}

// NewReverseProxyCapture 创建反向代理捕获器，targetURL为被代理的目标服务地址
func NewReverseProxyCapture(targetURL string, store *storage.FileStorage) (*ReverseProxyCapture, error) {
	target, err := url.Parse(targetURL)
	if err != nil {
		return nil, fmt.Errorf("解析目标URL失败: %w", err)
	}

	rpc := &ReverseProxyCapture{
		target:  target,
		store:   store,
		enabled: true,
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = rpc.captureResponse
	rpc.proxy = proxy

	return rpc, nil
}

// SetEnabled 开启或关闭流量捕获
func (rpc *ReverseProxyCapture) SetEnabled(enabled bool) {
	rpc.enabled = enabled
}

// IsEnabled 返回当前捕获状态
func (rpc *ReverseProxyCapture) IsEnabled() bool {
	return rpc.enabled
}

// ServeHTTP 实现http.Handler接口，拦截并记录流量
func (rpc *ReverseProxyCapture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !rpc.enabled {
		rpc.proxy.ServeHTTP(w, r)
		return
	}

	// 读取请求Body
	var reqBody []byte
	if r.Body != nil {
		reqBody, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewBuffer(reqBody))
	}

	// 构建请求快照
	reqHeaders := make(map[string]string)
	for k, v := range r.Header {
		if len(v) > 0 {
			reqHeaders[k] = v[0]
		}
	}

	record := &model.TrafficRecord{
		ID:        uuid.New().String(),
		Timestamp: time.Now(),
		Request: model.RequestSnapshot{
			Method:  r.Method,
			URL:     r.URL.String(),
			Path:    r.URL.Path,
			Headers: reqHeaders,
			Body:    reqBody,
		},
		Tags: make(map[string]string),
	}

	// 使用自定义ResponseWriter捕获响应
	crw := &captureResponseWriter{ResponseWriter: w, body: &bytes.Buffer{}}
	start := time.Now()

	rpc.proxy.ServeHTTP(crw, r)

	record.Latency = time.Since(start)
	record.Response = model.ResponseSnapshot{
		StatusCode: crw.statusCode,
		Headers:    crw.headers,
		Body:       crw.body.Bytes(),
	}

	// 异步保存，不阻塞请求
	go func() {
		if err := rpc.store.Save(record); err != nil {
			log.Printf("[capture] 保存流量记录失败: %v", err)
		}
	}()
}

// captureResponse 用于httputil.ReverseProxy的ModifyResponse回调（备用）
func (rpc *ReverseProxyCapture) captureResponse(resp *http.Response) error {
	return nil
}

// captureResponseWriter 包装http.ResponseWriter以捕获响应数据
type captureResponseWriter struct {
	http.ResponseWriter
	statusCode int
	headers    map[string]string
	body       *bytes.Buffer
}

// WriteHeader 捕获状态码
func (crw *captureResponseWriter) WriteHeader(code int) {
	crw.statusCode = code
	crw.headers = make(map[string]string)
	for k, v := range crw.ResponseWriter.Header() {
		if len(v) > 0 {
			crw.headers[k] = v[0]
		}
	}
	crw.ResponseWriter.WriteHeader(code)
}

// Write 同时写入响应和缓冲区
func (crw *captureResponseWriter) Write(b []byte) (int, error) {
	if crw.statusCode == 0 {
		crw.WriteHeader(http.StatusOK)
	}
	crw.body.Write(b)
	return crw.ResponseWriter.Write(b)
}

