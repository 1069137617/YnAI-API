-- 用请求日志回填 perf_metrics 历史桶的逐请求 TPS 样本
--
-- 背景：tps_sum / tps_count 是后加的字段，升级前的桶里都是 0，
-- 广场和看板只能退回“总输出 token / 总生成时长”，那是吞吐量口径，
-- 和升级后逐请求平均的口径不一致，同一个 24 小时窗口里不同分组会
-- 出现两种算法。本脚本把历史桶按请求日志重算成逐请求平均。
--
-- 口径与运行时 RecordRelayResult 保持一致：
--   生成窗口 = 总耗时 - 首字耗时（frt），窗口短于 100ms 的样本丢弃。
--   毫秒字段 use_time_ms 优先，旧数据回退到秒级 use_time。
--   只统计成功的消费日志（type=2）且输出 token 大于 0 的请求。
--
-- 只更新 tps_count = 0 的桶，不新建行，也不改动请求数、延迟等字段。
-- 脚本可重复执行。
--
-- 注意：桶粒度按小时（perf_metrics_setting.bucket_time 默认 hour）。
-- 如果改过桶粒度（minute / 5min），需要把下面的 3600 改成对应秒数。

DROP TEMPORARY TABLE IF EXISTS tmp_tps_backfill;

CREATE TEMPORARY TABLE tmp_tps_backfill (
  model_name VARCHAR(128) NOT NULL,
  grp VARCHAR(64) NOT NULL,
  bucket_ts BIGINT NOT NULL,
  tps_sum DOUBLE NOT NULL,
  tps_count BIGINT NOT NULL,
  PRIMARY KEY (model_name, grp, bucket_ts)
) ENGINE = InnoDB;

INSERT INTO tmp_tps_backfill (model_name, grp, bucket_ts, tps_sum, tps_count)
SELECT
  model_name,
  grp,
  bucket_ts,
  SUM(tps),
  COUNT(*)
FROM (
  SELECT
    l.model_name,
    l.`group` AS grp,
    -- 与 Go 侧 bucketStart 一致：向上取整到桶边界
    l.created_at - (l.created_at % 3600) AS bucket_ts,
    l.completion_tokens * 1000.0 / l.gen_ms AS tps
  FROM (
    SELECT
      model_name,
      `group`,
      created_at,
      completion_tokens,
      -- 生成时长：总耗时减去首字等待，frt 缺失时按非流式处理
      CASE
        WHEN use_time_ms > 0 THEN use_time_ms
        ELSE use_time * 1000
      END - CASE
        WHEN JSON_VALID(other) THEN COALESCE(CAST(JSON_EXTRACT(other, '$.frt') AS DECIMAL(20, 3)), 0)
        ELSE 0
      END AS gen_ms
    FROM logs
    WHERE type = 2
      AND completion_tokens > 0
      AND (use_time_ms > 0 OR use_time > 0)
  ) l
  WHERE l.gen_ms >= 100
) s
GROUP BY model_name, grp, bucket_ts;

UPDATE perf_metrics p
JOIN tmp_tps_backfill b
  ON p.model_name = b.model_name
 AND p.`group` = b.grp
 AND p.bucket_ts = b.bucket_ts
SET p.tps_sum = b.tps_sum,
    p.tps_count = b.tps_count
WHERE p.tps_count = 0
  AND b.tps_count > 0;

DROP TEMPORARY TABLE IF EXISTS tmp_tps_backfill;
