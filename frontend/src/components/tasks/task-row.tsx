"use client";

import { useExperience } from "@/lib/experience";
import { type Category, type Project, type Task, colorVar, describeRecurrence, formatDue, priorities } from "@/lib/tasks";

// Bar colours by priority (None → Urgent); urgent work glows.
export const priorityBar = ["transparent", "#7a6561", "#fbbf24", "#ff8a3d", "#ff3b4a"];

const priorityTone = ["", "text-zinc-500", "text-amber-600 dark:text-amber-400", "text-orange-600 dark:text-orange-400", "text-red-600 dark:text-red-400"];

type Props = {
  task: Task;
  project?: Project;
  category?: Category;
  today: string;
  onToggle: (t: Task) => void;
  onOpen: (t: Task) => void;
  compact?: boolean;
};

export function TaskRow({ task, project, category, today, onToggle, onOpen, compact }: Props) {
  const done = task.status === "done";
  const overdue = !done && task.due_date !== null && task.due_date < today;
  const { celebrateAt, sfx } = useExperience();
  return (
    <div className="relative flex items-start gap-3">
      {task.priority > 0 && !done && (
        <span
          aria-hidden
          className="absolute top-0.5 bottom-0.5 -left-3 w-[3px] rounded-full"
          style={{ background: priorityBar[task.priority], boxShadow: task.priority >= 3 ? `0 0 8px ${priorityBar[task.priority]}` : "none" }}
        />
      )}
      <input
        type="checkbox"
        checked={done}
        onChange={(e) => {
          if (!done) {
            celebrateAt(e.currentTarget, task.priority >= 3 ? "big" : "burst");
            sfx("complete");
          }
          onToggle(task);
        }}
        aria-label={done ? `Reopen ${task.title}` : `Complete ${task.title}`}
        className={`mt-1 h-4 w-4 shrink-0 cursor-pointer accent-zinc-900 dark:accent-zinc-100 ${done ? "check-pop" : ""}`}
      />
      <button onClick={() => onOpen(task)} className="min-w-0 flex-1 text-left">
        <div className={`text-sm ${done ? "text-zinc-500 line-through" : ""}`}>
          {task.priority > 0 && (
            <span className={`mr-1 text-xs font-semibold ${priorityTone[task.priority]}`} title={`${priorities[task.priority]} priority`}>
              {"!".repeat(Math.min(task.priority, 3))}
            </span>
          )}
          {task.title}
        </div>
        <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-zinc-500">
          {task.due_date && <span className={overdue ? "font-medium text-red-600 dark:text-red-400" : ""}>{formatDue(task, today)}</span>}
          {task.recurrence && <span title={describeRecurrence(task.recurrence)}>↻</span>}
          {task.status === "in_progress" && !compact && <span>In progress</span>}
          {task.status === "blocked" && !compact && <span className="text-red-600 dark:text-red-400">Blocked</span>}
          {project && (
            <span className="flex items-center gap-1">
              <span className="h-2 w-2 rounded-full" style={{ background: colorVar(project.color) }} />
              {project.name}
            </span>
          )}
          {category && (
            <span className="rounded border border-zinc-200 px-1 dark:border-zinc-800">
              <span className="mr-1 inline-block h-1.5 w-1.5 rounded-full align-middle" style={{ background: colorVar(category.color) }} />
              {category.name}
            </span>
          )}
          {task.tags.map((t) => (
            <span key={t}>#{t}</span>
          ))}
        </div>
      </button>
    </div>
  );
}
