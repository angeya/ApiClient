<script setup lang="ts">
import { ref, computed, nextTick } from 'vue'
import { ElMessage } from 'element-plus/es/components/message/index'
import { useWorkspaceStore } from '../stores/workspace'
import { api } from '../services/api'
import { previewSwaggerFile, importSwaggerFile } from '../utils/swagger-import'
import type { SwaggerPreview, SwaggerImportResult } from '../utils/swagger-import'
import { formatBytes } from '../utils/helpers'

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const workspace = useWorkspaceStore()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const step = ref<'select' | 'parsing' | 'confirm' | 'importing' | 'done'>('select')
const selectedMethod = ref('swagger30')
const progress = ref({ current: 0, total: 0, percent: 0 })
const result = ref<SwaggerImportResult>({ success: 0, failed: 0, errors: [], cancelled: false })
const importFileName = ref('')
const selectedFilePath = ref('')
const summary = ref<SwaggerPreview | null>(null)

function reset() {
  step.value = 'select'
  selectedMethod.value = 'swagger30'
  progress.value = { current: 0, total: 0, percent: 0 }
  result.value = { success: 0, failed: 0, errors: [], cancelled: false }
  importFileName.value = ''
  selectedFilePath.value = ''
  summary.value = null
}

function handleClose() {
  if (step.value === 'parsing' || step.value === 'importing') return
  visible.value = false
  setTimeout(reset, 200)
}

async function triggerFileSelect() {
  if (selectedMethod.value !== 'swagger30') {
    ElMessage.warning('请选择导入方式')
    return
  }
  try {
    const filePath = await api.pickFile()
    if (filePath) await handleFile(filePath)
  } catch (err) {
    ElMessage.error(`选择文件失败: ${err}`)
  }
}

/** 选择文件后仅在 Go 侧解析统计，展示确认信息，不立即写入工作区 */
async function handleFile(filePath: string) {
  selectedFilePath.value = filePath
  importFileName.value = filePath.split(/[\\/]/).pop() || filePath
  step.value = 'parsing'
  await nextTick()
  try {
    const preview = await previewSwaggerFile(filePath)
    if (preview.total === 0) {
      ElMessage.warning('未检测到可导入的接口定义')
      step.value = 'select'
      return
    }
    summary.value = preview
    step.value = 'confirm'
  } catch (err) {
    ElMessage.error(`解析失败: ${err instanceof Error ? err.message : String(err)}`)
    step.value = 'select'
  }
}

function cancelPreview() {
  selectedFilePath.value = ''
  summary.value = null
  importFileName.value = ''
  step.value = 'select'
}

async function confirmImport() {
  step.value = 'importing'
  progress.value = { current: 0, total: summary.value?.total || 1, percent: 0 }

  try {
    result.value = await importSwaggerFile(selectedFilePath.value, {
      onProgress: (current, total) => {
        progress.value.current = current
        progress.value.total = total
        progress.value.percent = total > 0 ? Math.round((current / total) * 100) : 0
      },
    })
    await workspace.reloadTree()
    step.value = 'done'
  } catch (err) {
    result.value.errors.push(err instanceof Error ? err.message : String(err))
    step.value = 'done'
  }
}

function closeResult() {
  visible.value = false
  setTimeout(reset, 200)
}
</script>

