# M0 技术验证（spike）

对应需求文档 **12.7** 与里程碑 **M0**。产物（demo + 记录）入本目录，结论逐项回填到本文件。

| # | 验证项 | 状态 | 结论落点 |
|---|---|---|---|
| ① | modernc FTS5 中文检索 | 未开始 | [s01-fts5](s01-fts5/) |
| ② | excelize 读真实账单 | 未开始 | [s02-bill-parse](s02-bill-parse/) |
| ③ | embed + 局域网 + iPhone 拍照 | ✅ **通过** | [s03-embed-lan](s03-embed-lan/) |
| ④ | 银行 PDF 流水 | 未开始 | [s04-bank-pdf](s04-bank-pdf/) |

## 约定

- 每个 spike 一个子目录，含可运行的最小 demo 与 `result.md`。
- 二进制产物不入库（见 `.gitignore`），只提交源码与记录。
- 结论必须写成**可判定的「可行 / 不可行」**，并给出对里程碑归属的建议。
- 体验类验证（如 iPhone 拍照上传）**必须所有者实测**，agent 自测不计入通过。
