## 接入要点

站点提供 OpenAI 兼容入口，常见 OpenAI 客户端只需把 Base URL 改为 `{{origin}}/v1`、api key 改为本站 API 密钥。可用模型以模型广场和 AI 密钥的可用模型列表为准。

## 常用接口

| 接口 | 方法 | 说明 |
| --- | --- | --- |
| `/v1/models` | GET | 查询当前密钥可用的模型 |
| `/v1/chat/completions` | POST | 对话补全，支持流式输出 |
| `/v1/responses` | POST | Responses API |
| `/v1/embeddings` | POST | 文本向量 |
| `/v1/images/generations` | POST | 图像生成，取决于上游渠道支持 |
| `/v1/audio/transcriptions`、`/v1/audio/speech` | POST | 语音转写 / 语音合成，取决于上游渠道支持 |

图像、音频、重排等接口是否可用，取决于对应模型和上游渠道是否支持；并不是列出路径就代表所有模型都可用。

## cURL：对话与流式输出

```bash
curl "{{origin}}/v1/chat/completions" \
  -H "Authorization: Bearer $YNAI_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<模型 ID>",
    "messages": [{"role": "user", "content": "你好"}],
    "stream": true
  }'
```

非流式调用把 `stream` 改为 `false` 或删除该字段即可。流式响应以 SSE 返回，每行以 `data:` 开头，结束标记为 `data: [DONE]`。

## Python：openai SDK

```python
from openai import OpenAI

client = OpenAI(
    api_key="YOUR_API_KEY",
    base_url="{{origin}}/v1",
)

response = client.chat.completions.create(
    model="<模型 ID>",
    messages=[{"role": "user", "content": "你好"}],
    stream=True,
)

for chunk in response:
    if chunk.choices and chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="")
```

## 查询可用模型

```bash
curl "{{origin}}/v1/models" \
  -H "Authorization: Bearer $YNAI_API_KEY"
```

返回列表中的模型 ID 就是请求时可用的 `model` 值。如果客户端里找不到某个模型，先确认密钥分组是否包含该模型。
