## 基础地址

所有接口都以当前站点地址为根，例如 `{{origin}}`。不同 SDK 对 Base URL 的拼接方式不同：

| 客户端 / 协议 | Base URL 填法 |
| --- | --- |
| cURL、HTTP 客户端 | 在下面各协议路径前加 `{{origin}}` |
| OpenAI SDK | `{{origin}}/v1` |
| Anthropic SDK | `{{origin}}`（SDK 会自动拼接 `/v1/messages`） |
| Gemini 原生接口 | 以 `{{origin}}/v1beta` 开头 |

填错 `/v1` 是接入时最常见的问题之一，可能表现为 404 或路径重复。

## 鉴权方式

每个请求都必须携带 API 密钥。不同协议使用不同的请求头：

| 协议 | 推荐请求头 |
| --- | --- |
| OpenAI 兼容 | `Authorization: Bearer <API_KEY>` |
| Claude 兼容 | `x-api-key: <API_KEY>`，并带上 `anthropic-version: 2023-06-01` |
| Gemini 原生 | `x-goog-api-key: <API_KEY>` |

同一把密钥可用于站点开放的各协议入口。密钥的分组决定可用模型；额度、过期时间、IP 限制等在控制台管理。

## 密钥管理建议

- 按应用或设备分别创建密钥，方便单独吊销和统计用量。
- 不要把密钥写进公开仓库、截图或日志；在脚本中使用环境变量传入。
- 聚合密钥的分组顺序会影响实际命中的分组和计费，修改前请确认。
- 怀疑密钥泄漏时立即禁用或删除，并创建新密钥替换。
