"use client";

import { AnalyticsSection } from "@/components/developer/analytics-section";
import { GitHubSection } from "@/components/developer/github-section";
import { LeetCodeSection } from "@/components/developer/leetcode-section";
import { RepoHealthSection } from "@/components/developer/repo-health";
import { SkillPanel } from "@/components/experience/skill-panel";

export default function DeveloperPage() {
  return (
    <div className="flex flex-col gap-12">
      <div className="flex flex-col gap-4">
        <h1 className="text-2xl font-semibold tracking-tight">Developer</h1>
        <SkillPanel skill="craft" />
      </div>
      <AnalyticsSection />
      <GitHubSection />
      <RepoHealthSection />
      <LeetCodeSection />
    </div>
  );
}
