"use client";

// One Character Progression skill with its achievements, shown inside the zone it comes from
// (Vitality on Fitness, Craft on Developer).

import Link from "next/link";
import { useEffect, useState } from "react";
import { ProgressRing } from "@/components/experience/viz";
import { type Progress, levelRatio, progressApi } from "@/lib/progress";

export function SkillPanel({ skill: key }: { skill: string }) {
  const [progress, setProgress] = useState<Progress | null>(null);
  useEffect(() => {
    progressApi.get().then(setProgress).catch(() => setProgress(null));
  }, []);
  const skill = progress?.skills.find((s) => s.key === key);
  if (!progress || !skill) return null;
  const badges = progress.achievements.filter((a) => a.skill === key);
  return (
    <section className="grid gap-4 rounded-xl border border-zinc-200 p-5 sm:grid-cols-[auto_1fr] sm:items-center dark:border-zinc-800" aria-label={skill.label}>
      <Link href="/character" className="flex items-center gap-4">
        <ProgressRing ratio={levelRatio(skill.progress)} size={64} stroke={6} label={`${skill.label} level ${skill.level}`}>
          <span className="font-display text-xl font-bold">{skill.level}</span>
        </ProgressRing>
        <span>
          <span className="hud-label block text-zinc-500">{skill.label} skill</span>
          <span className="font-display block text-lg font-semibold">Level {skill.level}</span>
          <span className="hud-label block text-zinc-600">
            {skill.xp - skill.progress.from} / {skill.progress.to - skill.progress.from} XP
          </span>
        </span>
      </Link>
      <ul className="flex flex-wrap gap-2 sm:justify-end">
        {badges.map((a) => (
          <li
            key={a.key}
            title={a.description}
            className={`flex items-center gap-2 border px-3 py-2 text-sm ${a.unlocked ? "border-[rgb(var(--accent-rgb)/0.45)] bg-[rgb(var(--accent-rgb)/0.1)] text-zinc-100" : "border-white/[0.06] text-zinc-500"}`}
          >
            <span className={a.unlocked ? "text-[rgb(var(--accent-hi-rgb))]" : "text-zinc-700"}>{a.unlocked ? "◆" : "◇"}</span>
            <span>
              <span className="block font-medium">{a.title}</span>
              <span className="hud-label block text-[9px] text-zinc-500">{a.unlocked ? "Unlocked" : `${Math.floor(a.value).toLocaleString()} / ${a.target.toLocaleString()}`}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
