import type { EditorDoc, TemplateDoc, ValidationIssue } from './types'
import { listCustomFonts } from './fonts'

type SldWasm = {
  validate: (template: string, data: string, index: number) => string
  export: (template: string, data: string, format: string, index: number) => string
  registerFont: (family: string, style: string, data: Uint8Array) => string
  renderPNG: (template: string, data: string, index: number) => string
  applyFormats: (formats: string, rows: string) => string
}

const BASE_URL = ((import.meta as unknown as { env?: { BASE_URL?: string } }).env?.BASE_URL || '/').replace(/\/?$/, '/')

let corePromise: Promise<SldWasm> | null = null
const loadedFontKeys = new Set<string>()
let fontManifest: FontManifest | null = null

interface FontEntry {
  family: string
  style: string
  file: string
  cjk?: boolean
  lazy?: boolean
  browserFile?: string
}

const FONT_ALIASES: Record<string, string[]> = {
  'Liberation Sans': ['Arial'],
  'Noto Sans': ['Inter'],
}

interface FontManifest {
  fonts: FontEntry[]
}

const FALLBACK_FONTS: FontManifest = {
  fonts: [
    { family: 'Noto Sans', style: 'regular', file: 'NotoSans-Regular.ttf', cjk: false },
    { family: 'Noto Sans', style: 'bold', file: 'NotoSans-Bold.ttf', cjk: false },
    { family: 'Noto Sans', style: 'italic', file: 'NotoSans-Italic.ttf', cjk: false },
    { family: 'Noto Sans', style: 'boldItalic', file: 'NotoSans-BoldItalic.ttf', cjk: false },
    { family: 'Noto Sans KR', style: 'regular', file: 'NotoSansKR-Regular.otf', cjk: true },
    { family: 'Noto Sans KR', style: 'bold', file: 'NotoSansKR-Bold.otf', cjk: true },
  ],
}

function loadScript(src: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(`script[src="${src}"]`)
    if (existing) {
      resolve()
      return
    }
    const script = document.createElement('script')
    script.src = src
    script.onload = () => resolve()
    script.onerror = () => reject(new Error(`cannot load ${src}`))
    document.head.append(script)
  })
}

export async function ensureCore(): Promise<SldWasm> {
  if (corePromise) return corePromise
  corePromise = (async () => {
    await loadScript(`${BASE_URL}wasm/wasm_exec.js`)
    const Go = (globalThis as unknown as { Go?: new () => unknown }).Go
    if (!Go) throw new Error('wasm_exec.js did not define Go')
    const go = new Go() as { importObject: WebAssembly.Imports; run: (instance: WebAssembly.Instance) => Promise<void> }
    const response = await fetch(`${BASE_URL}wasm/sld.wasm`)
    if (!response.ok) throw new Error(`cannot load sld.wasm (HTTP ${response.status})`)
    const bytes = await response.arrayBuffer()
    const result = await WebAssembly.instantiate(bytes, go.importObject)
    void go.run(result.instance)
    const started = Date.now()
    while (!(globalThis as { sldWasmReady?: boolean }).sldWasmReady) {
      if (Date.now() - started > 20000) throw new Error('WASM core did not become ready')
      await new Promise((resolve) => setTimeout(resolve, 40))
    }
    return (globalThis as unknown as { sldWasm: SldWasm }).sldWasm
  })().catch((error) => {
    corePromise = null
    throw error
  })
  return corePromise
}

function hasCJK(value: unknown): boolean {
  return /[\u1100-\u11ff\u2e80-\u9fff\uac00-\ud7af\u3040-\u30ff\u3100-\u312f]/.test(JSON.stringify(value))
}

async function loadFontManifest(): Promise<FontManifest> {
  if (fontManifest) return fontManifest
  try {
    const response = await fetch(`${BASE_URL}fonts/manifest.json`)
    if (response.ok) {
      fontManifest = (await response.json()) as FontManifest
      return fontManifest
    }
  } catch {}
  fontManifest = FALLBACK_FONTS
  return fontManifest
}

