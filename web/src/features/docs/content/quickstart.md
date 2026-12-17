## 第 1 步：创建 API 密钥

1. 登录控制台，打开“API 密钥”页面（`/keys`）。
2. 点击创建，选择密钥类型：
   - **普通密钥**：绑定一个分组。
   - **聚合密钥**：一把密钥绑定多个可用分组；同一模型在多个分组可用时，按你排列的分组顺序选择第一个。
3. 按需设置名称、过期时间、额度或 IP 限制，保存后复制密钥。
4. 把密钥放进环境变量，不要写进代码仓库或公开日志。

密钥所属的分组决定了能调用哪些模型，也决定按哪个分组的倍率计费。分组差异见“聚合密钥”和“模型与计费”。

## 第 2 步：选择模型

在模型广场（`/pricing`）或控制台的可用模型列表中复制要调用的模型 ID。模型 ID 区分大小写，并且你的密钥分组必须有权使用它。

## 第 3 步：发起第一次请求

站点当前地址就是 API 基础地址。下面使用 OpenAI 兼容的 Chat Completions 接口：

```bash
export YNAI_API_KEY="sk-..."
export YNAI_BASE_URL="{{origin}}"

curl "$YNAI_BASE_URL/v1/chat/completions" \
  -H "Authorization: Bearer $YNAI_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<模型 ID>",
    "messages": [
      {"role": "user", "content": "你好，请用一句话介绍自己"}
    ]
  }'
```

请求成功后，回答在响应的 `choices[0].message.content` 里。需要流式输出时，在请求体里加上 `"stream": true`，按 SSE 逐块读取响应。

## 第 4 步：确认用量

打开控制台的“使用日志”（`/usage-logs`），确认本次请求的模型、输入与输出 Token、耗时和费用。日志里的请求 ID 可用于定位问题。

> 第一次接入建议先用短输入、非流式请求验证连通性，确认模型 ID、分组和密钥都正确后，再接入业务或流式调用。
