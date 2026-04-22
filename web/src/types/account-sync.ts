import type { Account } from '@/api/accounts'

export interface AccountSyncSource {
  id: number
  name: string
  base_url: string
  enabled: boolean
  notes: string
  has_sync_key: boolean
  created_at: string
  updated_at: string
}

export interface AccountSyncSourceUpsert {
  name: string
  base_url: string
  sync_key?: string
  enabled?: boolean
  notes?: string
}

export interface AccountSyncPreviewRemote {
  id: number
  email: string
  client_id: string
  chatgpt_account_id: string
  account_type: string
  plan_type: string
  status: string
  notes: string
  has_rt: boolean
  has_st: boolean
  token_expires_at?: string
  updated_at?: string
}

export interface AccountSyncPreviewItem {
  remote: AccountSyncPreviewRemote
  status: 'new' | 'linked' | 'email_conflict'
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
