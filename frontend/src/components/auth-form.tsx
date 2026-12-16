"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Logo } from "@/components/app-nav";
import { AuthHero } from "@/components/auth-hero";
import { GitHubButton } from "@/components/github-button";
import { ParticleField } from "@/components/particle-field";
import { api, ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { githubErrorMessage } from "@/lib/github";

type Mode = "login" | "register";

const copy = {
  login: { title: "Sign in to LifeOS", submit: "Sign in", alt: "No account yet?", altLink: "Create one", altHref: "/register" },
  register: { title: "Create your account", submit: "Create account", alt: "Already have an account?", altLink: "Sign in", altHref: "/login" },
};

export function AuthForm({ mode }: { mode: Mode }) {
  const { user, loading, login, register } = useAuth();
  const router = useRouter();
  const params = useSearchParams();
  const [error, setError] = useState<string | null>(githubErrorMessage(params.get("github_error")));
  const [githubEnabled, setGithubEnabled] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [submitting, setSubmitting] = useState(false);
  const t = copy[mode];

  useEffect(() => {
    if (!loading && user) router.replace("/dashboard");
  }, [loading, user, router]);

  useEffect(() => {
    api<{ github: boolean }>("/auth/providers")
      .then((p) => setGithubEnabled(p.github))
      .catch(() => setGithubEnabled(false));
  }, []);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const email = String(form.get("email"));
    const password = String(form.get("password"));

    setSubmitting(true);
    setError(null);
    setFieldErrors({});
    try {
      if (mode === "login") await login(email, password);
      else await register(email, password, String(form.get("display_name")));
      router.replace("/dashboard");
    } catch (err) {
      if (err instanceof ApiRequestError) {
        setError(err.error.message);
        if (err.error.code === "validation_failed") setFieldErrors(err.error.details as Record<string, string>);
      } else {
        setError("Could not reach the server. Try again.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="relative grid min-h-screen lg:grid-cols-[1.15fr_1fr]">
      <ParticleField className="pointer-events-none fixed inset-0 h-full w-full opacity-80" />
      <AuthHero />
      <div className="relative flex items-center justify-center px-4 py-12">
        <div className="w-full max-w-sm animate-rise rounded-xl border border-[rgb(255_70_80/0.14)] bg-[#0f0607]/80 p-8 shadow-[0_30px_80px_-30px_rgba(220,31,58,0.5)] backdrop-blur-2xl">
          <div className="mb-8 lg:hidden">
            <Logo size="lg" />
          </div>
          {params.get("deleted") === "1" && (
            <p role="status" className="mb-4 rounded-lg bg-zinc-100 px-4 py-3 text-sm text-zinc-700 dark:bg-zinc-900 dark:text-zinc-300">
              Your account and all its data have been deleted.
            </p>
          )}
          <h1 className="text-2xl font-semibold tracking-tight text-white">{t.title}</h1>
          <p className="mt-1.5 text-sm text-zinc-500">{mode === "login" ? "Welcome back. Your day is waiting." : "Takes a minute. Your data stays yours."}</p>

          {githubEnabled && (
            <div className="mt-6 flex flex-col gap-4">
              <GitHubButton label="Continue with GitHub" />
              <div className="flex items-center gap-3 text-xs text-zinc-500">
                <span className="h-px flex-1 bg-zinc-200 dark:bg-zinc-800" />
                or with email
                <span className="h-px flex-1 bg-zinc-200 dark:bg-zinc-800" />
              </div>
            </div>
          )}

          <form onSubmit={onSubmit} className="mt-6 flex flex-col gap-4" noValidate>
            {mode === "register" && (
              <Field label="Name" name="display_name" autoComplete="name" error={fieldErrors.display_name} />
            )}
            <Field label="Email" name="email" type="email" autoComplete="email" error={fieldErrors.email} />
            <Field
              label="Password"
              name="password"
              type="password"
              autoComplete={mode === "login" ? "current-password" : "new-password"}
              hint={mode === "register" ? "At least 10 characters." : undefined}
              error={fieldErrors.password}
            />

            {error && (
              <p role="alert" className="text-sm text-red-600 dark:text-red-400">
                {error}
              </p>
            )}

            <button
              type="submit"
              disabled={submitting}
              className="mt-2 rounded-xl bg-zinc-900 px-4 py-3 text-sm font-medium text-white hover:bg-zinc-700 disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900 dark:hover:bg-zinc-300"
            >
              {submitting ? "Please wait…" : t.submit}
            </button>
          </form>

          <p className="mt-6 text-sm text-zinc-500">
            {t.alt}{" "}
            <Link href={t.altHref} className="font-medium text-[rgb(var(--accent-hi-rgb))] underline-offset-4 hover:underline">
              {t.altLink}
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}

function Field({
  label,
  name,
  type = "text",
  autoComplete,
  hint,
  error,
}: {
  label: string;
  name: string;
  type?: string;
  autoComplete?: string;
  hint?: string;
  error?: string;
}) {
  return (
    <label className="flex flex-col gap-1.5 text-sm">
      <span className="font-medium text-zinc-300">{label}</span>
      <input
        name={name}
        type={type}
        autoComplete={autoComplete}
        required
        aria-invalid={!!error}
        className="rounded-xl border border-zinc-300 bg-white/[0.03] px-3.5 py-2.5 outline-none focus:border-zinc-900 aria-invalid:border-red-500 dark:border-white/10 dark:focus:border-zinc-100"
      />
      {error ? (
        <span className="text-red-600 dark:text-red-400">
          {label} {error}.
        </span>
      ) : (
        hint && <span className="text-zinc-500">{hint}</span>
      )}
    </label>
  );
}
