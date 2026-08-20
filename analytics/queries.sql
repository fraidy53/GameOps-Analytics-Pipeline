SELECT * FROM daily_game_metrics ORDER BY metric_date, game_id;
SELECT * FROM weekly_active_users ORDER BY week_start, game_id;
SELECT * FROM retention_metrics ORDER BY cohort_date, game_id;

SELECT event_type, COUNT(*) AS event_count
FROM game_events
GROUP BY event_type
ORDER BY event_count DESC;
