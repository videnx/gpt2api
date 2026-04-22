<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as accountSyncApi from '@/api/account-sync'
import type { Account } from '@/api/accounts'
import type { AccountSyncPreviewItem, AccountSyncSource } from '@/types/account-sync'

const router = useRouter()
const activeTab = ref<'sources' | 'preview' | 'accounts'>('sources')

const sources = ref<AccountSyncSource[]>([])
const sourcesLoading = ref(false)
const sourceDialogVisible = ref(false)
const sourceSubmitting = ref(false)
const editingSourceId = ref<number | null>(null)
const sourceForm = reactive({
  name: '',
  base_url: '',
  admin_key: '',
  enabled: true,
  notes: '',
})

const previewLoading = ref(false)
const previewSourceId = ref<number | undefined>(undefined)
const previewKeyword = ref('')
const previewPage = ref(1)
const previewPageSize = ref(50)
const previewTotal = ref(0)
const previewRows = ref<AccountSyncPreviewItem[]>([])
const selectedPreviewIds = ref<number[]>([])
const applyingPreview = ref(false)

const syncedLoading = ref(false)
const syncedSourceId = ref<number | undefined>(undefined)
const syncedKeyword = ref('')
const syncedPage = ref(1)
const syncedPageSize = ref(20)
const syncedTotal = ref(0)
const syncedRows = ref<Account[]>([])
const syncingAccountIds = ref<Set<number>>(new Set())

function nullableInt(v: any): number | null {
  if (typeof v === 'number') return v
  if (!v || typeof v !== 'object') return null
  if ('Valid' in v && !v.Valid) return null
  if ('Int64' in v && Number.isFinite(Number(v.Int64))) return Number(v.Int64)
  return null
}

function nullableTime(v: any): string {
  if (!v) return ''
  if (typeof v === 'string') return v
  if (typeof v === 'object') {
    if ('Valid' in v && !v.Valid) return ''
    if ('Time' in v && typeof v.Time === 'string') return v.Time
  }
  return ''
}

function fmtTime(v: any) {
  const raw = nullableTime(v)
  return raw ? raw.replace('T', ' ').slice(0, 19) : '-'
}

function sourceLabel(row: Account) {
  if (row.source_kind !== 'gpt2api_sync') return '手工'
  const remoteID = nullableInt(row.sync_source_account_id)
  return `${row.source_name || '同步来源'} / #${remoteID ?? '-'}`
}

function previewEmail(row: AccountSyncPreviewItem) {
  return row.remote.credentials?.email || '-'
}

function previewPlanType(row: AccountSyncPreviewItem) {
  return row.remote.credentials?.plan_type || '-'
}

function previewDisplayName(row: AccountSyncPreviewItem) {
  return row.remote.name || '-'
}

function previewHasAccessToken(row: AccountSyncPreviewItem) {
  return Boolean(row.remote.credentials?.access_token)
}

function previewHasRT(row: AccountSyncPreviewItem) {
  return Boolean(row.remote.credentials?.refresh_token)
}

function previewExpiresAt(row: AccountSyncPreviewItem) {
  return row.remote.credentials?.expires_at || '-'
}

function previewStatusType(status: AccountSyncPreviewItem['status']) {
  if (status === 'new') return 'success'
  if (status === 'linked') return 'warning'
  if (status === 'email_conflict') return 'danger'
  return 'info'
}

function previewStatusLabel(status: AccountSyncPreviewItem['status']) {
  if (status === 'new') return '新账号'
  if (status === 'linked') return '已关联'
  if (status === 'email_conflict') return '邮箱冲突'
  if (status === 'missing_access_token') return '缺少 AT'
  return '缺少邮箱'
}

async function loadSources() {
  sourcesLoading.value = true
  try {
    const data = await accountSyncApi.listAccountSyncSources()
    sources.value = data.items || []
    if (!previewSourceId.value && sources.value.length > 0) {
      previewSourceId.value = sources.value[0].id
    }
  } catch (e: any) {
    ElMessage.error(e?.message || '加载同步来源失败')
  } finally {
    sourcesLoading.value = false
  }
}

function openCreateSource() {
  editingSourceId.value = null
  sourceForm.name = ''
  sourceForm.base_url = ''
  sourceForm.admin_key = ''
  sourceForm.enabled = true
  sourceForm.notes = ''
  sourceDialogVisible.value = true
}

function openEditSource(row: AccountSyncSource) {
  editingSourceId.value = row.id
  sourceForm.name = row.name
  sourceForm.base_url = row.base_url
  sourceForm.admin_key = ''
  sourceForm.enabled = row.enabled
  sourceForm.notes = row.notes || ''
  sourceDialogVisible.value = true
}

