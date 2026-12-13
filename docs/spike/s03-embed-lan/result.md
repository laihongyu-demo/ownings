# Spike ③ · embed + 局域网 + iPhone 拍照上传

**验收标准（12.7 ③）**：单 `.exe` 双击运行；记录体积；iPhone Safari 局域网访问并完成一次拍照上传。

## 实现

`main.go`（标准库，无第三方依赖）：

- `//go:embed index.html` —— 页面随二进制分发，不依赖外部文件
- `http.ListenAndServe(":8080")` —— 全接口监听，同机 `127.0.0.1` 与局域网地址都可访问
- `POST /upload` —— multipart 接收单张图片，落盘到 `data/spike-uploads/`
- 服务端用 `http.DetectContentType` 自查 MIME，不采信客户端声明
- 启动时自动枚举网卡并打印可访问地址，免去用户自己查 IP

## 构建

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o docs/spike/spike-embed.exe ./docs/spike/s03-embed-lan
```

## 结果

### 二进制体积

| 平台 | 体积 |
|---|---|
| Windows amd64（`-trimpath -ldflags "-s -w"`） | **6.6 MB** |
| Linux amd64（同上） | **6.4 MB** |

对照需求文档 10 章性能要求（无明确体积指标），此体积可作为后续基线：M1 引入 chi + excelize + sqlite 后预计增至 15~25 MB 量级，届时重新记录。

### 本机自测（agent 执行）

| 项 | 结果 |
|---|---|
| 启动并打印地址 | ✅ `http://127.0.0.1:8080` / `http://192.168.31.207:8080` |
| `GET /` 返回页面 | ✅ 200，`text/html; charset=utf-8`，3081 字节，含 `capture="environment"` |
| `POST /upload` 收图落盘 | ✅ 200，返回 `{"ok":true,"file_name":"20261213-133606.png","bytes":70,"mime":"image/png"}` |
| 落盘文件可读 | ✅ 70 字节，与服务端识别 MIME 一致 |
| 非 POST 请求 | ✅ 405 |

### iPhone Safari 实测（所有者执行）

| 项 | 结果 |
|---|---|
| 手机与 PC 同 WiFi，Safari 打开局域网地址 | ✅ 通过（修复防火墙后） |
| 点击拍照可唤起摄像头 | ✅ 通过 |
| 上传成功并返回文件名 | ✅ `20261213-140650.jpg`，2,045,535 字节 |
| 首次运行是否弹防火墙 / SmartScreen | 未出现拦截（无提示即运行） |

落盘照片经校验为真实相机输出：**JPEG 4032×3024（1200 万像素），2.0 MB，EXIF Orientation=6**（竖拍）。与 iPhone 主摄输出一致，不是占位图。

**结论：spike ③ 通过。** 单 exe 双击运行、局域网访问、iOS Safari 拍照上传三件事全部验证。

## 关键坑（必须写进 M1 部署文档）

首次测试手机无法访问，报「拒绝连接 / 无法访问」，排查结论：

1. 第一轮是**服务进程已退出**（DSH 沙箱会连带回收子进程），并非防火墙问题——「拒绝连接」是 TCP RST，与防火墙丢包造成的**超时**表现不同，可据此区分。
2. 第二轮是**防火墙入站规则只对「专用网络」生效**，而这台机器的 WiFi 被 Windows 归类为**公用网络**，规则形同虚设。改为对任意配置文件（`Profile Any` / `profile=any`）放行后立即连通。

因此 M1 的部署文档必须包含：

- 首次运行需放行入站端口，且**不能假定网络是专用网络**；给出 `Profile Any` 的放行方式。
- 说明「拒绝连接」与「超时」的区分方法，便于用户自查。

## 待记录的风险

- 未签名 exe 首次运行可能被 SmartScreen 拦截（本次未触发，但他人机器可能触发），M1 部署文档需要写应对说明。
- 双击启动时工作目录是 exe 所在目录，上传文件落在 `docs/spike/data/`；正式产品需要用 `os.Executable()` 定位数据目录，不能依赖 CWD。
