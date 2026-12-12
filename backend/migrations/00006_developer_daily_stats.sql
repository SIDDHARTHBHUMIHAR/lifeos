-- +goose Up
-- One row per user per UTC day of coding activity, combining GitHub and LeetCode.
-- A view (not a table) so it can never drift from the synced data; at personal scale it is
-- cheap. If it ever gets slow, turn it into a materialized view refreshed after syncs.
-- PR and issue counts only include ones the user authored (the tables also hold other
-- people's PRs and issues on the user's repositories).
CREATE VIEW developer_daily_stats AS
WITH github_logins AS (
    SELECT id AS integration_id, external_account_name AS login
    FROM integrations WHERE provider = 'github'
),
events AS (
    SELECT user_id, (authored_at AT TIME ZONE 'UTC')::date AS day,
           1 AS commits, 0 AS pull_requests_opened, 0 AS pull_requests_merged, 0 AS issues_opened,
           0 AS github_contributions, 0 AS leetcode_submissions, 0 AS problems_solved
    FROM github_commits
    UNION ALL
    SELECT p.user_id, (p.github_created_at AT TIME ZONE 'UTC')::date, 0, 1, 0, 0, 0, 0, 0
    FROM github_pull_requests p
    JOIN github_repositories r ON r.id = p.repository_id
    JOIN github_logins g ON g.integration_id = r.integration_id AND g.login = p.author_login
    UNION ALL
    SELECT p.user_id, (p.merged_at AT TIME ZONE 'UTC')::date, 0, 0, 1, 0, 0, 0, 0
    FROM github_pull_requests p
    JOIN github_repositories r ON r.id = p.repository_id
    JOIN github_logins g ON g.integration_id = r.integration_id AND g.login = p.author_login
    WHERE p.merged_at IS NOT NULL
    UNION ALL
    SELECT i.user_id, (i.github_created_at AT TIME ZONE 'UTC')::date, 0, 0, 0, 1, 0, 0, 0
    FROM github_issues i
    JOIN github_repositories r ON r.id = i.repository_id
    JOIN github_logins g ON g.integration_id = r.integration_id AND g.login = i.author_login
    UNION ALL
    SELECT user_id, day, 0, 0, 0, 0, count, 0, 0 FROM github_contribution_days
    UNION ALL
    SELECT user_id, day, 0, 0, 0, 0, 0, count, 0 FROM leetcode_calendar_days
    UNION ALL
    -- Manual entries are not in LeetCode's calendar, so they also count as a submission.
    SELECT user_id, (submitted_at AT TIME ZONE 'UTC')::date, 0, 0, 0, 0, 0,
           CASE WHEN source = 'manual' THEN 1 ELSE 0 END, 1
    FROM leetcode_submissions
)
SELECT user_id, day,
       sum(commits)::int              AS commits,
       sum(pull_requests_opened)::int AS pull_requests_opened,
       sum(pull_requests_merged)::int AS pull_requests_merged,
       sum(issues_opened)::int        AS issues_opened,
       sum(github_contributions)::int AS github_contributions,
       sum(leetcode_submissions)::int AS leetcode_submissions,
       sum(problems_solved)::int      AS problems_solved
FROM events
GROUP BY user_id, day;

-- +goose Down
DROP VIEW IF EXISTS developer_daily_stats;
