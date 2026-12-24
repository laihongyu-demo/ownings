# AGENTS.md

**ownings**（财物一体化量化管理系统）—— 面向个人的开源自托管「财物一体化量化管理系统」：把资金当账记、把物品当资产管、把消耗当折旧算，量化回答「我的生活成本是多少」，并用回本度实现无痛丢弃。

**需求基线**：[`docs/requirements.md`](docs/requirements.md)（V1.11 最终交接版，**唯一需求输入，agent 只读**）。本文件是工程约定，与需求冲突时以需求文档为准。

---

## 0. 会话启动顺序

1. 读本文件（工程约定与边界）。
2. 读 `docs/requirements.md` 的这些章节：**第二章（D1~D35 决策）→ 第七章（功能详述）→ 第八章（字段字典）→ 第九章（计算规则）→ 第十二章（协作规范）→ 15.4（交接指令）**。
3. 读 [`docs/branching.md`](docs/branching.md)（分支模型）。
4. 按当前任务包所在里程碑查阅对应详细设计稿 `docs/design/`，以及决策留痕 `docs/adr/`。

---

## 1. 项目速览

| 项 | 值 |
|---|---|
| 中文正式名 / 英文品牌名 | 财物一体化量化管理系统 / **ownings** |
| Go module | `github.com/laihongyu-demo/ownings` |
| 可执行文件 | `ownings.exe`（Win）/ `ownings`（Linux） |
| 交付形态 | **单二进制**：Go embed 内嵌前端产物 + SQLite + 本地 `data/` 目录 |
| 数据目录 | `data/`（相对路径，C1） |
| 许可 | MIT |
| 里程碑 | M0 技术验证 → M1 记账闭环 → M2 物品闭环 → M3 盘点与个性化 → M4 预算成本安全 → M5 增强 → M6+ 远期 |
| 完成定义 | **里程碑验收要点 = DoD**（需求文档第十四章） |

## 2. 技术栈（需求文档第十一章，定稿）

| 层 | 选型 |
|---|---|
| 后端语言 | **Go 1.27.5**（CI 与本机固定同一版本） |
| SQLite 驱动 | `modernc.org/sqlite`（纯 Go，免 CGO，内置 FTS5） |
| Web | `net/http` + `go-chi/chi` 轻路由；静态资源 embed |
| 前端 | Vue 3 + Vite + TailwindCSS；ECharts |
| 搜索 | SQLite FTS5 + 中文分词（simple 等，按需）；`pinyin-pro` 可选 |
| Excel / CSV | `xuri/excelize/v2` / `encoding/csv` 标准库 |
| 图片 | 纯 Go 缩略图（`imaging` / 标准库） |
| 定时任务 | `robfig/cron/v3` |
| TOTP / QR | `pquerna/otp` + `skip2/go-qrcode` |
| PDF（待验证） | M0 spike ④ 选型 + 许可证核查 |
| 容器 | 多阶段 scratch 镜像 |

**硬性约束**：`CGO_ENABLED=0`，Windows 与 Linux 同一套构建脚本交叉编译，**同一构建可上云（不是重构）**。

## 3. 目录结构（需求文档第十三章）

```
ownings/
├── AGENTS.md                 本文件
├── README.md  LICENSE  .gitignore  .gitattributes
├── go.mod  go.sum            Go module（仓库根）
├── docs/
│   ├── requirements.md       需求基线（只读）
│   ├── branching.md          分支模型
│   ├── adr/                  决策留痕（D 表专题定稿简录）
│   ├── design/               各里程碑详细设计（如 design/m1/）
│   ├── spike/                M0 技术验证产物（demo + 记录）
│   ├── samples/              脱敏账单样本（回放测试资产）
│   └── quickstart.md  docker.md  cloud.md  backup.md   四份文档
├── server/                   Go 后端
│   └── cmd/ownings/          主程序入口
├── web/                      Vue 3 前端（构建产物 embed 进二进制）
├── scripts/                  构建 / 迁移 / 备份脚本
├── data/                     运行时数据（gitignore）
├── Dockerfile
└── docker-compose.yml
```

约定：Go 代码一律放 `server/` 下，module 根在仓库根，因此 CI 命令可在仓库根直接执行。

> **真实账单样本绝不入库**：含姓名、手机号、地址、交易明文的原始导出文件只留在本地被 gitignore 的目录里；进 `docs/samples/` 的必须是**脱敏版**（去真实金额、姓名、账号），作为回放测试资产随版本回归。

## 4. 常用命令

```bash
# 开发运行
go run ./server/cmd/ownings

# 构建（Windows）
CGO_ENABLED=0 go build -o ownings.exe ./server/cmd/ownings

# 构建（Linux 交叉编译）
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o ownings ./server/cmd/ownings

# 前端构建（产物进 web/dist，由 Go embed 打包）
cd web && npm ci && npm run build

# 格式化 / 静态检查 / 测试
gofmt -l $(git ls-files '*.go')   # 必须零输出
go vet ./...
go test ./...

# 数据库迁移（M1 起提供，schema 变更必须带前进 + 回滚）
go run ./server/cmd/ownings migrate up
go run ./server/cmd/ownings migrate down
```

> `web/dist` 是**有意提交**的构建产物：`go:embed` 在编译期需要它存在，这样 `go build`
> 不依赖 Node 工具链，CI 四件套也不用先装 npm。改前端后必须重新 `npm run build`
> 并把 `web/dist` 一起提交，否则 exe 里跑的还是旧界面。

