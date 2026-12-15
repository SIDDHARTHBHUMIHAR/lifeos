import { api } from "@/lib/api";

export type GameStats = { game: string; best: number; best_at: string | null; runs: number; coins: number; total: number; updated_at: string | null };
export type RunResult = GameStats & { new_best: boolean };

export const gamesApi = {
  stats: (game: string) => api<GameStats>(`/games/${game}`),
  record: (game: string, score: number, coins: number) => api<RunResult>(`/games/${game}/runs`, { method: "POST", body: JSON.stringify({ score, coins }) }),
};
