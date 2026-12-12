# Git 分支模型

> 项目所有者定稿（2026-12-12）。工程约定见 [AGENTS.md](../AGENTS.md)。

| 分支 | 定位 | 生命周期 |
|---|---|---|
| `master` | **可发布的稳定版本**。任何时刻的代码都应可上线。 | 长期存在；只接受来自 `release`（及必要 hotfix）的合并 |
| `develop` | **日常开发主线**，存放最新开发版本。 | 长期存在 |
| `release` | 版本发布前的测试与 bug 修复。**从 `develop` 创建**。 | 临时；测试完成后**同时合并回 `master` 与 `develop`**，打 tag 记录版本号后删除 |
| `feature` | 开发特定功能。**从 `develop` 创建**。 | 临时；功能完成后合并回 `develop`，**及时删除（本地与远程）** |

## 流转

```
feature/* ──合并──> develop ──创建──> release/x.y.z ──合并──> master
                                        └──────合并──────> develop
```

## 规则

1. **禁止直接向 `master` 推送**；`master` 只接受 `release`（或紧急 hotfix）的合并。
2. `feature` 分支命名：`feature/<里程碑或特性短名>`，例如 `feature/m1-import`。
3. `release` 分支命名：`release/<语义化版本>`，例如 `release/v0.1.0`。
4. 合并进 `master` 时必须打 tag（语义化版本，如 `v0.1.0`），并附**数据库迁移说明**（需求文档第十三章）。
5. 合并门槛：**CI 四件套全绿** —— `gofmt -l`（零输出）→ `go vet ./...` → `go test ./...` → Win/Linux 双 `go build`。
6. `feature` 与 `release` 分支合并完成后立即删除，本地与远程同步清理。

## 常用命令

```bash
# 开功能分支
git switch -c feature/m1-import develop

# 完成功能，合并回 develop
git switch develop
git merge --no-ff feature/m1-import
git push origin develop
git branch -d feature/m1-import
git push origin --delete feature/m1-import

# 开发布分支
git switch -c release/v0.1.0 develop

# 发布：合并到 master 与 develop，打 tag
git switch master
git merge --no-ff release/v0.1.0
git tag -a v0.1.0 -m "v0.1.0"
git switch develop
git merge --no-ff release/v0.1.0
git branch -d release/v0.1.0
git push origin master develop --tags
git push origin --delete release/v0.1.0
```
