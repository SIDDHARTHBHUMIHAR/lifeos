import { api } from "@/lib/api";

export type Level = { level: number; xp: number; from: number; to: number };
export type Skill = { key: string; label: string; zone: string; xp: number; level: number; progress: Level };
export type Achievement = { key: string; title: string; description: string; skill: string; value: number; target: number; unlocked: boolean };
export type Progress = { level: Level; title: string; skills: Skill[]; achievements: Achievement[]; counts: Record<string, number> };

export const progressApi = { get: () => api<Progress>("/progress") };

/** How far through the current level, 0–1. */
export const levelRatio = (l: Level) => (l.to > l.from ? (l.xp - l.from) / (l.to - l.from) : 0);
