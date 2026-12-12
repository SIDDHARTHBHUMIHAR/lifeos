"use client";

import { useState } from "react";
import { TaskRow } from "@/components/tasks/task-row";
import { type Category, type Project, type Status, type Task, statuses } from "@/lib/tasks";

type Props = {
  tasks: Task[];
  projects: Map<string, Project>;
  categories: Map<string, Category>;
  today: string;
  onMove: (task: Task, status: Status, position: number) => void;
  onToggle: (t: Task) => void;
  onOpen: (t: Task) => void;
};

// Fixed columns (decision 17). Drag a card to reorder or move it; the editor's Status field is
// the keyboard-accessible alternative.
export function TaskBoard({ tasks, projects, categories, today, onMove, onToggle, onOpen }: Props) {
  const [dragging, setDragging] = useState<Task | null>(null);
  const [target, setTarget] = useState<{ status: Status; index: number } | null>(null);

  const columns = statuses.map((s) => ({
    ...s,
    tasks: tasks.filter((t) => t.status === s.key).sort((a, b) => a.position - b.position),
  }));

  function drop(status: Status, index: number) {
    if (!dragging) return;
    const col = columns.find((c) => c.key === status)!.tasks.filter((t) => t.id !== dragging.id);
    const before = col[index - 1]?.position;
    const after = col[index]?.position;
    // A position between the neighbours; the backend stores floats, so no renumbering is needed.
    const position =
      before === undefined && after === undefined ? 1024 : before === undefined ? after! - 1024 : after === undefined ? before + 1024 : (before + after) / 2;
    onMove(dragging, status, position);
    setDragging(null);
    setTarget(null);
  }

  return (
    <div className="grid gap-3 md:grid-cols-4">
      {columns.map((col) => (
        <section
          key={col.key}
          aria-label={col.label}
          onDragOver={(e) => {
            e.preventDefault();
            if (target?.status !== col.key) setTarget({ status: col.key, index: col.tasks.length });
          }}
          onDrop={(e) => {
            e.preventDefault();
            drop(col.key, target?.status === col.key ? target.index : col.tasks.length);
          }}
          className={`flex min-h-32 flex-col gap-2 rounded-xl border p-3 ${target?.status === col.key ? "border-zinc-400 dark:border-zinc-600" : "border-zinc-200 dark:border-zinc-800"}`}
        >
          <h3 className="flex items-center justify-between text-sm font-medium">
            {col.label}
            <span className="text-xs font-normal text-zinc-500">{col.tasks.length}</span>
          </h3>
          {col.tasks.map((t, i) => (
            <div key={t.id}>
              {target?.status === col.key && target.index === i && dragging && <DropLine />}
              <div
                draggable
                onDragStart={(e) => {
                  setDragging(t);
                  e.dataTransfer.effectAllowed = "move";
                }}
                onDragEnd={() => {
                  setDragging(null);
                  setTarget(null);
                }}
                onDragOver={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  const r = e.currentTarget.getBoundingClientRect();
                  const index = e.clientY < r.top + r.height / 2 ? i : i + 1;
                  if (target?.status !== col.key || target.index !== index) setTarget({ status: col.key, index });
                }}
                className={`cursor-grab rounded-lg border border-zinc-200 bg-white p-3 active:cursor-grabbing dark:border-zinc-800 dark:bg-zinc-950 ${dragging?.id === t.id ? "opacity-40" : ""}`}
              >
                <TaskRow
                  task={t}
                  project={t.project_id ? projects.get(t.project_id) : undefined}
                  category={t.category_id ? categories.get(t.category_id) : undefined}
                  today={today}
                  onToggle={onToggle}
                  onOpen={onOpen}
                  compact
                />
              </div>
            </div>
          ))}
          {target?.status === col.key && target.index === col.tasks.length && dragging && <DropLine />}
        </section>
      ))}
    </div>
  );
}

function DropLine() {
  return <div className="my-1 h-0.5 rounded-full bg-zinc-900 dark:bg-zinc-100" />;
}