function documentFontFamilies(doc: TemplateDoc | EditorDoc): Set<string> {
  const families = new Set<string>()
  const add = (value: unknown) => {
    if (typeof value === 'string' && value.trim()) families.add(value.trim().toLowerCase())
  }
  const scanElements = (elements: unknown) => {
    if (!Array.isArray(elements)) return
    for (const raw of elements) {
      const element = raw as {
        style?: { fontFamily?: unknown }
        runs?: Array<{ fontFamily?: unknown }>
        table?: { rows?: Array<{ cells?: Array<{ fontFamily?: unknown; runs?: Array<{ fontFamily?: unknown }> }> }> }
      }
      add(element?.style?.fontFamily)
      for (const run of element?.runs || []) add(run?.fontFamily)
      for (const row of element?.table?.rows || []) {
        for (const cell of row?.cells || []) {
          add(cell?.fontFamily)
          for (const run of cell?.runs || []) add(run?.fontFamily)
        }
      }
    }
  }
  const pages = (doc as TemplateDoc).pages
  if (Array.isArray(pages)) {
    for (const page of pages) scanElements((page as { elements?: unknown }).elements)
  } else {
    scanElements((doc as EditorDoc).elements)
  }
  return families
}

async function ensureFonts(doc: TemplateDoc | EditorDoc): Promise<void> {
  const wasm = await ensureCore()
  const manifest = await loadFontManifest()
  const wantCJK = hasCJK(doc)
  const usedFamilies = documentFontFamilies(doc)
  const entries = manifest.fonts.filter((entry) =>
    (!entry.cjk || wantCJK) && (!entry.lazy || usedFamilies.has(entry.family.toLowerCase())))

  await Promise.all(
    entries.map(async (entry) => {
      const key = `${entry.family}|${entry.style}`
      if (loadedFontKeys.has(key)) return
      const response = await fetch(`${BASE_URL}fonts/${entry.file}`)
      if (!response.ok) throw new Error(`cannot load font ${entry.file}`)
      const bytes = new Uint8Array(await response.arrayBuffer())
      const families = [entry.family, ...(FONT_ALIASES[entry.family] || [])]
      for (const family of families) {
        const aliasKey = `${family}|${entry.style}`
        if (loadedFontKeys.has(aliasKey)) continue
        const result = JSON.parse(wasm.registerFont(family, entry.style, bytes)) as { ok: boolean; error?: string }
        if (!result.ok) throw new Error(result.error || `cannot register ${family} ${entry.file}`)
        loadedFontKeys.add(aliasKey)
      }
      loadedFontKeys.add(key)
    }),
  )
  try {
    const customFonts = await listCustomFonts()
    for (const font of customFonts) {
      const key = `custom:${font.id}`
      if (loadedFontKeys.has(key)) continue
      const result = JSON.parse(wasm.registerFont(font.family, 'regular', new Uint8Array(font.data))) as { ok: boolean; error?: string }
      if (!result.ok) continue
      loadedFontKeys.add(key)
    }
  } catch {
    // IndexedDB may be unavailable in private/incognito contexts; bundled fonts still work.
  }
}

export async function applyDataFormats(
  formats: Record<string, unknown>,
  rows: Record<string, unknown>[],
): Promise<Record<string, unknown>[]> {
  const wasm = await ensureCore()
  const result = JSON.parse(wasm.applyFormats(JSON.stringify(formats), JSON.stringify(rows))) as {
    ok: boolean
    error?: string
    rows?: Record<string, unknown>[]
  }
  if (!result.ok || !Array.isArray(result.rows)) throw new Error(result.error || 'format failed')
  return result.rows
}

export async function validateDoc(
  doc: TemplateDoc | EditorDoc,
  data: Record<string, unknown> | null,
  index = 0,
): Promise<ValidationIssue[]> {
  const wasm = await ensureCore()
  await ensureFonts(doc)
  const result = JSON.parse(wasm.validate(JSON.stringify(doc), JSON.stringify(data ?? {}), index)) as {
    ok: boolean
    error?: string
    issues?: ValidationIssue[]
  }
  if (!result.ok) throw new Error(result.error || 'validation failed')
  return result.issues || []
}

