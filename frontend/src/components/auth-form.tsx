"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { GitHubButton } from "@/components/github-button";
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
    <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center px-4">
      {params.get("deleted") === "1" && (
        <p role="status" className="mb-4 rounded-lg bg-zinc-100 px-4 py-3 text-sm text-zinc-700 dark:bg-zinc-900 dark:text-zinc-300">
          Your account and all its data have been deleted.
        </p>
      )}
      <h1 className="text-2xl font-semibold tracking-tight">{t.title}</h1>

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
          className="rounded-lg bg-zinc-900 px-4 py-2.5 text-sm font-medium text-white hover:bg-zinc-700 disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900 dark:hover:bg-zinc-300"
        >
          {submitting ? "Please wait…" : t.submit}
        </button>
      </form>

      <p className="mt-6 text-sm text-zinc-500">
        {t.alt}{" "}
        <Link href={t.altHref} className="font-medium text-zinc-900 underline dark:text-zinc-100">
          {t.altLink}
        </Link>
      </p>
    </main>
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
      <span className="font-medium">{label}</span>
      <input
        name={name}
        type={type}
        autoComplete={autoComplete}
        required
        aria-invalid={!!error}
        className="rounded-lg border border-zinc-300 bg-transparent px-3 py-2 outline-none focus:border-zinc-900 aria-invalid:border-red-500 dark:border-zinc-700 dark:focus:border-zinc-100"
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
