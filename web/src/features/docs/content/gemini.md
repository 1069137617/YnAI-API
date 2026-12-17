## 接入要点

Gemini 原生接口位于 `/v1beta/models/{模型 ID}:{action}`。请求头使用 `x-goog-api-key` 传入本站 API 密钥。模型 ID 从模型广场或可用模型列表获取，不要带多余的路径前缀。

## cURL：生成内容

```bash
curl "{{origin}}/v1beta/models/<模型 ID>:generateContent" \
  -H "x-goog-api-key: $YNAI_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "contents": [
      {
        "parts": [
          {"text": "你好，请用一句话介绍自己"}
        ]
      }
    ]
  }'
```

回答文本在响应的 `candidates[].content.parts[].text` 中。请求体与响应体遵循 Gemini 原生 `generateContent` 协议，示例只使用最基础的文本输入；工具调用、多模态等能力取决于模型与上游渠道支持。

## 流式输出

按 Gemini 原生协议，生成内容接口有对应的 `:streamGenerateContent` 动作。不同客户端对 SSE 的处理不同，建议先用非流式请求确认模型和密钥可用，再按客户端要求开启流式。

## 排查

- **404 / 找不到模型**：确认路径是 `/v1beta/models/<模型 ID>:generateContent`，且模型 ID 与模型广场一致。
- **401 / 403**：确认使用的是 `x-goog-api-key` 请求头，密钥状态正常，并检查密钥分组是否包含该模型。
- 若使用 OpenAI 兼容客户端，请改走 `/v1/chat/completions` 等 OpenAI 兼容入口，不要把 OpenAI 的路径与 Gemini 的原生路径混用。
