# Ownings · 财物一体化量化管理系统

*money and things, quantified.*
**钱与物，一本账。**

面向个人的开源自托管「财物一体化量化管理系统」：把资金当账记、把物品当资产管、把消耗当折旧算，量化回答「我的生活成本是多少」，并用回本度实现无痛丢弃。

## 特色

- **资金实物一本账** —— 账单导入与物品档案打通，输出个人版资产负债表
- **行情曲线折旧 + 回本度** —— `V(t) = P × ρ^(t/T)`，`ρ = 0` 特判归零折旧；回本度 ≥ 100% 即「无痛丢弃」
- **批次效期 + FEFO 打卡** —— 「用尽 / 开封 / 补货」1 击完成，自动扣最早到期批次
- **账单导入 → 物品建议** —— 支付宝 / 微信 / 银行账单进收件箱，一键建档

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go)](https://go.dev/)

## 快速开始

1. 下载 `ownings.exe`
2. 双击运行
3. 浏览器打开 `http://127.0.0.1:8080`
4. 手机（iPhone Safari）扫配对二维码，局域网访问移动端

> 详细步骤见 [快速开始](docs/quickstart.md)。

## 截图

> 总览双列资产表 / 移动快捷打卡区 / 批次视图 —— M2 后补实拍。

## 文档

- [快速开始](docs/quickstart.md)
- [Docker 部署](docs/docker.md)
- [云端部署](docs/cloud.md)
- [备份与迁移](docs/backup.md)
- [需求基线](docs/requirements.md)

## 隐私

**无遥测、数据不出本地、全量导出随时可走。**

## License

[MIT](LICENSE)
