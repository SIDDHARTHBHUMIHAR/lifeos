export type Integration = {
  id: string;
  provider: string;
  status: "active" | "error" | "reauth_required";
  external_account_name: string | null;
  last_sync_started_at: string | null;
  last_success_at: string | null;
  last_failure_at: string | null;
  last_error: string | null;
  connected_at: string;
};

export type ProviderStatus = {
  provider: string;
  connected: boolean;
  integration: Integration | null;
};

export type SyncRun = {
  id: string;
  trigger: string;
  status: "running" | "succeeded" | "failed";
  attempt: number;
  stats: Record<string, number>;
  error: string | null;
  started_at: string;
  finished_at: string | null;
};
