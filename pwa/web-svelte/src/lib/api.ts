import type {
  Connector,
  ConnectorPreview,
  FeatureFlags,
  TemplateDoc,
  ValidationIssue,
} from './types'
import { exportDoc, validateDoc } from './core'
import { getPreview } from './dataset'

const sampleConnector: Connector = {
  id: 'local_sample',
  name: 'Local sample data',
  kind: 'local',
  hasSecret: false,
  queryLimit: 20,
  timeoutSeconds: 0,
  status: 'active',
  schemaDrift: false,
  fieldMap: {},
  createdAt: new Date(0).toISOString(),
  updatedAt: new Date(0).toISOString(),
}

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

function fileToDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

export const api = {
  async validateTemplate(
    _templateId: string,
    content: unknown,
    data: Record<string, unknown> | null = null,
    index = 0,
  ): Promise<{ issues: ValidationIssue[] }> {
    return { issues: await validateDoc(content as TemplateDoc, data, index) }
  },

  async exportMedia(
    _templateId: string,
    content: unknown,
    data: Record<string, unknown> | null,
    format: string,
    index = 0,
    _dpi = 0,
  ): Promise<{ blob: Blob; filename: string }> {
    return exportDoc(content as TemplateDoc, data, format, index)
  },

  async listFonts(): Promise<{ items: string[]; custom?: { name: string; url: string }[] }> {
    return { items: ['Noto Sans', 'Liberation Sans', 'Arial', 'OpenMono Nerd'], custom: [] }
  },

  async uploadFont(file: File): Promise<{ name: string }> {
    return { name: file.name }
  },

  async deleteFont(_name: string): Promise<void> {},

  async listConnectors(): Promise<{ items: Connector[] }> {
    return { items: [sampleConnector] }
  },

  async previewSavedConnector(_id: string, _body: Record<string, unknown>): Promise<ConnectorPreview> {
    return getPreview()
  },

  async uploadTemplateAsset(_templateId: string, file: File): Promise<{ url: string; assetId: string }> {
    return {
      url: await fileToDataURL(file),
      assetId: `local_${Date.now().toString(36)}`,
    }
  },

  async getFeatures(): Promise<FeatureFlags> {
    return { sidecarPrintEnabled: false }
  },
}