async function submitSource() {
  if (!sourceForm.name.trim() || !sourceForm.base_url.trim()) {
    ElMessage.warning('请先填写来源名称和来源地址')
    return
  }
  if (!editingSourceId.value && !sourceForm.admin_key.trim()) {
    ElMessage.warning('新建来源时必须填写 Admin Key')
    return
  }

  sourceSubmitting.value = true
  try {
    const body = {
      name: sourceForm.name.trim(),
      base_url: sourceForm.base_url.trim(),
      admin_key: sourceForm.admin_key.trim() || undefined,
      enabled: sourceForm.enabled,
      notes: sourceForm.notes.trim(),
    }
    if (editingSourceId.value) {
      await accountSyncApi.updateAccountSyncSource(editingSourceId.value, body)
      ElMessage.success('来源已更新')
    } else {
      await accountSyncApi.createAccountSyncSource(body)
      ElMessage.success('来源已创建')
    }
    sourceDialogVisible.value = false
    await loadSources()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存来源失败')
  } finally {
    sourceSubmitting.value = false
  }
}

async function removeSource(row: AccountSyncSource) {
  try {
    await ElMessageBox.confirm(`确认删除来源「${row.name}」?`, '删除来源', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch { return }

  try {
    await accountSyncApi.deleteAccountSyncSource(row.id)
    ElMessage.success('来源已删除')
    await loadSources()
  } catch (e: any) {
    ElMessage.error(e?.message || '删除来源失败')
  }
}

async function loadPreview() {
  if (!previewSourceId.value) {
    ElMessage.warning('请先选择一个同步来源')
    return
  }
  previewLoading.value = true
  try {
    const payload = await accountSyncApi.previewAccountSync({
      sync_source_id: previewSourceId.value,
      page: previewPage.value,
      page_size: previewPageSize.value,
      keyword: previewKeyword.value.trim() || undefined,
    })
    previewRows.value = payload.list || []
    previewTotal.value = payload.total || 0
    selectedPreviewIds.value = []
  } catch (e: any) {
    ElMessage.error(e?.message || '加载同步预览失败')
  } finally {
    previewLoading.value = false
  }
}

async function onPreviewSearch() {
  previewPage.value = 1
  await loadPreview()
}

async function onPreviewSourceChange() {
  previewPage.value = 1
  await loadPreview()
}

async function onPreviewPageChange(page: number) {
  previewPage.value = page
  await loadPreview()
}

async function onPreviewPageSizeChange(size: number) {
  previewPageSize.value = size
  previewPage.value = 1
  await loadPreview()
}

function onPreviewSelectionChange(rows: AccountSyncPreviewItem[]) {
  selectedPreviewIds.value = rows.map((item) => item.remote.id)
}

async function importSelectedPreview() {
  if (!previewSourceId.value || selectedPreviewIds.value.length === 0) {
    ElMessage.warning('请先勾选要导入的上游账号')
    return
  }
  applyingPreview.value = true
  try {
    const result = await accountSyncApi.applyAccountSync({
      sync_source_id: previewSourceId.value,
      account_ids: selectedPreviewIds.value,
    })
    ElMessage.success(`同步完成: 新增 ${result.created} / 更新 ${result.updated} / 跳过 ${result.skipped}`)
    await Promise.all([loadPreview(), loadSyncedAccounts()])
    activeTab.value = 'accounts'
  } catch (e: any) {
    ElMessage.error(e?.message || '导入同步账号失败')
  } finally {
    applyingPreview.value = false
  }
}

async function loadSyncedAccounts() {
  syncedLoading.value = true
  try {
    const payload = await accountSyncApi.listSyncedAccounts({
      sync_source_id: syncedSourceId.value,
      keyword: syncedKeyword.value.trim() || undefined,
      page: syncedPage.value,
      page_size: syncedPageSize.value,
    })
    syncedRows.value = payload.list || []
    syncedTotal.value = payload.total || 0
  } catch (e: any) {
    ElMessage.error(e?.message || '加载同步账号失败')
  } finally {
    syncedLoading.value = false
  }
}

async function onSyncedSearch() {
  syncedPage.value = 1
  await loadSyncedAccounts()
}

async function onSyncedSourceChange() {
  syncedPage.value = 1
  await loadSyncedAccounts()
}

async function onSyncedPageChange(page: number) {
  syncedPage.value = page
  await loadSyncedAccounts()
}

async function onSyncedPageSizeChange(size: number) {
  syncedPageSize.value = size
  syncedPage.value = 1
  await loadSyncedAccounts()
}

async function onResyncAccount(row: Account) {
  syncingAccountIds.value.add(row.id)
  try {
    await accountSyncApi.resyncSyncedAccount(row.id)
    ElMessage.success('账号已重新同步')
    await loadSyncedAccounts()
  } catch (e: any) {
    ElMessage.error(e?.message || '重新同步失败')
  } finally {
    syncingAccountIds.value.delete(row.id)
  }
}

async function onToggleAutoSync(row: Account, value: boolean | string | number) {
  try {
    await accountSyncApi.updateSyncedAccountAutoSync(row.id, !!value)
    ElMessage.success('自动同步已更新')
    await loadSyncedAccounts()
  } catch (e: any) {
    row.auto_sync_enabled = !value
    ElMessage.error(e?.message || '更新自动同步失败')
  }
}

onMounted(async () => {
  await loadSources()
  await loadSyncedAccounts()
})
</script>

<template>
  <div class="page-container">
    <div class="card-block hdr">
      <div class="flex-between">
        <div>
          <h2 class="page-title">来源同步</h2>
          <div class="page-sub">
            使用 sub2api/admin 协议通过 x-api-key 拉取来源站点账户，并在当前系统完成预览、导入、重同步和自动同步。
          </div>
        </div>
        <div class="actions">
          <el-button @click="router.push('/admin/accounts')">返回账号池</el-button>
          <el-button type="primary" @click="openCreateSource">新增来源</el-button>
        </div>
      </div>
    </div>

    <div class="card-block">
      <el-tabs v-model="activeTab" class="sync-tabs">
        <el-tab-pane label="来源配置" name="sources">
          <el-table v-loading="sourcesLoading" :data="sources" stripe row-key="id">
            <el-table-column label="来源" min-width="260">
              <template #default="{ row }">
                <div>
                  <b>{{ row.name }}</b>
                  <div class="muted">{{ row.protocol }} · {{ row.base_url }}{{ row.base_path }}</div>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="120">
              <template #default="{ row }">
                <el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '关闭' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="Admin Key" width="120">
              <template #default="{ row }">
                <el-tag :type="row.has_admin_key ? 'success' : 'warning'">{{ row.has_admin_key ? '已配置' : '未配置' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">{{ row.notes || '-' }}</template>
            </el-table-column>
            <el-table-column label="操作" width="180" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" @click="openEditSource(row)">编辑</el-button>
                <el-button link type="danger" @click="removeSource(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane label="远端预览与导入" name="preview">
          <div class="panel-toolbar">
            <el-select
              v-model="previewSourceId"
              placeholder="选择来源"
              style="width: 260px"
              @change="onPreviewSourceChange"
            >
              <el-option v-for="row in sources" :key="row.id" :label="row.name" :value="row.id" />
            </el-select>
            <el-input
              v-model="previewKeyword"
              placeholder="名称 / 邮箱 / 备注"
              clearable
              style="width: 260px"
              @keyup.enter="onPreviewSearch"
            />
            <el-button type="primary" @click="onPreviewSearch">获取预览</el-button>
            <el-button
              :disabled="selectedPreviewIds.length === 0"
              :loading="applyingPreview"
              @click="importSelectedPreview"
            >
              导入选中 ({{ selectedPreviewIds.length }})
            </el-button>
          </div>

          <el-table
            v-loading="previewLoading"
            :data="previewRows"
            row-key="remote.id"
            stripe
            @selection-change="onPreviewSelectionChange"
          >
            <el-table-column
              type="selection"
              width="48"
              :selectable="(row: AccountSyncPreviewItem) => row.status === 'new' || row.status === 'linked'"
            />
            <el-table-column label="上游账号" min-width="260">
              <template #default="{ row }">
                <div>
                  <b>{{ previewEmail(row) }}</b>
                  <div class="muted">
                    #{{ row.remote.id }} · {{ previewDisplayName(row) }} · {{ previewPlanType(row) }} / {{ row.remote.type || '-' }}
                  </div>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="140">
              <template #default="{ row }">
                <el-tag :type="previewStatusType(row.status)">{{ previewStatusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="本地映射" min-width="180">
              <template #default="{ row }">
                <span v-if="row.local_account_id">#{{ row.local_account_id }} {{ row.local_email || '' }}</span>
                <span v-else>-</span>
              </template>
            </el-table-column>
            <el-table-column label="凭证" width="120">
              <template #default="{ row }">
                <span>{{ previewHasAccessToken(row) ? 'AT' : '-' }} / {{ previewHasRT(row) ? 'RT' : '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column label="AT 过期" min-width="180">
              <template #default="{ row }">{{ previewExpiresAt(row) }}</template>
            </el-table-column>
            <el-table-column label="导入提示" min-width="220">
              <template #default="{ row }">
                <span v-if="row.status === 'missing_access_token'" class="muted">上游未返回 access_token，不能导入</span>
                <span v-else-if="row.status === 'missing_email'" class="muted">上游未返回 credentials.email，不能导入</span>
                <span v-else-if="row.status === 'email_conflict'" class="muted">本地已有同邮箱账号，已跳过</span>
                <span v-else>-</span>
              </template>
            </el-table-column>
          </el-table>
          <div class="panel-pager">
            <el-pagination
              background
              :total="previewTotal"
              :current-page="previewPage"
              :page-size="previewPageSize"
              :page-sizes="[20, 50, 100, 200]"
              layout="total, sizes, prev, pager, next"
              @current-change="onPreviewPageChange"
              @size-change="onPreviewPageSizeChange"
            />
          </div>
        </el-tab-pane>

        <el-tab-pane label="已同步账号" name="accounts">
          <div class="panel-toolbar">
            <el-select
              v-model="syncedSourceId"
              clearable
              placeholder="按来源筛选"
              style="width: 260px"
              @change="onSyncedSourceChange"
            >
              <el-option v-for="row in sources" :key="row.id" :label="row.name" :value="row.id" />
            </el-select>
            <el-input
              v-model="syncedKeyword"
              placeholder="邮箱 / 来源关键词"
              clearable
              style="width: 260px"
              @keyup.enter="onSyncedSearch"
            />
            <el-button type="primary" @click="onSyncedSearch">查询</el-button>
          </div>

          <el-table v-loading="syncedLoading" :data="syncedRows" stripe row-key="id">
            <el-table-column label="账号" min-width="240">
              <template #default="{ row }">
                <div>
                  <b>{{ row.email }}</b>
                  <div class="muted">#{{ row.id }} · {{ sourceLabel(row) }}</div>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag>{{ row.status }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="凭证" width="110">
              <template #default="{ row }">
                <span>{{ row.has_rt ? 'RT' : '-' }} / {{ row.has_st ? 'ST' : '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column label="最近来源同步" min-width="180">
              <template #default="{ row }">{{ fmtTime(row.last_source_sync_at) }}</template>
            </el-table-column>
            <el-table-column label="同步错误" min-width="220" show-overflow-tooltip>
              <template #default="{ row }">{{ row.last_source_sync_error || '-' }}</template>
            </el-table-column>
            <el-table-column label="自动同步" width="120">
              <template #default="{ row }">
                <el-switch
                  :model-value="!!row.auto_sync_enabled"
                  @change="(value) => onToggleAutoSync(row, value)"
                />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="180" fixed="right">
              <template #default="{ row }">
                <el-button
                  link
                  type="primary"
                  :loading="syncingAccountIds.has(row.id)"
                  @click="onResyncAccount(row)"
                >
                  重新同步
                </el-button>
                <el-button link type="primary" @click="router.push('/admin/accounts')">查看账号池</el-button>
              </template>
            </el-table-column>
          </el-table>
          <div class="panel-pager">
            <el-pagination
              background
              :total="syncedTotal"
              :current-page="syncedPage"
              :page-size="syncedPageSize"
              :page-sizes="[20, 50, 100, 200]"
              layout="total, sizes, prev, pager, next"
              @current-change="onSyncedPageChange"
              @size-change="onSyncedPageSizeChange"
            />
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>

    <el-dialog v-model="sourceDialogVisible" :title="editingSourceId ? '编辑来源' : '新增来源'" width="520px">
      <el-form label-width="110px">
        <el-form-item label="来源名称">
          <el-input v-model="sourceForm.name" placeholder="例如：华东主站" />
        </el-form-item>
        <el-form-item label="来源地址">
          <el-input v-model="sourceForm.base_url" placeholder="https://token.brioi.com" />
        </el-form-item>
        <el-form-item :label="editingSourceId ? 'Admin Key(留空不改)' : 'Admin Key'">
          <el-input v-model="sourceForm.admin_key" type="password" show-password placeholder="输入来源站点的 Admin Key" />
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="sourceForm.enabled" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="sourceForm.notes" type="textarea" :rows="3" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="sourceDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="sourceSubmitting" @click="submitSource">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped lang="scss">
.sync-tabs :deep(.el-tabs__header) {
  margin-bottom: 18px;
}

.panel-toolbar {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.panel-pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
