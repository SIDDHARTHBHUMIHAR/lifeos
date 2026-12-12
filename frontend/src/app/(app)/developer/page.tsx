"use client";

import { AnalyticsSection } from "@/components/developer/analytics-section";
import { GitHubSection } from "@/components/developer/github-section";
import { LeetCodeSection } from "@/components/developer/leetcode-section";

export default function DeveloperPage() {
  return (
    <div className="flex flex-col gap-12">
      <h1 className="text-2xl font-semibold tracking-tight">Developer</h1>
      <AnalyticsSection />
      <GitHubSection />
      <LeetCodeSection />
    </div>
  );
}
