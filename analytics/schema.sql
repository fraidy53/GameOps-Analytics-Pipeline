CREATE TABLE IF NOT EXISTS game_events (
    event_id       text PRIMARY KEY,
    event_type     text NOT NULL,
    user_id        text NOT NULL,
    game_id        text NOT NULL,
    platform       text,
    country        text,
    occurred_at    timestamptz NOT NULL,
    received_at    timestamptz,
    request_id     text,
    payload        jsonb NOT NULL DEFAULT '{}'::jsonb,
    ingested_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_game_events_occurred_at
    ON game_events (occurred_at);
CREATE INDEX IF NOT EXISTS idx_game_events_user_date
    ON game_events (user_id, ((occurred_at AT TIME ZONE 'UTC')::date));
CREATE INDEX IF NOT EXISTS idx_game_events_game_type
    ON game_events (game_id, event_type);

CREATE OR REPLACE VIEW daily_game_metrics AS
WITH daily AS (
    SELECT
        game_id,
        (occurred_at AT TIME ZONE 'UTC')::date AS metric_date,
        COUNT(DISTINCT user_id) AS dau,
        COUNT(DISTINCT user_id) FILTER (
            WHERE event_type IN ('purchase', 'payment_completed')
        ) AS payers,
        COALESCE(SUM(
            CASE WHEN event_type IN ('purchase', 'payment_completed')
                 THEN NULLIF(payload->>'amount', '')::numeric ELSE 0 END
        ), 0) AS revenue,
        AVG(NULLIF(payload->>'duration_seconds', '')::numeric) FILTER (
            WHERE event_type = 'session_end'
        ) AS avg_session_seconds
    FROM game_events
    GROUP BY game_id, (occurred_at AT TIME ZONE 'UTC')::date
)
SELECT
    game_id,
    metric_date,
    dau,
    payers,
    revenue,
    ROUND(100.0 * payers / NULLIF(dau, 0), 2) AS purchase_conversion_pct,
    ROUND(revenue / NULLIF(dau, 0), 2) AS arpdau,
    ROUND(revenue / NULLIF(payers, 0), 2) AS arppu,
    ROUND(avg_session_seconds, 2) AS avg_session_seconds
FROM daily;

CREATE OR REPLACE VIEW weekly_active_users AS
SELECT
    game_id,
    date_trunc('week', occurred_at AT TIME ZONE 'UTC')::date AS week_start,
    COUNT(DISTINCT user_id) AS wau
FROM game_events
GROUP BY game_id, date_trunc('week', occurred_at AT TIME ZONE 'UTC')::date;

CREATE OR REPLACE VIEW retention_metrics AS
WITH activity AS (
    SELECT DISTINCT
        game_id,
        user_id,
        (occurred_at AT TIME ZONE 'UTC')::date AS activity_date
    FROM game_events
), cohorts AS (
    SELECT game_id, user_id, MIN(activity_date) AS cohort_date
    FROM activity
    GROUP BY game_id, user_id
)
SELECT
    c.game_id,
    c.cohort_date,
    COUNT(*) AS cohort_size,
    COUNT(*) FILTER (WHERE d1.user_id IS NOT NULL) AS d1_users,
    COUNT(*) FILTER (WHERE d7.user_id IS NOT NULL) AS d7_users,
    ROUND(100.0 * COUNT(*) FILTER (WHERE d1.user_id IS NOT NULL) / NULLIF(COUNT(*), 0), 2) AS d1_retention_pct,
    ROUND(100.0 * COUNT(*) FILTER (WHERE d7.user_id IS NOT NULL) / NULLIF(COUNT(*), 0), 2) AS d7_retention_pct
FROM cohorts c
LEFT JOIN activity d1
    ON d1.game_id = c.game_id AND d1.user_id = c.user_id
   AND d1.activity_date = c.cohort_date + 1
LEFT JOIN activity d7
    ON d7.game_id = c.game_id AND d7.user_id = c.user_id
   AND d7.activity_date = c.cohort_date + 7
GROUP BY c.game_id, c.cohort_date;
