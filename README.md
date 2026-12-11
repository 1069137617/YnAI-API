<div align="center">

<img src="https://ai.hyperai.icu/ynai-logo.svg" width="96" alt="YnAI" />

# YnAI API

**自建 AI API 中转网关 · 基于 New API 的二次开发版**

[线上站点](https://ai.hyperai.icu) · [上游项目](https://github.com/QuantumNous/new-api) · [AGPL-3.0](./LICENSE)

</div>

## 这是什么

YnAI 是一个自建的 AI API 网关：把多个上游模型服务聚合成统一的 OpenAI 兼容接口，负责鉴权、分组计费、渠道路由、用量日志与风控。它面向自用与小型中转站场景，长期跑在生产环境 `https://ai.hyperai.icu`。

本仓库就是该站点**正在运行的源码**（对应 AGPL-3.0 §13 的 Corresponding Source），不是演示仓库。

## 相对上游的改动

本仓库在上游基础上做了大量生产化改造，主要集中在以下方向（逐条细节见提交历史）：

- **WAF**：内置引擎（内置规则 + 自定义规则）、CC 速率与并发限制、自动封禁、拦截记录与拦截正文落盘、规则判定顺序与中文展示。
- **请求链路**：渠道亲和与同渠道重试、上游请求 gzip 自动协商、客户端断开后继续读上游并按上游 usage 计费。
- **计费与统计**：聚合密钥（一条密钥绑定多个分组）、缓存命中率统计与批量接口、模型资料「推荐」标记。
- **人机校验**：基于 SHA-256 前导零 PoW 挑战，保护注册、登录、找回密码与验证码发送。
- **前端**：首页按自有视觉重写、首屏品牌由服务端注入（避免默认 logo/站点名闪现）、日志面板展示层精简、静态资源缓存头。
- **运维**：MySQL 参数与 binlog 策略、渠道余额自动探测、实例心跳 WebSocket 推送。

## 反馈与上游同步

- **反馈渠道**：功能建议、缺陷报告请提到本仓库的 issue，或通过站点内的联系方式反馈。本仓库是二次开发版，上游社区不负责本站点的定制功能。
- **上游同步**：本项目按需、定期地合并上游（New API）的部分更新，不逐版跟进。合并以本站点稳定运行为优先；与本站点定制逻辑冲突时，保留本站点已验证的行为，并在提交说明里记录取舍理由。

## 快速开始

前置：Go 1.26、Bun（前端构建）；也可只用 Docker。

```bash
# 1) 构建前端（产物会被 go:embed 打进二进制）
cd web && bun install --frozen-lockfile && bun run build && cd ..

# 2) 构建后端
go build -o new-api .
./new-api
```

Docker：

```bash
docker build -t ynai-api .
docker run -d --name ynai-api -p 3000:3000 \
  -e SQL_DSN='root:password@tcp(127.0.0.1:3306)/new-api' \
  -e SESSION_SECRET='请替换为随机串' \
  ynai-api
```

运行依赖：数据库 SQLite（默认）/ MySQL ≥ 5.7.8 / PostgreSQL ≥ 9.6 三选一，Redis 可选；常用环境变量 `SQL_DSN`、`REDIS_CONN_STRING`、`SESSION_SECRET`、`PORT`。首次启动后访问 `/setup` 初始化管理员。

## 许可与署名

- 本项目遵循 **GNU AGPL-3.0**（[LICENSE](./LICENSE)），是 [QuantumNous/new-api](https://github.com/QuantumNous/new-api) 的**修改版**。按 AGPL-3.0 §5(a)，在此声明本仓库包含修改，修改内容见上节与提交历史。
- 上游 [`NOTICE`](./NOTICE)（含 §7 附加署名条款）与 [`THIRD-PARTY-LICENSES.md`](./THIRD-PARTY-LICENSES.md) 原样保留；上游要求的前端署名 `Frontend design and development by New API contributors.` 在站点页脚保留。
- 上游完整产品介绍（功能列表、截图、渠道支持等）见[上游仓库](https://github.com/QuantumNous/new-api)，本仓库留档于 [`README.upstream.md`](./README.upstream.md)。
- New API、QuantumNous 的名称与标识归其所有者；本仓库保留署名，但不代表上游为本站点背书。
- 仓库内不含任何口令、证书、私钥或生产配置。

## 版本

`v1.3.6-yn`（2026-12-11）