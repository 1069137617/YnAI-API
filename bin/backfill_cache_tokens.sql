-- 回填 logs 表的缓存命中 token 列（新版本上线后执行一次）
--
-- 新版本在写入消费日志时直接落库 logs.cache_read_tokens / logs.cache_input_tokens，
-- 但历史行这两列是 0。模型广场的缓存命中率卡片读的就是这两列，
-- 这里用日志里已有的 other JSON 把历史补上。
--
-- 口径与结算阶段一致：
--   命中 = other.cache_tokens
--   总输入 = prompt_tokens + (Claude 语义 ? cache_tokens + cache_creation_tokens : 0)
-- Claude 语义下 prompt_tokens 不含缓存部分，所以要加回来；
-- OpenAI 语义下 prompt_tokens 本身已经包含缓存命中。
--
-- 只在 MySQL 的日志库上执行（ClickHouse 版本的日志不需要回填，历史同样为空，
-- 但那条链路用的是自己的 DDL 与聚合方式）。
-- 脚本可重复执行。

UPDATE logs
SET cache_read_tokens = COALESCE(CAST(JSON_EXTRACT(other, '$.cache_tokens') AS SIGNED), 0),
    cache_input_tokens = prompt_tokens + CASE
        WHEN JSON_UNQUOTE(JSON_EXTRACT(other, '$.claude')) = 'true'
            THEN COALESCE(CAST(JSON_EXTRACT(other, '$.cache_tokens') AS SIGNED), 0)
               + COALESCE(CAST(JSON_EXTRACT(other, '$.cache_creation_tokens') AS SIGNED), 0)
        ELSE 0
    END
WHERE type = 2
  AND JSON_VALID(other)
  AND cache_read_tokens = 0
  AND cache_input_tokens = 0;
