import { api } from '../services/api'
import { EventsOn, EventsOff } from '../../wailsjs/runtime/runtime'
import type { models } from '../../wailsjs/go/models'

export interface SwaggerImportOptions {
  onProgress?: (current: number, total: number) => void
}

export interface SwaggerImportResult {
  success: number
  failed: number
  errors: string[]
  cancelled: boolean
}

export type SwaggerPreview = models.SwaggerPreview

/** 在 Go 侧解析并统计 OpenAPI 文件，避免大 JSON 进入 WebView2 的 JS 堆 */
export async function previewSwaggerFile(filePath: string): Promise<SwaggerPreview> {
  return api.parseSwaggerFile(filePath)
}

/** 在 Go 侧一次性完成解析与导入，进度通过 Wails 事件推送 */
export async function importSwaggerFile(
  filePath: string,
  options: SwaggerImportOptions = {}
): Promise<SwaggerImportResult> {
  options.onProgress?.(0, 1)
  const onProgressEvent = (current: number, total: number) => {
    options.onProgress?.(current, total)
  }
  EventsOn('swagger:import-progress', onProgressEvent)
  try {
    const result = await api.importSwaggerFile(filePath)
    return {
      success: result.success,
      failed: result.failed,
      errors: result.errors || [],
      cancelled: false,
    }
  } finally {
    EventsOff('swagger:import-progress')
  }
}