<template>
  <div>
    <!-- Full-screen overlay during parse / import -->
    <div v-if="step === 'parsing' || step === 'importing'" class="import-overlay">
      <div class="import-overlay-content">
        <div class="importing-title">
          <el-icon :size="28" class="spin-icon"><Loading /></el-icon>
          <span>{{ step === 'parsing' ? '正在解析文件...' : '正在导入...' }}</span>
        </div>
        <div class="file-name">{{ importFileName }}</div>
        <el-progress
          v-if="step === 'importing'"
          :percentage="progress.percent"
          :stroke-width="12"
          :show-text="true"
          class="import-progress"
        />
        <div v-if="step === 'importing'" class="progress-detail">
          {{ progress.current }} / {{ progress.total }}
        </div>
      </div>
    </div>

    <el-dialog
      v-model="visible"
      title="导入接口"
      width="520px"
      class="app-dialog-center"
      :close-on-click-modal="step !== 'parsing' && step !== 'importing'"
      :close-on-press-escape="step !== 'parsing' && step !== 'importing'"
      :show-close="step !== 'parsing' && step !== 'importing'"
      @close="handleClose"
    >
      <!-- Step: Select method -->
      <div v-if="step === 'select'" class="select-step">
        <div class="method-list">
          <div
            class="method-card"
            :class="{ active: selectedMethod === 'swagger30' }"
            @click="selectedMethod = 'swagger30'"
          >
            <el-icon :size="28" class="method-icon"><Document /></el-icon>
            <div class="method-info">
              <div class="method-name">Swagger 3.0</div>
              <div class="method-desc">从 OpenAPI 3.0 JSON 文件导入接口定义</div>
            </div>
            <el-icon v-if="selectedMethod === 'swagger30'" class="check-icon"><Check /></el-icon>
          </div>
        </div>

        <div class="select-actions">
          <el-button type="primary" @click="triggerFileSelect">
            <el-icon class="btn-icon"><Upload /></el-icon>
            选择文件
          </el-button>
        </div>
      </div>

      <!-- Step: Confirm preview -->
      <div v-else-if="step === 'confirm' && summary" class="confirm-step">
        <div class="confirm-title">已解析文件，是否确认导入？</div>

        <div class="summary-card">
          <div class="summary-row">
            <span class="summary-label">文件名</span>
            <span class="summary-value" :title="summary.fileName">{{ summary.fileName }}</span>
          </div>
          <div class="summary-row">
            <span class="summary-label">文件大小</span>
            <span class="summary-value">{{ formatBytes(summary.fileSize) }}</span>
          </div>
          <div v-if="summary.title" class="summary-row">
            <span class="summary-label">文档标题</span>
            <span class="summary-value">{{ summary.title }}<span v-if="summary.version" class="summary-version"> ({{ summary.version }})</span></span>
          </div>
          <div v-if="summary.baseUrl" class="summary-row">
            <span class="summary-label">服务地址</span>
            <span class="summary-value summary-ellipsis" :title="summary.baseUrl">{{ summary.baseUrl }}</span>
          </div>
          <div class="summary-row">
            <span class="summary-label">接口总数</span>
            <span class="summary-value summary-count">{{ summary.total }} 个</span>
          </div>
          <div class="summary-row">
            <span class="summary-label">分组目录</span>
            <span class="summary-value">{{ summary.folderCount }} 个</span>
          </div>
        </div>

        <div class="method-breakdown">
          <span
            v-for="(count, method) in summary.methodCounts"
            :key="method"
            class="method-chip"
          >{{ method }} {{ count }}</span>
        </div>

        <div v-if="summary.warnings.length > 0" class="parse-warning">
          有 {{ summary.warnings.length }} 条接口解析告警，将跳过这些接口。
        </div>

        <div class="confirm-actions">
          <el-button @click="cancelPreview">重新选择</el-button>
          <el-button type="primary" @click="confirmImport">确认导入</el-button>
        </div>
      </div>

      <!-- Step: Done -->
      <div v-else-if="step === 'done'" class="done-step">
        <div class="result-header">
          <el-icon :size="36" class="result-icon" :class="result.failed > 0 ? 'warning' : 'success'">
            <CircleCheck v-if="result.failed === 0 && !result.cancelled" />
            <WarningFilled v-else />
          </el-icon>
          <div class="result-title">
            {{ result.cancelled ? '导入已取消' : result.failed > 0 ? '导入完成（存在失败）' : '导入成功' }}
          </div>
        </div>

        <div class="result-stats">
          <div class="stat-item success">
            <span class="stat-label">成功</span>
            <span class="stat-value">{{ result.success }}</span>
          </div>
          <div class="stat-item failed">
            <span class="stat-label">失败</span>
            <span class="stat-value">{{ result.failed }}</span>
          </div>
        </div>

        <div v-if="result.errors.length > 0" class="error-list">
          <div class="error-title">失败详情（{{ result.errors.length }} 条）</div>
          <div class="error-scroll">
            <div v-for="(err, idx) in result.errors" :key="idx" class="error-item">
              {{ err }}
            </div>
          </div>
        </div>

        <div class="done-actions">
          <el-button type="primary" @click="closeResult">关闭</el-button>
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<style scoped>
.select-step {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.method-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.method-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  border-radius: 8px;
  border: 1px solid var(--app-border);
  background-color: var(--app-bg-secondary);
  cursor: pointer;
  transition: all 0.15s ease;
}

