import type { Account } from '@/api/accounts'

export interface AccountSyncSource {
  id: number
  name: string
  protocol: string
  base_url: string
  base_path: string
  enabled: boolean
  notes: string
  has_admin_key: boolean
  created_at: string
  updated_at: string
}

export interface AccountSyncSourceUpsert {
  name: string
  base_url: string
  admin_key?: string
  enabled?: boolean
  notes?: string
}

export interface AccountSyncPreviewRemote {
  id: number
  name: string
  platform: string
  type: string
  status: string
  notes: string
  schedulable: boolean
  current_concurrency?: number
  error_message?: string
  group_ids?: number[]
  groups?: Array<{ id: number; name: string }>
  credentials: {
    email: string
    client_id: string
    plan_type: string
    expires_at?: string
    access_token?: string
    refresh_token?: string
  }
  updated_at?: string
}

export interface AccountSyncPreviewItem {
  remote: AccountSyncPreviewRemote
  status: 'new' | 'linked' | 'email_conflict' | 'missing_access_token' | 'missing_email'
  local_account_id?: number
  local_email?: string
  source_name?: string
}

export interface AccountSyncPreviewPayload {
  source: AccountSyncSource | null
  list: AccountSyncPreviewItem[]
  total: number
  page: number
  page_size: number
}

export interface AccountSyncApplyResultItem {
  remote_account_id: number
  email: string
  status: 'created' | 'updated' | 'skipped'
  local_account_id?: number
  reason?: string
}

export interface AccountSyncApplyResult {
  created: number
  updated: number
  skipped: number
  items: AccountSyncApplyResultItem[]
}

export interface AccountSyncSourceListPayload {
  items: AccountSyncSource[]
  total: number
}

export interface AccountSyncAccountListPayload {
  list: Account[]
  total: number
  page: number
  page_size: number
}