## 5. 代码风格

- **`gofmt` 强制**：提交前 `gofmt -l $(git ls-files '*.go')` 必须零输出。不要用 `gofmt -l .`——模块缓存在仓库内 `.devcache/`，`gofmt` 会递归进去把第三方源码列出来，产生假失败。
- **标准库优先**：能用标准库解决的不引入第三方；确实需要 → 走第 6 节白名单。
- **显式错误处理**：不 `panic`（启动期配置错误除外）、不吞 `err`；包装用 `fmt.Errorf("...: %w", err)`，保留错误链。
- **禁止过度抽象**：不为单一实现写接口，不做预留式分层，不为了"将来可能"提前铺框架。第二个实现者出现时再抽。
- **注释写"为什么"**：导出符号必须有文档注释；业务规则（如折旧公式、FEFO 扣批）注释里注明需求文档章节号，如 `// 见需求 9.4`。
- **前端**：Vue 3 组合式 API + `<script setup>`；Tailwind 原子类优先，不写大段自定义 CSS。

## 6. 依赖准入白名单

初始白名单 = 需求文档第十一章清单。**清单外依赖必须经项目所有者批准**（新增一条 → 记进本节 + `docs/adr/`）。

**后端**

| 依赖 | 用途 | 当前版本 |
|---|---|---|
| `modernc.org/sqlite` | SQLite + FTS5 | v1.64.0 |
| `github.com/go-chi/chi/v5` | HTTP 路由 | v5.5.0 |
| `github.com/xuri/excelize/v2` | XLSX 解析 | v2.11.1 |
| `github.com/robfig/cron/v3` | 定时任务 | v3.0.1 |
| `github.com/pquerna/otp` | TOTP 2FA | v1.5.0 |
| `github.com/skip2/go-qrcode` | 配对二维码 | v0.0.0-20200617195104-da1b6568686e |
| `github.com/disintegration/imaging` | 物品照片方向纠正、压缩与缩略图（M2-02 引入，ADR-0012） | v1.6.2（随 `golang.org/x/image` v0.44.0，纯 Go） |
| `golang.org/x/text` | GB18030 / GBK 解码（支付宝账单） | v0.43.0（ADR-0001） |
| `github.com/ledongthuc/pdf` | PDF 文本提取（银行流水） | v0.0.0-20261209143936（ADR-0001，BSD-3，纯 Go） |

**前端**：`vue`、`vue-router`、`vite`、`tailwindcss`、`echarts`、`zxing-wasm`；`pinyin-pro`（启用拼音搜索时追加）。

## 7. 分支模型

见 [`docs/branching.md`](docs/branching.md)。要点：`master` 随时可发布、`develop` 日常开发、`release/*` 从 develop 出并同时回灌 master+develop 后打 tag、`feature/*` 从 develop 出并及时删除。

合并门槛 = 第 8 节 CI 四件套。

## 8. CI 四件套（合并门槛，缺一不可）

```bash
gofmt -l $(git ls-files '*.go')  # 零输出
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build ./...
```

`gofmt` 只检查 git 跟踪的文件，不使用 `gofmt -l .`（原因见第 5 节）。

agent 提交前自跑并贴出 CI 输出；**未全绿不提交**（WIP 分支除外）。schema 变更必须附迁移脚本（前进 + 回滚），并在 PR/提交说明里写清。

## 9. 禁止事项（需求文档 12.6 + 15.4）

1. **不修改 D 表与需求基线**。发现需求矛盾或缺口 → **停止并报告**，由所有者裁决，不自行决定。
2. **不引入白名单外依赖**。
3. **不做任务包外的重构 / 格式化扩散**。
4. **不省略迁移回滚说明**。
5. **不提交 CI 未绿的变更**（WIP 分支除外）。
6. **不自行扩展任务包**；任务包粒度 ≤ 一个 7.x 小节。
7. **体验类验收（iPhone 打卡、拍照上传等）必须由所有者实测通过**才算完成，agent 自测不算数。

## 10. 决策留痕

- 需求基线：`docs/requirements.md`（只读）。
- D 表专题定稿、技术选型调整、白名单新增 → 各写一条 ADR 放 `docs/adr/`，格式：背景 / 决策 / 影响 / 日期。
- 各里程碑详细设计稿放 `docs/design/<里程碑>/`。

---

## 附录：本机开发环境备忘（机器相关，非仓库契约）

仅适用于项目所有者这台 Windows PC，换机或上云不适用。

| 项 | 值 |
|---|---|
| Go | `C:\Alkaid\Tool\go`（go1.27.5 windows/amd64），已加入用户 PATH |
| `GOPROXY` | `https://goproxy.cn,direct`（`proxy.golang.org` 在本机不可达） |
| `GOPATH` / `GOCACHE` | 指向仓库内 `.devcache/`（沙箱只允许写工作区）。Go 的包匹配 `./...` 会忽略 `.` 开头的目录，但 **`gofmt` 不会**，所以格式化检查必须按 git 跟踪文件来 |
| `GOTOOLCHAIN` | `local`（不自动下载新工具链） |
| 网络 | `go get` / `npm` 正常；`git push`、`curl` 在受限沙箱下 TLS 不通，推送需提权执行 |
| 本地测试样本 | 仓库根目录的账单样本目录，已在 `.gitignore` 中，用后可删 |