function safeName(value: string | undefined): string {
  return (
    String(value || 'label')
      .trim()
      .replace(/[^\w.-]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .toLowerCase() || 'label'
  )
}

function base64ToBlob(base64: string, mime: string): Blob {
  const binary = atob(base64)
  const bytes = new Uint8Array(binary.length)
  for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index)
  return new Blob([bytes], { type: mime })
}

export async function exportAllDocs(
  doc: TemplateDoc | EditorDoc,
  rows: Record<string, unknown>[],
  format: string,
  startIndex = 0,
  baseName = '',
): Promise<{ blob: Blob; filename: string }> {
  const wasm = await ensureCore()
  await ensureFonts(doc)
  const wasmAll = (globalThis as unknown as { sldWasm: SldWasm & { exportAll: (template: string, rows: string, format: string, index: number, baseName: string) => string } }).sldWasm
  const result = JSON.parse(
    wasmAll.exportAll(JSON.stringify(doc), JSON.stringify(rows), format, startIndex, baseName || doc.name || 'label'),
  ) as { ok: boolean; error?: string; base64?: string; ext?: string; mime?: string; count?: number }
  if (!result.ok || !result.base64) throw new Error(result.error || 'batch export failed')
  return {
    blob: base64ToBlob(result.base64, result.mime || 'application/octet-stream'),
    filename: `${safeName(doc.name)}-all.${result.ext || format}`,
  }
}

export async function exportDoc(
  doc: TemplateDoc | EditorDoc,
  data: Record<string, unknown> | null,
  format: string,
  index = 0,
): Promise<{ blob: Blob; filename: string }> {
  const wasm = await ensureCore()
  await ensureFonts(doc)
  const result = JSON.parse(wasm.export(JSON.stringify(doc), JSON.stringify(data ?? {}), format, index)) as {
    ok: boolean
    error?: string
    base64?: string
    ext?: string
    mime?: string
  }
  if (!result.ok || !result.base64) throw new Error(result.error || 'export failed')
  return {
    blob: base64ToBlob(result.base64, result.mime || 'application/octet-stream'),
    filename: `${safeName(doc.name)}.${result.ext || format}`,
  }
}


export interface ExportTemplatePagesOptions {
  pageIndices: number[]
  order: 'record' | 'page'
  startIndex: number
  baseName?: string
  filenameSuffix?: string
}

export async function exportTemplatePages(
  doc: TemplateDoc,
  rows: Record<string, unknown>[],
  format: string,
  options: ExportTemplatePagesOptions,
): Promise<{ blob: Blob; filename: string; ext: string; count: number }> {
  const wasm = await ensureCore()
  await ensureFonts(doc)
  const wasmMulti = globalThis as unknown as {
    sldWasm: SldWasm & { exportMulti: (template: string, rows: string, format: string, options: string) => string }
  }
  const result = JSON.parse(wasmMulti.sldWasm.exportMulti(
    JSON.stringify(doc),
    JSON.stringify(rows),
    format,
    JSON.stringify({
      pageIndices: options.pageIndices,
      order: options.order,
      startIndex: options.startIndex,
      baseName: options.baseName || doc.name || 'label',
    }),
  )) as { ok: boolean; error?: string; base64?: string; ext?: string; mime?: string; count?: number }
  if (!result.ok || !result.base64) throw new Error(result.error || 'multi-page export failed')
  const ext = result.ext || format
  const blob = base64ToBlob(result.base64, result.mime || 'application/octet-stream')
  const suffix = options.filenameSuffix || ''
  return {
    blob,
    filename: `${safeName(options.baseName || doc.name)}${suffix}.${ext}`,
    ext,
    count: Number(result.count) || rows.length,
  }
}
