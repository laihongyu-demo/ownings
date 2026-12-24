# ADR-0012：引入 `imaging` 处理物品照片（M2-02）

- **日期**：2026-12-24
- **状态**：已采纳（M2-02 任务包经所有者确认）
- **相关**：需求 7.5.2 / 7.5.3 / 7.20、D5、D35；AGENTS.md §6 依赖白名单（`imaging` 原标注「待引入（M2）」）；`docs/design/m2/02-位置管理.md` 之后的设计稿 `docs/design/m2/03-物品档案与照片.md`

## 背景

M2-02 需要接收用户上传的物品照片，并满足需求「图片上传自动压缩+缩略图」「上传前压缩+缩略图」「单文件默认 ≤20MB」，同时保持 `CGO_ENABLED=0`、同一构建跨 Windows/Linux 与上云。前端只负责选择文件；服务端必须校验图片内容、纠正手机拍摄方向并生成统一尺寸的主图与缩略图，不能依赖外部服务或系统图形库。

`AGENTS.md` §6 的初始白名单已经把 `github.com/disintegration/imaging` 列为「物品照片 / 缩略图（待引入 M2）」；本包是首次实际引入并登记版本。

## 决策

1. 使用白名单内的纯 Go 图片库 `github.com/disintegration/imaging v1.6.2` 做解码后的自动方向纠正（EXIF）、等比缩放与 JPEG 编码。
2. 同时引入其依赖链中的 `golang.org/x/image v0.44.0`：既为 `imaging` 提供 BMP/TIFF 解码所需的传递依赖，也用其 `webp` 解码器注册 WebP 支持。两者均为纯 Go，不改变 `CGO_ENABLED=0` 约束。
3. 处理范围：接受 JPEG / PNG / GIF / BMP / TIFF / WebP（以实际可解码为准，不信任扩展名）；透明像素合成到白底；输出统一 JPEG，不放大、不保留原始上传文件。
4. 参数：单张上限 20 MiB；主图最长边 ≤1920px、JPEG 质量 85；缩略图最长边 ≤320px、JPEG 质量 75；额外限制解码像素总数 ≤50MP。
5. 文件存放在 `--data` 数据目录下的 `uploads/items/<itemID>/<随机名>.jpg`，缩略图按 `.thumb.jpg` 命名派生；数据库仅保存相对数据目录的路径，不暴露物理路径。

## 影响

- `go.mod` / `go.sum` 新增直接依赖 `github.com/disintegration/imaging v1.6.2` 与 `golang.org/x/image v0.44.0`；不引入 CGO，交叉编译与上云形态不变。
- `AGENTS.md` §6 后端白名单中 `imaging` 的状态由「待引入（M2）」更新为当前版本 `v1.6.2`；`x/image` 为 `imaging` 依赖链上的 WebP 解码直接依赖，一并登记在 ADR。
- 照片处理包 `server/internal/photos` 负责字节校验、方向纠正、压缩、缩略图与文件增删；`httpapi` 通过其读取文件，业务数据层（`store`）仍只存照片元数据。
- 原图不保留，备份/导出面向压缩后的主图与缩略图；若将来需要保留原图，应另行评估存储与隐私影响。
- 删除照片记录后同步清理两份文件；迁移回滚或异常中断可能留下 `uploads/` 孤儿文件，后续 M2-15 孤儿清理统一处理。
