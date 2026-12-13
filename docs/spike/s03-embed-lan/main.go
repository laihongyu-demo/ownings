// Command s03-embed-lan 是 M0 spike ③ 的最小验证程序。
//
// 目的：验证「单 .exe 双击即可运行 + 局域网内 iOS Safari 访问并完成一次拍照上传」。
// 刻意只依赖标准库，用来把 embed、监听 0.0.0.0、multipart 上传三件事单独隔出来验证，
// 不掺入业务代码。
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

//go:embed index.html
var indexHTML []byte

func main() {
	addr := flag.String("addr", ":8080", "监听地址，默认全接口 8080")
	outDir := flag.String("out", filepath.Join("data", "spike-uploads"), "上传文件的保存目录")
	flag.Parse()

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatalf("创建上传目录失败: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		handleUpload(w, r, *outDir)
	})

	printURLs(*addr)
	log.Printf("上传文件保存到: %s", *outDir)
	log.Printf("监听 %s … 按 Ctrl+C 退出", *addr)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(indexHTML); err != nil {
		log.Printf("写页面失败: %v", err)
	}
}

// uploadResult 是上传接口的响应体，字段刻意包含足够信息供人工核对。
type uploadResult struct {
	OK       bool   `json:"ok"`
	FileName string `json:"file_name"`
	Bytes    int64  `json:"bytes"`
	MIME     string `json:"mime"`
	Error    string `json:"error,omitempty"`
}

func handleUpload(w http.ResponseWriter, r *http.Request, outDir string) {
	if r.Method != http.MethodPost {
		http.Error(w, "只接受 POST", http.StatusMethodNotAllowed)
		return
	}
	// 20MB 是需求文档给附件定的默认上限，这里同口径。
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, uploadResult{Error: "解析表单失败: " + err.Error()})
		return
	}

	file, header, err := r.FormFile("photo")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, uploadResult{Error: "没有收到 photo 字段: " + err.Error()})
		return
	}
	defer func() { _ = file.Close() }()

	ext := filepath.Ext(header.Filename)
	if ext == "" {
		ext = ".jpg"
	}
	name := time.Now().Format("20060102-150405") + ext
	dst := filepath.Join(outDir, name)
	f, err := os.Create(dst)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, uploadResult{Error: "创建文件失败: " + err.Error()})
		return
	}
	defer func() { _ = f.Close() }()

	n, err := io.Copy(f, file)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, uploadResult{Error: "写入失败: " + err.Error()})
		return
	}

	// 服务端只信任自己的读取结果，不信客户端声明的 MIME。
	mime := "未知"
	if fh, err := os.Open(dst); err == nil {
		buf := make([]byte, 512)
		if k, _ := fh.Read(buf); k > 0 {
			mime = http.DetectContentType(buf[:k])
		}
		_ = fh.Close()
	}

	log.Printf("收到上传: %s (%d 字节, %s)", name, n, mime)
	writeJSON(w, http.StatusOK, uploadResult{OK: true, FileName: name, Bytes: n, MIME: mime})
}

func writeJSON(w http.ResponseWriter, code int, v uploadResult) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("写响应失败: %v", err)
	}
}

// printURLs 在启动时把所有可访问地址打印出来，避免用户自己去查 IP。
func printURLs(addr string) {
	port := "8080"
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		port = p
	}
	fmt.Printf("\n  本机访问:   http://127.0.0.1:%s\n", port)

	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			fmt.Printf("  局域网访问: http://%s:%s   （手机需连同一 WiFi）\n", ipnet.IP.String(), port)
		}
	}
	fmt.Println()
}
