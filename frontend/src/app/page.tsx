import { ApiStatus } from "@/components/api-status";

export default function Home() {
  return (
    <main className="mx-auto flex min-h-screen max-w-xl flex-col justify-center gap-6 px-4">
      <div>
        <h1 className="text-3xl font-semibold tracking-tight">LifeOS</h1>
        <p className="mt-1 text-zinc-500">One account. One platform. One unified view of your digital life.</p>
      </div>
      <ApiStatus />
    </main>
  );
}