.method-card:hover {
  border-color: var(--app-accent);
}

.method-card.active {
  border-color: var(--app-accent);
  background-color: var(--app-bg-tertiary);
}

.method-icon {
  color: var(--app-accent);
  flex-shrink: 0;
}

.method-info {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.method-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.method-desc {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.check-icon {
  color: var(--app-accent);
  flex-shrink: 0;
}

.select-actions {
  display: flex;
  justify-content: flex-end;
  padding-top: 4px;
}

.btn-icon {
  margin-right: 4px;
}

/* Confirm step */
.confirm-step {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.confirm-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.summary-card {
  border: 1px solid var(--app-border);
  border-radius: 8px;
  background-color: var(--app-bg-secondary);
  padding: 10px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.summary-row {
  display: flex;
  align-items: baseline;
  gap: 12px;
  font-size: 12px;
}

.summary-label {
  width: 64px;
  flex-shrink: 0;
  color: var(--app-text-secondary);
}

.summary-value {
  flex: 1;
  color: var(--app-text);
  word-break: break-all;
}

.summary-version {
  color: var(--app-text-secondary);
}

.summary-ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.summary-count {
  font-weight: 600;
  color: var(--app-accent);
}

.method-breakdown {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.method-chip {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 4px;
  border: 1px solid var(--app-border);
  background-color: var(--app-bg-tertiary);
  color: var(--app-text-secondary);
}

.parse-warning {
  font-size: 12px;
  color: var(--app-warning, #e6a23c);
}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 4px;
}

/* Full-screen import overlay */
.import-overlay {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  background-color: var(--app-bg-overlay);
}

.import-overlay-content {
  width: 420px;
  max-width: 90vw;
  padding: 28px 32px;
  border-radius: 10px;
  background-color: var(--app-bg);
  border: 1px solid var(--app-border);
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.3);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}

.importing-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  color: var(--app-text);
}

.spin-icon {
  animation: spin 1s linear infinite;
  color: var(--app-accent);
}

@keyframes spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.file-name {
  font-size: 12px;
  color: var(--app-text-secondary);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.import-progress {
  width: 100%;
}

.progress-detail {
  font-size: 12px;
  color: var(--app-text-secondary);
}

/* Done step */
.done-step {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 4px 0;
}

.result-header {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.result-icon.success {
  color: var(--app-success);
}

.result-icon.warning {
  color: var(--app-warning);
}

.result-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--app-text);
}

.result-stats {
  display: flex;
  justify-content: center;
  gap: 32px;
}

.stat-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

.stat-item.success .stat-value {
  color: var(--app-success);
}

.stat-item.failed .stat-value {
  color: var(--app-danger);
}

.stat-label {
  font-size: 12px;
  color: var(--app-text-secondary);
}

.stat-value {
  font-size: 22px;
  font-weight: 700;
}

.error-list {
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background-color: var(--app-bg-secondary);
  overflow: hidden;
}

.error-title {
  padding: 8px 12px;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text-secondary);
  border-bottom: 1px solid var(--app-border);
  background-color: var(--app-bg-tertiary);
}

.error-scroll {
  max-height: 140px;
  overflow-y: auto;
  padding: 8px 12px;
}

.error-item {
  font-size: 12px;
  color: var(--app-danger);
  line-height: 1.6;
  word-break: break-word;
}

.error-item + .error-item {
  margin-top: 4px;
}

.done-actions {
  display: flex;
  justify-content: center;
  padding-top: 4px;
}
</style>
