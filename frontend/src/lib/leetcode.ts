export type LeetCodeProfile = {
  username: string;
  ranking: number | null;
  questions_easy: number;
  questions_medium: number;
  questions_hard: number;
  contests_attended: number;
  contest_rating: number | null;
  contest_top_percentage: number | null;
  synced_at: string;
};

export type LeetCodeOverview = {
  connected: boolean;
  profile: LeetCodeProfile | null;
  solved: { easy: number; medium: number; hard: number; total: number };
  manual_solved: number;
  acceptance_rate: number | null;
  current_streak: number;
  longest_streak: number;
  active_days_365: number;
};

export type LeetCodeSubmission = {
  id: string;
  source: "sync" | "manual";
  title: string;
  title_slug: string | null;
  difficulty: "Easy" | "Medium" | "Hard" | null;
  language: string | null;
  notes: string | null;
  submitted_at: string;
};
