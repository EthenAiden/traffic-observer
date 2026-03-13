package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"traffic-observer/api"
	"traffic-observer/internal/capture"
	"traffic-observer/internal/replay"
	"traffic-observer/internal/storage"
)

// main 程序入口，解析命令行参数并启动代理服务和管理API
func main() {
	proxyPort := flag.Int("proxy-port", 8080, "代理监听端口(流量捕获)")
	apiPort := flag.Int("api-port", 9090, "管理API监听端口")
	targetURL := flag.String("target", "http://localhost:3000", "被代理的目标服务地址")
	dataDir := flag.String("data", "./data/records", "流量记录存储目录")
	flag.Parse()

	// 初始化存储
	store, err := storage.NewFileStorage(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	log.Printf("存储目录: %s", *dataDir)

	// 初始化流量捕获代理
	cap, err := capture.NewReverseProxyCapture(*targetURL, store)
	if err != nil {
		log.Fatalf("初始化代理失败: %v", err)
	}

	// 初始化回放引擎
	engine := replay.NewEngine(store)

	// 初始化管理API
	handler := api.NewHandler(store, cap, engine)

	// 启动管理API服务
	go func() {
		addr := fmt.Sprintf(":%d", *apiPort)
		log.Printf("管理API启动: http://localhost%s", addr)
		log.Printf("  GET  /api/records       - 查询流量记录")
		log.Printf("  GET  /api/records/{id}  - 获取单条记录")
		log.Printf("  DELETE /api/records/{id} - 删除记录")
		log.Printf("  POST /api/replay        - 创建回放任务")
		log.Printf("  GET  /api/replay        - 查看回放任务列表")
		log.Printf("  GET  /api/replay/{id}   - 查看回放任务详情")
		log.Printf("  POST /api/capture/toggle - 开关流量捕获")
		log.Printf("  GET  /api/stats         - 系统统计")
		if err := http.ListenAndServe(addr, handler); err != nil {
			log.Fatalf("管理API启动失败: %v", err)
		}
	}()

	// 启动代理服务(主goroutine)
	proxyAddr := fmt.Sprintf(":%d", *proxyPort)
	log.Printf("流量代理启动: http://localhost%s -> %s", proxyAddr, *targetURL)
	log.Printf("所有经过代理的HTTP流量将被自动捕获记录")
	if err := http.ListenAndServe(proxyAddr, cap); err != nil {
		log.Fatalf("代理服务启动失败: %v", err)
	}
}

