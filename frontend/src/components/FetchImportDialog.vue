<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { ElMessage } from 'element-plus/es/components/message/index'
import { api } from '../services/api'
import { useWorkspaceStore } from '../stores/workspace'
import { guessNameFromUrl } from '../utils/helpers'
import type { FormField, Request } from '../types'

const props = defineProps<{ modelValue: boolean; initialCode?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const workspace = useWorkspaceStore()
const code = ref('')
const loading = ref(false)

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

watch(visible, (v) => {
  if (v) {
    code.value = props.initialCode || ''
  }
})

function guessNameFromUrlLocal(url: string): string {
  return guessNameFromUrl(url) || '未命名'
}

async function parse() {
  if (!code.value.trim()) return
  loading.value = true
  try {
    const result = await api.parseFetch(code.value)
    const name = guessNameFromUrlLocal(result.url)
    const headers = Object.entries(result.headers || {}).map(([key, value]) => ({
      key,
      value,
      enabled: true,
      description: '',
    }))
    const query = (result.query || []).map((p) => ({
      key: p.key,
      value: p.value,
      enabled: true,
      description: '',
    }))
    await workspace.createRequest('', name, 'http')
    const tab = workspace.activeTab
    if (tab) {
      workspace.updateDraft(tab.rel, {
        name,
        url: result.url,
        method: result.method,
        headers,
        query,
        ...inferBody(code.value, result.headers || {}, result.body || ''),
      })
    }
    ElMessage.success('导入成功')
    visible.value = false
  } catch (err) {
    ElMessage.error(`解析失败: ${err}`)
  } finally {
    loading.value = false
  }
}

type BodyInfo = Pick<Request, 'bodyType' | 'body' | 'formData'>

function headerValue(headers: Record<string, string>, name: string): string {
  const target = name.toLowerCase()
  for (const [key, value] of Object.entries(headers || {})) {
    if (key.trim().toLowerCase() === target) return value
  }
  return ''
}

function isJson(text: string): boolean {
  try {
    JSON.parse(text)
    return true
  } catch {
    return false
  }
}

function makeField(key: string, value: string, type: FormField['type'] = 'text'): FormField {
  return { key, value, type, enabled: true, description: '' }
}

/** 还原 FormData / URLSearchParams 的 append 调用；未加引号的值按文件字段处理 */
function parseAppendFields(code: string): FormField[] {
  const fields: FormField[] = []
  const re = /\.append\(\s*(['"`])([^'"`]+)\1\s*,\s*(?:(['"`])([\s\S]*?)\3|([A-Za-z_$][\w$.[\]]*))\s*\)/g
  let match: RegExpExecArray | null
  while ((match = re.exec(code)) !== null) {
    const isFile = match[3] === undefined
    fields.push(makeField(match[2], isFile ? match[5] : match[4], isFile ? 'file' : 'text'))
  }
  return fields
}

function parseUrlEncoded(body: string, code: string): FormField[] {
  const fields: FormField[] = []
  if (body) {
    const params = new URLSearchParams(body)
    params.forEach((value, key) => {
      fields.push(makeField(key, value))
    })
  }
  if (fields.length === 0) {
    fields.push(...parseAppendFields(code).filter((f) => f.type === 'text'))
  }
  return fields
}

/** 优先按 fetch 的 Content-Type 还原表单类型，无法判断时再按 body 内容猜测 */
function inferBody(code: string, headers: Record<string, string>, rawBody: string): BodyInfo {
  const contentType = headerValue(headers, 'content-type').toLowerCase()
  const body = rawBody || ''

  if (contentType.includes('application/x-www-form-urlencoded')) {
    return { bodyType: 'x-www-form-urlencoded', body: '', formData: parseUrlEncoded(body, code) }
  }
  if (contentType.includes('multipart/form-data')) {
    return { bodyType: 'form-data', body: '', formData: parseAppendFields(code) }
  }
  if (!body.trim()) return { bodyType: 'none', body: '', formData: [] }

  if (contentType.includes('json')) {
    return isJson(body)
      ? { bodyType: 'json', body, formData: [] }
      : { bodyType: 'text', body, formData: [] }
  }
  if (contentType.includes('text/')) return { bodyType: 'text', body, formData: [] }
  if (isJson(body)) return { bodyType: 'json', body, formData: [] }
  if (body.includes('=') && !body.includes('\n')) {
    return { bodyType: 'x-www-form-urlencoded', body: '', formData: parseUrlEncoded(body, code) }
  }
  return { bodyType: 'text', body, formData: [] }
}
</script>

<template>
  <el-dialog v-model="visible" title="从 Fetch API 导入" width="680px" class="app-dialog-center">
    <el-input
      v-model="code"
      type="textarea"
      :rows="12"
      placeholder="粘贴 fetch(...) 代码"
    />
    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="loading" @click="parse">导入</el-button>
    </template>
  </el-dialog>
</template>

<style scoped></style>
