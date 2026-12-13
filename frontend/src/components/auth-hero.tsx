"use client";

import { useEffect, useState } from "react";
import { Logo } from "@/components/app-nav";

const words = ["tasks", "habits", "money", "code", "notes", "goals"];

const features = [
  { title: "Today, at a glance", body: "Tasks, events and habits in one calm view.", pos: "", delay: "0s" },
  { title: "An assistant that acts", body: "Ask, plan and update your life in plain words.", pos: "mt-10", delay: "-2.3s" },
  { title: "Patterns you'd miss", body: "Insights connect habits, code, spending and focus.", pos: "-mt-4 ml-24", delay: "-4.6s" },
];

// AuthHero is the animated left side of the sign-in pages: a rotating headline and floating
// feature cards over the particle network.
export function AuthHero() {
  const [i, setI] = useState(0);
  useEffect(() => {
    const t = setInterval(() => setI((n) => (n + 1) % words.length), 2200);
    return () => clearInterval(t);
  }, []);

  return (
    <div className="relative hidden h-full flex-col justify-between p-12 lg:flex">
      <Logo size="lg" />
      <div className="relative z-10 max-w-lg animate-rise">
        <p className="mb-4 inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/[0.04] px-3 py-1 text-xs text-zinc-400 backdrop-blur">
          <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-400 shadow-[0_0_8px_#34d399]" />
          Private · runs on your own machine
        </p>
        <h2 className="text-5xl font-semibold leading-[1.1] tracking-tight text-white">
          One calm system for your{" "}
          <span className="relative inline-block min-w-[5ch]">
            <span key={words[i]} className="text-gradient inline-block animate-rise">
              {words[i]}
            </span>
          </span>
          .
        </h2>
        <p className="mt-5 text-lg text-zinc-400">Plan the day, keep your streaks, follow your money and your code, and let the assistant handle the busywork.</p>
      </div>
      <div className="pointer-events-none relative z-10 grid max-w-xl grid-cols-2 gap-4">
        {features.map((f) => (
          <div
            key={f.title}
            className={`${f.pos} rounded-2xl border border-white/10 bg-white/[0.04] p-4 shadow-2xl shadow-black/50 backdrop-blur-md`}
            style={{ animation: `float 7s ease-in-out ${f.delay} infinite` }}
          >
            <p className="text-sm font-medium text-zinc-100">{f.title}</p>
            <p className="mt-1 text-xs text-zinc-400">{f.body}</p>
          </div>
        ))}
      </div>
      <p className="relative z-10 text-xs text-zinc-600">© LifeOS</p>
    </div>
  );
}
