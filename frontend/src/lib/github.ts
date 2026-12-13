import { API_URL } from "@/lib/api";

// Full-page navigations: the API redirects to GitHub and back.
export const githubLoginURL = `${API_URL}/auth/github/login`;
export const githubConnectURL = `${API_URL}/integrations/github/connect`;

const errorMessages: Record<string, string> = {
  state_invalid: "That GitHub sign-in link expired or was already used. Please try again.",
  access_denied: "GitHub access was cancelled.",
  exchange_failed: "GitHub could not confirm the sign-in. Please try again.",
  no_verified_email:
    "LifeOS couldn't find a verified primary email on your GitHub account. Verify one on GitHub, or register with email instead.",
  email_in_use:
    "An account with your GitHub email already exists. Sign in with your password, then connect GitHub from Settings → Integrations.",
  linked_to_another_user: "That GitHub account is already connected to a different LifeOS account.",
  different_github_account_linked: "You've already linked a different GitHub account. Disconnect it first.",
  session_mismatch: "Your session changed while you were on GitHub. Please try again.",
  unexpected: "Something went wrong talking to GitHub. Please try again.",
};

export function githubErrorMessage(code: string | null): string | null {
  if (!code) return null;
  return errorMessages[code] ?? errorMessages.unexpected;
}

export type GitHubOverview = {
  repositories: number;
  stars: number;
  forks: number;
  open_pull_requests: number;
  open_issues: number;
  commits_30d: number;
  contributions_30d: number;
  failed_runs_7d: number;
  inactive_repos: number;
  languages: Record<string, number>;
};

export type GitHubRepository = {
  id: string;
  full_name: string;
  private: boolean;
  fork: boolean;
  archived: boolean;
  description: string | null;
  html_url: string;
  language: string | null;
  stargazers: number;
  forks: number;
  open_issues: number;
  pushed_at: string | null;
  latest_run_conclusion: string | null;
  inactive: boolean;
};

export type ActivityItem = {
  kind: "commit" | "pull_request" | "issue";
  repository: string;
  title: string;
  state: string | null;
  html_url: string;
  at: string;
};

export type WorkflowRun = {
  id: string;
  name: string;
  repository: string;
  conclusion: string | null;
  status: string;
  head_branch: string | null;
  html_url: string;
  updated_at: string;
};

export type HealthSignal = { key: string; label: string; status: "good" | "warn" | "bad" | "neutral"; detail: string; points: number; max: number };
export type Release = { id?: string; tag_name: string; name: string | null; draft: boolean; prerelease: boolean; html_url: string; published_at: string | null };
export type RepoHealth = {
  repository_id: string;
  full_name: string;
  html_url: string;
  archived: boolean;
  score: number;
  grade: "A" | "B" | "C" | "D" | "F";
  signals: HealthSignal[];
  last_release: Release | null;
  days_since_push: number | null;
};
export type WeekActivity = {
  week_start: string;
  commits: number;
  pull_requests_opened: number;
  pull_requests_merged: number;
  issues_opened: number;
  issues_closed: number;
  releases: number;
};
export type RepoReport = { health: RepoHealth; weeks: WeekActivity[]; releases: Release[] };
