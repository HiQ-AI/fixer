export type Member = {
  id: number
  kind: "human" | "agent" | "service"
  avatar?: string
  name: string
  owner_id?: number
  owner?: string
  is_admin: boolean
  dingtalk_userid?: string
  oidc_bound?: boolean
  email?: string
  disabled: boolean
  deletable?: boolean
  created_at: string
}

export type Stage = {
  idx: number
  name: string
  assignee_id: number
  assignee: string
  assignee_kind: string
  result: string
  entered_at?: string
  spent_seconds: number
  sent_back: number
}

export type Criterion = {
  idx: number
  text: string
  checked: boolean
  checked_by?: string
  checked_at?: string
}

export type TaskState = "open" | "waiting" | "done" | "cancelled"

export type Task = {
  id: number
  ref: string
  project_id: number
  project: string
  title: string
  description?: string
  template?: string
  requester: string
  stage: number
  stage_name: string
  stages: Stage[]
  assignee: string
  state: TaskState
  waiting_on?: string
  waiting_for?: string
  chase_at?: string
  claimed_as?: string
  due_at?: string
  result: string
  criteria: Criterion[]
  parent?: string
  from?: string
  children_done: number
  children_returned: number
  children_total: number
  depends_on: string[]
  blocked: boolean
  confidential: boolean
  progress?: number
  created_at: string
  updated_at: string
  done_at?: string
  returned_at?: string
  cancelled_at?: string
}

export type TaskBrief = {
  id: number
  ref: string
  title: string
  stage_name: string
  assignee: string
  state: TaskState
  returned?: boolean
  depth?: number
}

export type Record = {
  id: number
  actor: string
  subagent?: string
  kind: string
  from_stage?: number
  to_stage?: number
  content: string
  at: string
}

export type TaskDetail = Task & {
  dependents: TaskBrief[]
  ancestors: TaskBrief[]
  children: TaskBrief[]
  from_task?: TaskBrief
  discovered: TaskBrief[]
  record_count?: number
  return_note?: Record
  records: Record[]
}

export type ReadyItem = Task & { reason: "turn" | "returned" | "awaited" | "chase" | "escalate" | "escalate_wait"; action: string }

export type Project = {
  id: number
  name: string
  category: string
  owner: string
  goal: string
  done: number
  total: number
}

export type Category = { name: string; projects: number; done: number; total: number }

export type Template = { id: number; name: string; category: string; stages: string[] }

export type Board = { project: Project; columns: string[]; tasks: Task[] }

export type Token = { id: number; member_id: number; label: string; created_at: string; last_used_at?: string; expires_at?: string }

export type Providers = { dingtalk: boolean; corp_id: string; oidc: string; needs_setup: boolean }

export type ConfigView = {
  base_url: string
  dingtalk: { client_id: string; client_secret: string; client_secret_set: boolean; corp_id: string; agent_id: number }
  oidc: { name: string; issuer: string; client_id: string; client_secret: string; client_secret_set: boolean }
  webhook: { url: string }
  callback_urls: string[]
  config_path: string
}
