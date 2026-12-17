## 接入要点

Claude 原生协议使用 `POST /v1/messages`。使用 Anthropic SDK 或其他支持 Claude 原生协议的客户端时，Base URL 填 `{{origin}}`；如果客户端要求填到 `/v1`，请确认它不会再重复拼接 `/v1/messages`。

请求头使用 `x-api-key` 和 `anthropic-version: 2023-06-01`。模型 ID 从模型广场或可用模型列表复制，不要直接使用上游官网的账号或密钥。

## cURL 示例

```bash
curl "{{origin}}/v1/messages" \
  -H "x-api-key: $YNAI_API_KEY" \
  -H "anthropic-version: 2023-06-01" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<模型 ID>",
    "max_tokens": 1024,
    "messages": [
      {"role": "user", "content": "你好，请用一句话介绍自己"}
    ]
  }'
```

需要流式输出时，在请求体中加上 `"stream": true`，按 Anthropic Messages 的 SSE 事件格式读取。

## Python：anthropic SDK

```python
import anthropic

client = anthropic.Anthropic(
    api_key="YOUR_API_KEY",
    base_url="{{origin}}",
)

message = client.messages.create(
    model="<模型 ID>",
    max_tokens=1024,
    messages=[{"role": "user", "content": "你好"}],
)

print(message.content)
```

## 关于 usage 里的 input_tokens

Anthropic 原始 usage 的 `input_tokens` 只包含**未命中缓存**的输入 Token；缓存读取和缓存写入分别计在 `cache_read_input_tokens`、`cache_creation_input_tokens` 等字段中。控制台日志里的“输入 Token”为了和缓存命中率、总输入口径一致，会展示三者之和。两者并不矛盾；上游响应和计费口径不变。详见“用量与日志”。

## 排查

- **401**：检查是否用 `x-api-key` 传入了本站密钥，以及密钥是否已禁用或过期。
- **404**：检查 Base URL 是否多拼或少拼了 `/v1`。
- **找不到模型 / 无权限**：确认模型 ID 拼写，并检查密钥绑定分组是否包含该模型。
