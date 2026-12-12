export type DevDay = {
  day: string;
  commits: number;
  pull_requests_opened: number;
  pull_requests_merged: number;
  issues_opened: number;
  github_contributions: number;
  leetcode_submissions: number;
  problems_solved: number;
};

export type DevWeek = {
  week_start: string;
  active_days: number;
  commits: number;
  github_contributions: number;
  problems_solved: number;
};

type Totals = { active_days: number; commits: number; problems_solved: number };

export type DevReport = {
  days: DevDay[];
  weeks: DevWeek[];
  summary: {
    current_streak: number;
    longest_streak: number;
    active_days: number;
    avg_active_days_per_week: number;
    this_week: Totals;
    last_week: Totals;
  };
};

// One activity score per day for the heatmap. GitHub's contribution count already includes
// commits, PRs and issues, so use it when present; otherwise fall back to synced commits.
export function activityScore(d: DevDay): number {
  const github = d.github_contributions || d.commits + d.pull_requests_opened + d.issues_opened;
  return github + d.leetcode_submissions;
}
