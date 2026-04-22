import { http } from './http'
import type {
  AccountSyncAccountListPayload,
  AccountSyncApplyResult,
  AccountSyncPreviewPayload,
  AccountSyncSource,
  AccountSyncSourceListPayload,
  AccountSyncSourceUpsert,
} from '@/types/account-sync'
import type { Account } from './accounts'

export function listAccountSyncSources() {
  return http.get<any, AccountSyncSourceListPayload>('/api/admin/account-sync/sources')
}

export function createAccountSyncSource(body: AccountSyncSourceUpsert) {
  return http.post<any, AccountSyncSource>('/api/admin/account-sync/sources', body)
}

export function updateAccountSyncSource(id: number, body: AccountSyncSourceUpsert) {
  return http.patch<any, AccountSyncSource>(`/api/admin/account-sync/sources/${id}`, body)
}

export function deleteAccountSyncSource(id: number) {
  return http.delete<any, { deleted: number }>(`/api/admin/account-sync/sources/${id}`)
}

export function previewAccountSync(body: {
  sync_source_id: number
  page?: number
  page_size?: number
  keyword?: string
}) {
  return http.post<any, AccountSyncPreviewPayload>('/api/admin/account-sync/preview', body)
}

export function applyAccountSync(body: {
  sync_source_id: number
  account_ids: number[]
}) {
  return http.post<any, AccountSyncApplyResult>('/api/admin/account-sync/apply', body)
}

export function listSyncedAccounts(params: {
  sync_source_id?: number
  keyword?: string
  page?: number
  page_size?: number
} = {}) {
  return http.get<any, AccountSyncAccountListPayload>('/api/admin/account-sync/accounts', { params })
}

export function resyncSyncedAccount(id: number) {
  return http.post<any, Account>(`/api/admin/account-sync/accounts/${id}/resync`)
}

export function updateSyncedAccountAutoSync(id: number, enabled: boolean) {
  return http.patch<any, Account>(`/api/admin/account-sync/accounts/${id}/auto-sync`, { enabled })
}
