<script lang="ts">
  import { onMount } from 'svelte'
  import * as XLSX from 'xlsx'
  import KonvaEditor from './components/KonvaEditor.svelte'
  import Icon from './components/Icon.svelte'
  import type { EditorDoc, TemplateDoc } from './lib/types'
  import { applyDataFormats, exportAllDocs, exportDoc, exportTemplatePages } from './lib/core'
  import { getRecord, getRows, setRows } from './lib/dataset'
  import { resolveCodePattern } from './lib/code'
  import { clearCustomFonts, listCustomFonts } from './lib/fonts'
  import { AccessPasswordRequiredError, readAccessTables } from './lib/access'
  import { joinTableLabel, joinTableRows, tableColumns, validateTableJoin, type TableJoinConfig, type TableJoinSpec } from './lib/tableJoin'
  import defaultTemplateJson from './lib/default-template.json'
  import { THEME_PROFILES, THEME_STORAGE_KEY, applyThemeProfile, loadThemeProfile, themeProfile, type ThemeId } from './lib/themes'
  import { BARCODE_DEFS, DEFAULT_BARCODE_IDS } from './lib/barcodes'
  import {
    MAX_PAGES,
    applyPageSettings,
    createBlankPage,
    duplicatePageData,
    editorDocForPage,
    effectivePageSettings,
    hasPageOverrides,
    mergePageEdit,
    normalizeTemplateDoc,
    pageLabel,
    pageOverrideLines,
    pageSettingsSnapshot,
  } from './lib/pages'

  interface PrinterProfile {
    id: string
    name: string
    protocol?: string
    language?: string
    mode?: string
    address?: string
    dpi?: number
    widthMm?: number
    heightMm?: number
    darkness?: number
    speed?: number
    offsetXMm?: number
    offsetYMm?: number
    mediaSensor?: string
    gapMm?: number
    default?: boolean
  }

  interface DataProfile {
    id: string
    name: string
    kind: 'sqlite' | 'sqlserver'
    path: string
    server: string
    database: string
    user: string
    encrypt: boolean
    query: string
    formats: string
  }

  interface DataFormatSpec {
    type?: string
    trim?: boolean
    case?: string
    prefix?: string
    suffix?: string
    decimals?: number
    thousands?: boolean
    dateInput?: string
    dateFormat?: string
    trueLabel?: string
    falseLabel?: string
  }

  interface BrowserPrintSettings {
    paper: string
    widthMm: number
    heightMm: number
    orientation: 'portrait' | 'landscape'
    dpi: number
    marginTopMm: number
    marginRightMm: number
    marginBottomMm: number
    marginLeftMm: number
  }

  interface TablerIcon {
    id: string
    category?: string
    tags?: string[]
    body: string
  }

  interface TablerCatalog {
    version: string
    outline: TablerIcon[]
    filled: TablerIcon[]
  }

  interface OpenMonoIcon {
    id: string
    name: string
    category: string
    code: string
    char: string
  }

  interface OpenMonoCharacter {
    code: string
    name: string
    block: string
    char: string
  }

  interface OpenMonoCatalog {
    version: string
    nerdFontsVersion: string
    categories: string[]
    icons: OpenMonoIcon[]
    characters: OpenMonoCharacter[]
  }

  const BROWSER_PAPER_SIZES: Record<string, { widthMm: number; heightMm: number }> = {
    A4: { widthMm: 210, heightMm: 297 },
    A5: { widthMm: 148, heightMm: 210 },
    Letter: { widthMm: 215.9, heightMm: 279.4 },
    '4x6': { widthMm: 101.6, heightMm: 152.4 },
  }

  function defaultBrowserPrintSettings(): BrowserPrintSettings {
    return {
      paper: 'A4', widthMm: 210, heightMm: 297, orientation: 'portrait', dpi: 300,
      marginTopMm: 0, marginRightMm: 0, marginBottomMm: 0, marginLeftMm: 0,
    }
  }

  function loadBrowserPrintSettings(): BrowserPrintSettings {
    try {
      const raw = localStorage.getItem('sld.browserPrint')
      if (!raw) return defaultBrowserPrintSettings()
      const parsed = JSON.parse(raw) as Partial<BrowserPrintSettings>
      return { ...defaultBrowserPrintSettings(), ...parsed }
    } catch {
      return defaultBrowserPrintSettings()
    }
  }

  const DATA_PROFILES_KEY = 'sld.dataProfiles'
  const LAST_DATA_PROFILE_KEY = 'sld.dataProfileId'

  function readDataProfiles(): DataProfile[] {
    try {
      const raw = localStorage.getItem(DATA_PROFILES_KEY)
      if (!raw) return []
      const parsed = JSON.parse(raw) as unknown
      if (!Array.isArray(parsed)) return []
      return parsed.filter((item): item is DataProfile => {
        if (!item || typeof item !== 'object') return false
        const profile = item as Partial<DataProfile>
        return typeof profile.id === 'string' && typeof profile.name === 'string' &&
          (profile.kind === 'sqlite' || profile.kind === 'sqlserver')
      })
    } catch {
      return []
    }
  }

  function parseDataFormatsOrNull(raw: string): Record<string, DataFormatSpec> | null {
    try {
      const parsed = JSON.parse(raw) as unknown
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed as Record<string, DataFormatSpec>
    } catch {}
    return null
  }

  function parseDataFormats(raw: string): Record<string, DataFormatSpec> {
    return parseDataFormatsOrNull(raw) || {}
  }

  function writeDataProfiles(profiles: DataProfile[]): void {
    try {
      localStorage.setItem(DATA_PROFILES_KEY, JSON.stringify(profiles))
    } catch {
      // Storage may be unavailable in private mode; profiles stay in memory.
    }
  }

  const MULTIPAGE_SETTING_KEY = 'sld.multiPage'
  function loadMultiPageSetting(): boolean {
    try {
      return typeof localStorage !== 'undefined' && localStorage.getItem(MULTIPAGE_SETTING_KEY) === '1'
    } catch {
      return false
    }
  }

  const BARCODE_SETTINGS_KEY = 'sld.enabledBarcodes'
  function loadEnabledBarcodes(): string[] {
    try {
      const raw = typeof localStorage !== 'undefined' ? localStorage.getItem(BARCODE_SETTINGS_KEY) : null
      if (raw) {
        const parsed = JSON.parse(raw) as unknown
        if (Array.isArray(parsed)) {
          const valid = new Set<string>(BARCODE_DEFS.map((def) => def.id))
          const list = parsed.filter((id): id is string => typeof id === 'string' && valid.has(id))
          if (list.length > 0) return list
        }
      }
    } catch {
      // localStorage can be unavailable in restricted browsers.
    }
    return [...DEFAULT_BARCODE_IDS]
  }

  function persistEnabledBarcodes(list: string[], message = ''): void {
    const valid = new Set<string>(BARCODE_DEFS.map((def) => def.id))
    const next = [...new Set(list.filter((id) => valid.has(id)))]
    if (next.length === 0) {
      status = 'Keep at least one barcode symbology enabled'
      return
    }
    enabledBarcodes = next
    try {
      localStorage.setItem(BARCODE_SETTINGS_KEY, JSON.stringify(next))
    } catch {
      // Keep the in-memory setting if localStorage is unavailable.
    }
    if (message) status = message
  }

  function blankDoc(): TemplateDoc {
    return normalizeTemplateDoc({
      schemaVersion: 3,
      id: `tpl_${Date.now().toString(36)}`,
      name: 'Untitled',
      version: 1,
      size: { widthMm: 150, heightMm: 100 },
      dpi: 203,
      layout: {
        media: 'label',
        orientation: 'landscape',
        mediaWidthMm: 150,
        mediaHeightMm: 100,
        margin: { top: 0, right: 0, bottom: 0, left: 0 },
        columns: 1,
        rows: 1,
      },
      pages: [{ id: 'pg_page_1', name: 'Page 1', elements: [] }],
    })
  }

  const defaultTemplate = normalizeTemplateDoc(defaultTemplateJson)

  function sampleDoc(): TemplateDoc {
    return JSON.parse(JSON.stringify(defaultTemplate)) as TemplateDoc
  }

  let doc = $state<TemplateDoc>(sampleDoc())
  let activePageIndex = $state(0)
  let editorDoc = $derived(editorDocForPage(doc, activePageIndex))
  const pageSummaries = $derived(doc.pages.map((page, index) => ({ id: page.id, name: pageLabel(page, index), overridden: hasPageOverrides(page) })))
  const pageEditorEntries = $derived(doc.pages.map((page, index) => ({ index, name: pageLabel(page, index), doc: editorDocForPage(doc, index) })))
  let pendingFocusElementId = $state('')
  let multiPageEnabled = $state(loadMultiPageSetting())
  let enabledBarcodes = $state<string[]>(loadEnabledBarcodes())
  let settingsOpen = $state(false)
  let pageSettingsOpen = $state(false)
  let pageSettingsDraft = $state({ override: false, name: '', widthMm: 150, heightMm: 100, dpi: 203, orientation: 'landscape' })
  let editorKey = $state(0)
  let db: IDBDatabase | null = null
  let dbReady = $state(false)
  let templates = $state<Array<{ id: string; name: string; widthMm: number; heightMm: number; objects: number; pages: number }>>([])
  let selectedTemplate = $state('')
  let status = $state('')
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let fileInput: HTMLInputElement | undefined
  let openOpen = $state(false)
  let saveAsOpen = $state(false)
  let exportOpen = $state(false)
  let printOpen = $state(false)
  let agentOpen = $state(false)
  let dataOpen = $state(false)
  let aboutOpen = $state(false)
  let storageOpen = $state(false)
  let resetBusy = $state(false)
  let resetMessage = $state('')
  let updateReady = $state(false)
  let updateApplying = $state(false)
  let updateWorker: ServiceWorker | null = null
  const TAB_ID = `tab_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 7)}`
  let otherTabCount = $state(0)
  let tabWarningDismissed = $state(false)
  let storageWritable = $state(true)
  let releaseStorageLock: (() => void) | null = null
  let editorApi = $state<Record<string, (...args: any[]) => any> | null>(null)
  let editorCaps = $state({ canUndo: false, canRedo: false, hasSelection: false, canPaste: false })
  let leftPanelOpen = $state(true)
  let rightPanelOpen = $state(true)
  let exportScope = $state<'current' | 'all'>('current')
  let exportFormat = $state('pdf')
  let exportPageScope = $state<'all' | 'current'>('all')
  let exportOrder = $state<'record' | 'page'>('record')
  let printPageScope = $state<'all' | 'current'>('all')
  let printOrder = $state<'record' | 'page'>('record')
  let exportBusy = $state(false)
  let printBusy = $state(false)
  let agentPrintBusy = $state(false)
  let dataBusy = $state(false)
  let saveAsName = $state('')
  let copies = $state(1)
  let darkness = $state(15)
  let speed = $state(4)

  const AGENT_URL = 'http://127.0.0.1:17890'
  const SITE_ORIGIN = typeof location !== 'undefined' ? location.origin : ''
  const APP_VERSION = '1.4.2'
  const AGENT_RELEASE_TAG = 'pwa-v1.4.2'
  const AGENT_RELEASES_URL = `https://github.com/withcoresystem/SimpleLabelDesigner/releases/tag/${AGENT_RELEASE_TAG}`
  const AGENT_WINDOWS_URL = `https://github.com/withcoresystem/SimpleLabelDesigner/releases/download/${AGENT_RELEASE_TAG}/sld-agent-windows-amd64.zip`
  const AGENT_LINUX_URL = `https://github.com/withcoresystem/SimpleLabelDesigner/releases/download/${AGENT_RELEASE_TAG}/sld-agent-linux-amd64.tar.gz`
  const isWindowsClient = typeof navigator !== 'undefined' && /Windows/i.test(navigator.userAgent)
  const isLinuxClient = typeof navigator !== 'undefined' && /Linux/i.test(navigator.userAgent) && !/Android/i.test(navigator.userAgent)
  function agentDownloadInfo() {
    if (isWindowsClient) return { href: AGENT_WINDOWS_URL, label: 'Download agent for Windows', command: 'sld-agent.exe' }
    if (isLinuxClient) return { href: AGENT_LINUX_URL, label: 'Download agent for Linux', command: './sld-agent' }
    return { href: AGENT_RELEASES_URL, label: 'Download agent (GitHub Releases)', command: 'sld-agent' }
  }
  const agentDownload = $derived(agentDownloadInfo())
  let agentOnline = $state(false)
  let agentPlatform = $state('')
  let agentBlockedOrigin = $state(false)
  let agentPaired = $state(Boolean(localStorage.getItem('sld.agentToken')))
  const agentStatusText = $derived(
    agentOnline && agentPaired
      ? 'Agent connected'
      : agentOnline
        ? 'Agent found'
        : agentBlockedOrigin
          ? 'Agent origin blocked'
          : agentPaired
            ? 'Agent offline'
            : 'Agent not configured',
  )
  let agentMessage = $state('Agent: checking…')
  let pairCode = $state('')
  let printers = $state<PrinterProfile[]>([])
  let printerId = $state('')
  let printerSettingsOpen = $state(false)
  let printerDraft = $state<PrinterProfile | null>(null)
  let printerIsNew = $state(false)
  let printerBusy = $state(false)
  let printerMessage = $state('')
  let printerError = $state('')
  let printerDpiCustom = $state(false)
  let browserPrintSettings = $state<BrowserPrintSettings>(loadBrowserPrintSettings())
  let browserDpiCustom = $state(![203, 300, 600].includes(Number(loadBrowserPrintSettings().dpi || 300)))
  let records = $state<Record<string, unknown>[]>(getRows())
  let rawRecords = $state<Record<string, unknown>[]>(getRows())
  let recordIndex = $state(0)
  type ExcelSheet = { name: string; rows: Record<string, unknown>[] }
  let excelSheets = $state<ExcelSheet[]>([])
  let excelSheetChoice = $state('0')
  let excelFileName = $state('')
  let excelJoin = $state<TableJoinConfig | null>(null)
  let joinOpen = $state(false)
  let joinDraft = $state<TableJoinConfig>({ baseTable: '', joins: [] })
  let joinError = $state('')
  const excelTotalRows = $derived(excelSheets.reduce((sum, sheet) => sum + sheet.rows.length, 0))
  const isAccessSource = $derived(/\.(mdb|accdb)$/i.test(excelFileName))
  const isJsonSource = $derived(/\.json$/i.test(excelFileName))
  const isExcelSource = $derived(!isAccessSource && !isJsonSource)
  const excelJoinSummary = $derived(joinTableLabel(excelJoin))
  const excelJoinRowCount = $derived.by(() => {
    if (!excelJoin) return 0
    try { return joinTableRows(excelSheets, excelJoin).rows.length } catch { return 0 }
  })
  let batchFormat = $state('pdf')
  let dataInput: HTMLInputElement | undefined
  let dataKind = $state('sqlite')
  let sqlitePath = $state('test/sample.sqlite')
  let sqlServer = $state('192.168.80.162:1433')
  let sqlDatabase = $state('SLD_Demo')
  let sqlUser = $state('sld_reader')
  let sqlPassword = $state('')
  let sqlEncrypt = $state(true)
  let agentCheckSeq = 0
  const selectedPrinter = $derived(printers.find((profile) => profile.id === printerId) ?? null)
  const exportPageWarnings = $derived.by(() => pageWarningLines(selectedPageIndexList(exportPageScope), false))
  const printWarnings = $derived.by(() => pageWarningLines(selectedPageIndexList(printPageScope), true))
  const browserPrintMixed = $derived.by(() => selectedPagesMixed(selectedPageIndexList(printPageScope)))
  let dataQuery = $state('SELECT order_no, customer, qty FROM orders ORDER BY order_no')
  let dataFormats = $state('{}')
  let dataFormatSpecs = $state<Record<string, DataFormatSpec>>({})
  let formatOpen = $state(false)
  let theme = $state<ThemeId>(loadThemeProfile())
  const themeInfo = $derived(themeProfile(theme))
  let iconsOpen = $state(false)
  let characterOpen = $state(false)
  const appModalOpen = $derived(openOpen || saveAsOpen || exportOpen || printOpen || agentOpen || aboutOpen || storageOpen || printerSettingsOpen || dataOpen || joinOpen || formatOpen || iconsOpen || characterOpen || settingsOpen || pageSettingsOpen)
  let iconCatalog = $state<TablerCatalog | null>(null)
  let iconCatalogLoading = $state(false)
  let iconCatalogError = $state('')
  let iconSearch = $state('')
  let iconVariant = $state<'outline' | 'filled'>('outline')
  let iconLimit = $state(120)
  const iconResults = $derived.by(() => {
    if (!iconCatalog) return [] as TablerIcon[]
    const source = iconVariant === 'filled' ? iconCatalog.filled : iconCatalog.outline
    const terms = iconSearch.trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (!terms.length) return source
    return source.filter((icon) => {
      const haystack = `${icon.id} ${icon.category || ''} ${(icon.tags || []).join(' ')}`.toLowerCase()
      return terms.every((term) => haystack.includes(term))
    })
  })
  const visibleIcons = $derived(iconResults.slice(0, iconLimit))
  let characterTab = $state<'characters' | 'icons'>('characters')
  let characterSearch = $state('')
  let characterCategory = $state('all')
  let characterBlock = $state('all')
  let characterLimit = $state(120)
  let characterCatalog = $state<OpenMonoCatalog | null>(null)
  let characterLoading = $state(false)
  let characterError = $state('')
  const characterBlocks = $derived.by(() => {
    if (!characterCatalog) return [] as string[]
    return [...new Set(characterCatalog.characters.map((item) => item.block))].sort((a, b) => a.localeCompare(b))
  })
  const characterSearchTerms = $derived(characterSearch.trim().toLowerCase().split(/\s+/).filter(Boolean))
  const characterResults = $derived.by(() => {
    if (!characterCatalog) return [] as Array<OpenMonoIcon | OpenMonoCharacter>
    const terms = characterSearchTerms
    if (characterTab === 'icons') {
      return characterCatalog.icons.filter((item) => {
        if (characterCategory !== 'all' && item.category !== characterCategory) return false
        if (!terms.length) return true
        const haystack = `${item.id} ${item.name} ${item.category} ${item.code}`.toLowerCase()
        return terms.every((term) => haystack.includes(term))
      })
    }
    return characterCatalog.characters.filter((item) => {
      if (characterBlock !== 'all' && item.block !== characterBlock) return false
      if (!terms.length) return true
      const haystack = `${item.name} ${item.block} ${item.code}`.toLowerCase()
      return terms.every((term) => haystack.includes(term))
    })
  })
  const visibleCharacterResults = $derived(characterResults.slice(0, characterLimit))
  let formatDraftSpecs = $state<Record<string, DataFormatSpec>>({})
  let formatDraftJson = $state('{}')
  let formatBusy = $state(false)
  let formatError = $state('')
  const formatColumns = $derived.by(() => {
    const names = new Set(Object.keys(formatDraftSpecs))
    for (const row of records) for (const key of Object.keys(row)) names.add(key)
    return [...names]
  })
  let dynamicStatus = $state('')
  let dataProfiles = $state<DataProfile[]>(readDataProfiles())
  let dataProfileId = $state(typeof localStorage === 'undefined' ? '' : localStorage.getItem(LAST_DATA_PROFILE_KEY) || '')

  $effect(() => {
    const name = (doc.name || '').trim()
    document.title = name ? `${name} | Simple Label Designer` : 'Simple Label Designer'
  })

  function selectTheme(id: ThemeId): void {
    theme = id
    applyThemeProfile(id)
    try {
      localStorage.setItem(THEME_STORAGE_KEY, id)
    } catch {
      // Theme still applies for this session when storage is unavailable.
    }
  }

  async function ensureIconCatalog(): Promise<void> {
    if (iconCatalog || iconCatalogLoading) return
    iconCatalogLoading = true
    iconCatalogError = ''
    try {
      const response = await fetch('/tabler-icons/catalog.json', { cache: 'no-cache' })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      const data = (await response.json()) as TablerCatalog
      if (!Array.isArray(data.outline) || !Array.isArray(data.filled)) throw new Error('invalid icon catalog')
      iconCatalog = data
    } catch (error) {
      iconCatalogError = `Could not load Tabler Icons catalog: ${(error as Error).message}`
    } finally {
      iconCatalogLoading = false
    }
  }

  function openIconsDialog(): void {
    iconsOpen = true
    iconLimit = 120
    void ensureIconCatalog()
  }

  function iconSvg(icon: TablerIcon, variant: 'outline' | 'filled', color: string): string {
    const attrs = variant === 'filled'
      ? `fill="${color}"`
      : `fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
    return `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" ${attrs}>${icon.body}</svg>`
  }

  function utf8Base64(text: string): string {
    const bytes = new TextEncoder().encode(text)
    let binary = ''
    for (let index = 0; index < bytes.length; index += 1) binary += String.fromCharCode(bytes[index])
    return btoa(binary)
  }

  function iconDataUrl(icon: TablerIcon): string {
    return `data:image/svg+xml;base64,${utf8Base64(iconSvg(icon, iconVariant, '#111827'))}`
  }

  function insertIcon(icon: TablerIcon): void {
    editorApi?.insertSvgIcon?.(icon.id, iconDataUrl(icon))
    iconsOpen = false
    status = `Inserted icon ${icon.id}`
  }

  async function ensureCharacterCatalog(): Promise<void> {
    if (characterCatalog || characterLoading) return
    characterLoading = true
    characterError = ''
    try {
      const response = await fetch('/openmono-nerd/catalog.json', { cache: 'no-cache' })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      const data = (await response.json()) as OpenMonoCatalog
      if (!Array.isArray(data.icons) || !Array.isArray(data.characters)) throw new Error('invalid character catalog')
      characterCatalog = data
    } catch (error) {
      characterError = `Could not load OpenMono Nerd catalog: ${(error as Error).message}`
    } finally {
      characterLoading = false
    }
  }

  function openCharacterDialog(): void {
    characterOpen = true
    characterLimit = 120
    void ensureCharacterCatalog()
    if (typeof document !== 'undefined' && document.fonts) {
      void Promise.all([
        document.fonts.load('16px "OpenMono Nerd"'),
        document.fonts.load('bold 16px "OpenMono Nerd"'),
        document.fonts.load('italic 16px "OpenMono Nerd"'),
        document.fonts.load('bold italic 16px "OpenMono Nerd"'),
      ]).catch(() => {})
    }
  }

  function insertCharacterItem(item: OpenMonoIcon | OpenMonoCharacter): void {
    const label = 'id' in item ? item.id : (item.name || `U+${item.code}`)
    editorApi?.insertCharacter?.(item.char, label, 'OpenMono Nerd')
    characterOpen = false
    status = `Inserted character ${label} (U+${item.code.toUpperCase()})`
  }

  const agentRasterCache = new Map<string, string>()

  async function rasterizeSvgSource(src: string): Promise<string> {
    const cached = agentRasterCache.get(src)
    if (cached) return cached
    const img = new Image()
    await new Promise<void>((resolve, reject) => {
      img.onload = () => resolve()
      img.onerror = () => reject(new Error('could not decode SVG image'))
      img.src = src
    })
    const width = img.naturalWidth || 24
    const height = img.naturalHeight || 24
    const target = 1024
    const scale = target / Math.max(width, height)
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(width * scale))
    canvas.height = Math.max(1, Math.round(height * scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('could not create canvas')
    ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
    const result = canvas.toDataURL('image/png')
    agentRasterCache.set(src, result)
    return result
  }

  // Older agents render images through the non-SVG decoder. Convert SVG image
  // elements to high-resolution PNG only for the agent request payload; the
  // template keeps its original SVG source.
  async function templateForAgent(source: EditorDoc): Promise<EditorDoc> {
    const hasSvg = (source.elements || []).some((el) => el.type === 'image' && /^data:image\/svg\+xml/i.test(el.src || ''))
    if (!hasSvg) return source
    const copy = JSON.parse(JSON.stringify(source)) as EditorDoc
    await Promise.all(copy.elements.map(async (el) => {
      if (el.type === 'image' && /^data:image\/svg\+xml/i.test(el.src || '')) {
        try {
          el.src = await rasterizeSvgSource(el.src || '')
        } catch {
          // Keep the original source; the agent will report its own render error.
        }
      }
    }))
    return copy
  }

  function openDB(): Promise<IDBDatabase> {
    return new Promise((resolve, reject) => {
      const request = indexedDB.open('sld-pwa', 1)
      request.onupgradeneeded = () => {
        const database = request.result
        if (!database.objectStoreNames.contains('templates')) database.createObjectStore('templates', { keyPath: 'id' })
        if (!database.objectStoreNames.contains('state')) database.createObjectStore('state', { keyPath: 'id' })
      }
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error)
    })
  }

  function dbRequest<T>(mode: IDBTransactionMode, store: string, action: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
    return new Promise((resolve, reject) => {
      if (!db) {
        reject(new Error('database not ready'))
        return
      }
      const request = action(db.transaction(store, mode).objectStore(store))
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error)
    })
  }

  function dbPut(store: string, value: unknown): Promise<IDBValidKey> {
    return dbRequest('readwrite', store, (s) => s.put(value))
  }

  async function refreshTemplates() {
    if (!db) return
    const all = await dbRequest<TemplateDoc[]>('readonly', 'templates', (s) => s.getAll())
    templates = all
      .map((raw) => {
        const item = normalizeTemplateDoc(raw)
        return {
          id: item.id || '',
          name: item.name || 'Untitled',
          widthMm: Number(item.size?.widthMm || 0),
          heightMm: Number(item.size?.heightMm || 0),
          objects: item.pages.reduce((sum, page) => sum + (page.elements?.length || 0), 0),
          pages: item.pages.length,
        }
      })
      .filter((item) => item.id)
      .sort((a, b) => a.name.localeCompare(b.name))
  }

  function excelState(): { fileName: string; choice: string; sheets: ExcelSheet[]; join?: TableJoinConfig | null } | null {
    if (!excelSheets.length) return null
    return {
      fileName: excelFileName,
      choice: excelSheetChoice,
      sheets: JSON.parse(JSON.stringify(excelSheets)) as ExcelSheet[],
      join: excelJoin ? JSON.parse(JSON.stringify(excelJoin)) as TableJoinConfig : null,
    }
  }

  function canWriteStorage(): boolean {
    if (storageWritable) return true
    status = 'View-only tab: another SLD tab owns storage. Close it and reload.'
    return false
  }

  function scheduleAutosave() {
    if (!storageWritable) return
    clearTimeout(saveTimer)
    saveTimer = setTimeout(() => {
      if (!db || !storageWritable) return
      void dbPut('state', {
        id: 'editor-current',
        template: JSON.parse(JSON.stringify(doc)),
        rows: JSON.parse(JSON.stringify(records)),
        rawRows: JSON.parse(JSON.stringify(rawRecords)),
        formats: dataFormats,
        excel: excelState(),
      })
    }, 500)
  }

  function onEditorChange(next: EditorDoc) {
    doc = mergePageEdit(doc, activePageIndex, next)
    scheduleAutosave()
  }

  function updatePage(index: number, mutator: (copy: TemplateDoc) => void) {
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    mutator(copy)
    doc = copy
    scheduleAutosave()
  }

  function selectPage(index: number) {
    const nextIndex = Math.max(0, Math.min(doc.pages.length - 1, index))
    if (nextIndex === activePageIndex) return
    activePageIndex = nextIndex
    editorKey += 1
    status = `Page ${nextIndex + 1}/${doc.pages.length}: ${pageLabel(doc.pages[nextIndex], nextIndex)}`
  }

  function focusPageElement(targetPage: number, elementId: string) {
    pendingFocusElementId = elementId
    if (targetPage === activePageIndex) {
      // Same page: KonvaEditor handles selection locally; no remount needed.
      pendingFocusElementId = ''
      return
    }
    selectPage(targetPage)
  }

  function moveActivePage(delta: number) {
    if (!multiPageEnabled) return
    const from = activePageIndex
    const to = from + delta
    if (to < 0 || to >= doc.pages.length) return
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const [page] = copy.pages.splice(from, 1)
    copy.pages.splice(to, 0, page)
    doc = copy
    activePageIndex = to
    editorKey += 1
    status = `Moved ${pageLabel(page, to)} to position ${to + 1}`
    scheduleAutosave()
  }

  function addPage() {
    if (!multiPageEnabled) return
    if (doc.pages.length >= MAX_PAGES) {
      status = `Page limit reached (${MAX_PAGES})`
      return
    }
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const page = createBlankPage(copy)
    copy.pages.splice(activePageIndex + 1, 0, page)
    doc = copy
    activePageIndex = activePageIndex + 1
    editorKey += 1
    status = `Added ${page.name}`
    scheduleAutosave()
  }

  function duplicateActivePage() {
    if (!multiPageEnabled) return
    if (doc.pages.length >= MAX_PAGES) {
      status = `Page limit reached (${MAX_PAGES})`
      return
    }
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const page = duplicatePageData(copy, activePageIndex)
    copy.pages.splice(activePageIndex + 1, 0, page)
    doc = copy
    activePageIndex = activePageIndex + 1
    editorKey += 1
    status = `Duplicated page as ${page.name}`
    scheduleAutosave()
  }

  function deleteActivePage() {
    if (!multiPageEnabled) return
    if (doc.pages.length <= 1) return
    const copy = JSON.parse(JSON.stringify(doc)) as TemplateDoc
    const removed = copy.pages[activePageIndex]
    copy.pages.splice(activePageIndex, 1)
    doc = copy
    activePageIndex = Math.max(0, Math.min(copy.pages.length - 1, activePageIndex))
    editorKey += 1
    status = `Deleted ${pageLabel(removed, activePageIndex)}`
    scheduleAutosave()
  }

  function renamePage(index: number, name: string) {
    const nextName = name.trim()
    if (!nextName || !doc.pages[index]) return
    updatePage(index, (copy) => {
      copy.pages[index].name = nextName
    })
    status = `Renamed page to ${nextName}`
  }

  function openPageSettings() {
    if (!multiPageEnabled) return
    pageSettingsDraft = pageSettingsSnapshot(doc, activePageIndex)
    pageSettingsOpen = true
  }

  function savePageSettings() {
    const draft = { ...pageSettingsDraft }
    const updatedDoc = applyPageSettings(doc, activePageIndex, draft)
    doc = updatedDoc
    pageSettingsOpen = false
    editorKey += 1
    status = `Updated page ${pageLabel(updatedDoc.pages[activePageIndex], activePageIndex)}`
    scheduleAutosave()
  }

  function toggleMultiPage(enabled: boolean) {
    multiPageEnabled = enabled
    try {
      if (enabled) localStorage.setItem(MULTIPAGE_SETTING_KEY, '1')
      else localStorage.removeItem(MULTIPAGE_SETTING_KEY)
    } catch {}
    if (!enabled && doc.pages.length > 1) {
      status = 'Multi-page authoring off; existing multi-page template pages are preserved.'
    } else {
      status = enabled ? 'Multi-page templates enabled' : 'Multi-page templates disabled'
    }
  }

  function toggleBarcodeSymbology(id: string) {
    if (enabledBarcodes.includes(id)) {
      if (enabledBarcodes.length <= 1) {
        status = 'Keep at least one barcode symbology enabled'
        return
      }
      persistEnabledBarcodes(enabledBarcodes.filter((value) => value !== id), 'Barcode symbology hidden')
    } else {
      persistEnabledBarcodes([...enabledBarcodes, id], 'Barcode symbology shown')
    }
  }

  function useCommonBarcodes() {
    persistEnabledBarcodes([...DEFAULT_BARCODE_IDS], 'Showing common barcode symbologies only')
  }

  function enableAllBarcodes() {
    persistEnabledBarcodes(BARCODE_DEFS.map((def) => def.id), `Enabled all ${BARCODE_DEFS.length} barcode symbologies`)
  }

  async function saveTemplate() {
    if (!canWriteStorage()) return
    if (!db || !dbReady) {
      status = 'IndexedDB is still loading'
      return
    }
    if (!doc.id) doc.id = `tpl_${Date.now().toString(36)}`
    doc.name = (doc.name || 'Untitled').trim() || 'Untitled'
    status = 'Saving…'
    await dbPut('templates', JSON.parse(JSON.stringify(doc)))
    await dbPut('state', {
      id: 'editor-current',
      template: JSON.parse(JSON.stringify(doc)),
      rows: JSON.parse(JSON.stringify(records)),
      rawRows: JSON.parse(JSON.stringify(rawRecords)),
      formats: dataFormats,
      excel: excelState(),
    })
    await refreshTemplates()
    selectedTemplate = doc.id
    status = `Saved ${doc.name}`
  }

  async function loadTemplate(id: string) {
    if (!db || !id) return
    status = 'Loading template…'
    const found = await dbRequest<TemplateDoc | undefined>('readonly', 'templates', (s) => s.get(id))
    if (!found) return
    doc = normalizeTemplateDoc(found)
    activePageIndex = 0
    pendingFocusElementId = ''
    editorKey += 1
    selectedTemplate = id
    status = `Loaded ${doc.name || 'template'}${doc.pages.length > 1 ? ` · ${doc.pages.length} pages` : ''}`
    scheduleAutosave()
  }

  async function deleteTemplate(id: string) {
    if (!canWriteStorage()) return
    if (!db) return
    const entry = templates.find((item) => item.id === id)
    if (!window.confirm(`Delete template “${entry?.name || id}”?`)) return
    await dbRequest('readwrite', 'templates', (store) => store.delete(id))
    if (doc.id === id) selectedTemplate = ''
    await refreshTemplates()
    status = `Deleted ${entry?.name || 'template'}`
  }

  async function duplicateTemplate(id: string) {
    if (!canWriteStorage()) return
    if (!db) return
    const found = await dbRequest<TemplateDoc | undefined>('readonly', 'templates', (store) => store.get(id))
    if (!found) return
    const copy = JSON.parse(JSON.stringify(found)) as TemplateDoc
    copy.id = `tpl_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 5)}`
    copy.name = `${found.name || 'Untitled'} copy`
    await dbPut('templates', normalizeTemplateDoc(copy))
    await refreshTemplates()
    status = `Duplicated ${found.name || 'template'}`
  }

  async function downloadTemplate(id: string) {
    if (!db) return
    const found = await dbRequest<TemplateDoc | undefined>('readonly', 'templates', (store) => store.get(id))
    if (!found) return
    const blob = new Blob([JSON.stringify(normalizeTemplateDoc(found), null, 2)], { type: 'application/json' })
    downloadBlob(blob, `${(found.name || 'label').replace(/[^\w.-]+/g, '-').toLowerCase()}.sld`)
    status = `Exported ${found.name || 'template'}`
  }

  function newTemplate() {
    setRows([])
    records = []
    rawRecords = []
    recordIndex = 0
    excelSheets = []
    excelSheetChoice = '0'
    excelFileName = ''
    excelJoin = null
    joinOpen = false
    dataFormats = '{}'
    dataFormatSpecs = {}
    formatDraftSpecs = {}
    formatDraftJson = '{}'
    dynamicStatus = ''
    doc = blankDoc()
    activePageIndex = 0
    pendingFocusElementId = ''
    selectedTemplate = ''
    editorKey += 1
    status = 'New label'
    scheduleAutosave()
  }

  function openFile() {
    fileInput?.click()
  }

  async function onFile(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    status = 'Opening template…'
    try {
      const parsed = JSON.parse(await file.text()) as Record<string, unknown>
      const hasPages = Array.isArray(parsed.pages) && parsed.pages.length > 0
      const hasLegacyElements = Array.isArray(parsed.elements)
      if (!parsed.size || (!hasPages && !hasLegacyElements)) {
        throw new Error('not an SLD template')
      }
      const normalized = normalizeTemplateDoc(parsed)
      if (!normalized.id) normalized.id = `tpl_${Date.now().toString(36)}`
      doc = normalized
      activePageIndex = 0
      editorKey += 1
      selectedTemplate = normalized.id || ''
      status = `Opened ${file.name}${normalized.pages.length > 1 ? ` · ${normalized.pages.length} pages` : ''}`
      openOpen = false
      scheduleAutosave()
    } catch (error) {
      status = `Open failed: ${(error as Error).message}`
    }
  }

  function exportSld() {
    const blob = new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${(doc.name || 'label').replace(/[^\w.-]+/g, '-').toLowerCase()}.sld`
    document.body.append(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  const RECORD_LABEL_KEYS = ['customer', 'name', 'order_no', 'asset_tag', 'asset_name', 'code', 'id']

  function recordValueText(value: unknown): string {
    if (value === null || value === undefined) return ''
    if (value instanceof Date) return String(normalizeImportedValue(value))
    if (typeof value === 'object') return JSON.stringify(value)
    return String(value)
  }

  function recordLabel(record: Record<string, unknown>, index: number): string {
    const entries = Object.entries(record).filter(([, value]) => recordValueText(value).trim() !== '')
    if (!entries.length) return `${index + 1}. Empty record`
    const ordered: [string, unknown][] = []
    const used = new Set<number>()
    for (const preferred of RECORD_LABEL_KEYS) {
      const position = entries.findIndex(([key]) => key.toLowerCase() === preferred)
      if (position >= 0 && !used.has(position)) {
        used.add(position)
        ordered.push(entries[position])
      }
    }
    entries.forEach((entry, position) => {
      if (!used.has(position)) ordered.push(entry)
    })
    const summary = ordered.slice(0, 3).map(([, value]) => {
      const text = recordValueText(value).replace(/\s+/g, ' ').trim()
      return text.length > 34 ? `${text.slice(0, 31)}…` : text
    }).join(' · ')
    return `${index + 1}. ${summary}`
  }

  function normalizeImportedValue(value: unknown): unknown {
    if (value instanceof Date && !Number.isNaN(value.getTime())) {
      const year = value.getFullYear()
      const month = String(value.getMonth() + 1).padStart(2, '0')
      const day = String(value.getDate()).padStart(2, '0')
      return `${year}-${month}-${day}`
    }
    if (typeof value === 'bigint') return value.toString()
    if (value instanceof Uint8Array || value instanceof ArrayBuffer) {
      return `[binary ${value.byteLength} bytes]`
    }
    if (ArrayBuffer.isView(value)) return `[binary ${value.byteLength} bytes]`
    return value
  }

  function normalizeImportedRows(rows: Record<string, unknown>[]): Record<string, unknown>[] {
    return rows.map((row) => {
      const next: Record<string, unknown> = {}
      for (const [key, value] of Object.entries(row)) next[key] = normalizeImportedValue(value)
      return next
    })
  }

  function importableJsonRows(value: unknown): Record<string, unknown>[] {
    if (!Array.isArray(value)) return []
    return value.filter((item): item is Record<string, unknown> => !!item && typeof item === 'object' && !Array.isArray(item))
  }

  async function importData(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    status = 'Importing data…'
    try {
      let rows: Record<string, unknown>[] = []
      let sheets: ExcelSheet[] = []
      let sheetChoice = ''
      const name = file.name.toLowerCase()
      if (name.endsWith('.json')) {
        const parsed = JSON.parse(await file.text()) as unknown
        if (Array.isArray(parsed)) {
          rows = normalizeImportedRows(importableJsonRows(parsed))
        } else if (parsed && typeof parsed === 'object') {
          const tables = Object.entries(parsed as Record<string, unknown>)
            .filter(([, value]) => Array.isArray(value))
            .map(([tableName, value]) => ({ name: tableName, rows: normalizeImportedRows(importableJsonRows(value)) }))
            .filter((table) => table.rows.length > 0)
          if (tables.length === 1) {
            rows = tables[0].rows
          } else if (tables.length > 1) {
            sheets = tables
            sheetChoice = '0'
            rows = sheets[0].rows
          }
        }
      } else if (name.endsWith('.csv') || name.endsWith('.tsv')) {
        const workbook = XLSX.read(await file.text(), { type: 'string', raw: true })
        rows = XLSX.utils.sheet_to_json(workbook.Sheets[workbook.SheetNames[0]], { defval: '', raw: true }) as Record<string, unknown>[]
        rows = normalizeImportedRows(rows)
      } else if (name.endsWith('.mdb') || name.endsWith('.accdb')) {
        const data = await file.arrayBuffer()
        let password = ''
        let tables: Array<{ name: string; rows: Record<string, unknown>[] }> | null = null
        for (let attempt = 0; ; attempt += 1) {
          try {
            tables = await readAccessTables(data, password || undefined)
            break
          } catch (error) {
            if (!(error instanceof AccessPasswordRequiredError)) throw error
            if (attempt >= 3) throw new Error('Access database password was not accepted')
            const entered = window.prompt(attempt === 0 ? `Password for ${file.name}` : 'Wrong password. Enter the Access database password again:')
            if (entered === null) throw new Error('Access database password is required')
            password = entered
          }
        }
        sheets = (tables || [])
          .map((table) => ({ name: table.name, rows: normalizeImportedRows(table.rows) }))
          .filter((table) => table.rows.length > 0)
        if (!sheets.length) throw new Error('no records found')
        sheetChoice = '0'
        rows = sheets[0].rows
      } else {
        const workbook = XLSX.read(await file.arrayBuffer(), { type: 'array', cellDates: true })
        sheets = workbook.SheetNames.map((sheetName) => {
          const rawRows = XLSX.utils.sheet_to_json(workbook.Sheets[sheetName], { defval: '', raw: true }) as Record<string, unknown>[]
          return { name: sheetName, rows: normalizeImportedRows(rawRows) }
        }).filter((sheet) => sheet.rows.length > 0)
        if (!sheets.length) throw new Error('no records found')
        sheetChoice = '0'
        rows = sheets[0].rows
      }
      if (!Array.isArray(rows) || rows.length === 0) throw new Error('no records found')
      const formatted = await formatRecordRows(rows, dataFormatSpecs)
      rawRecords = rows
      excelSheets = sheets
      excelSheetChoice = sheetChoice
      excelFileName = sheets.length > 0 ? file.name : ''
      excelJoin = null
      joinOpen = false
      setRows(formatted)
      records = getRows()
      recordIndex = 0
      scheduleAutosave()
      status = sheets.length > 1
        ? `Imported ${records.length} record(s) from ${file.name} · ${sheets[0].name}`
        : `Imported ${records.length} record(s) from ${file.name}`
    } catch (error) {
      status = `Import failed: ${(error as Error).message}`
    }
  }

  async function selectExcelSheet(choice: string) {
    if (!excelSheets.length) return
    let rows: Record<string, unknown>[] = []
    let label = ''
    if (choice === 'join') {
      if (!excelJoin) return
      try {
        rows = joinTableRows(excelSheets, excelJoin).rows
      } catch (error) {
        status = `Join failed: ${(error as Error).message}`
        return
      }
      label = `joined ${joinTableLabel(excelJoin)}`
    } else if (choice === 'all') {
      rows = excelSheets.flatMap((sheet) => sheet.rows)
      label = isExcelSource ? 'all worksheets' : 'all tables'
    } else {
      const sheet = excelSheets[Number(choice)]
      if (!sheet) return
      rows = sheet.rows
      label = sheet.name
    }
    try {
      const formatted = await formatRecordRows(rows, dataFormatSpecs)
      rawRecords = rows
      excelSheetChoice = choice
      setRows(formatted)
      records = getRows()
      recordIndex = 0
      scheduleAutosave()
      status = `Loaded ${records.length} record(s) from ${excelFileName || (isAccessSource ? 'Access' : isJsonSource ? 'JSON' : 'Excel')} · ${label}`
    } catch (error) {
      status = `Data selection failed: ${(error as Error).message}`
    }
  }

  function tableColumnsFor(name: string): string[] {
    const table = excelSheets.find((sheet) => sheet.name === name)
    return table ? tableColumns(table.rows) : []
  }

  function autoJoinRow(baseTable: string, table: string): TableJoinSpec {
    const baseCols = tableColumnsFor(baseTable)
    const rightCols = tableColumnsFor(table)
    const shared = baseCols.find((col) => rightCols.some((right) => right.toLowerCase() === col.toLowerCase())) || ''
    const rightMatch = shared ? (rightCols.find((right) => right.toLowerCase() === shared.toLowerCase()) || '') : ''
    return { table, leftColumn: shared, rightColumn: rightMatch }
  }

  function openJoinDialog(): void {
    if (excelSheets.length < 2) return
    const currentSheet = excelSheetChoice !== 'all' && excelSheetChoice !== 'join'
      ? excelSheets[Number(excelSheetChoice)]?.name
      : ''
    let base = excelJoin?.baseTable || currentSheet || excelSheets[0].name
    if (!excelSheets.some((sheet) => sheet.name === base)) base = excelSheets[0].name
    let joins: TableJoinSpec[] = excelJoin ? excelJoin.joins.map((join) => ({ ...join })) : []
    if (!joins.length) {
      const other = excelSheets.find((sheet) => sheet.name !== base)
      if (other) joins = [autoJoinRow(base, other.name)]
    }
    joinDraft = { baseTable: base, joins }
    joinError = ''
    joinOpen = true
  }

  function setJoinBase(table: string): void {
    const previous = joinDraft.baseTable
    let joins = joinDraft.joins
      .filter((join) => join.table !== table)
      .map((join) => {
        const baseCols = tableColumnsFor(table)
        const rightCols = tableColumnsFor(join.table)
        const leftValid = baseCols.includes(join.leftColumn)
        const rightValid = rightCols.includes(join.rightColumn)
        if (leftValid && rightValid) return join
        if (table !== previous && (!leftValid || !rightValid)) {
          const auto = autoJoinRow(table, join.table)
          return {
            table: join.table,
            leftColumn: leftValid ? join.leftColumn : auto.leftColumn,
            rightColumn: rightValid ? join.rightColumn : auto.rightColumn,
          }
        }
        return join
      })
    if (!joins.length) {
      const other = excelSheets.find((sheet) => sheet.name !== table)
      if (other) joins = [autoJoinRow(table, other.name)]
    }
    joinDraft = { baseTable: table, joins }
    joinError = ''
  }

  function addJoinRow(): void {
    const used = new Set([joinDraft.baseTable, ...joinDraft.joins.map((join) => join.table)])
    const other = excelSheets.find((sheet) => !used.has(sheet.name))
    if (!other) return
    joinDraft = { ...joinDraft, joins: [...joinDraft.joins, autoJoinRow(joinDraft.baseTable, other.name)] }
    joinError = ''
  }

  function updateJoinRow(index: number, patch: Partial<TableJoinSpec>): void {
    const next = joinDraft.joins.map((join, i) => i === index ? { ...join, ...patch } : join)
    const changed = next[index]
    const previous = joinDraft.joins[index]
    if (previous && patch.table && patch.table !== previous.table) {
      const auto = autoJoinRow(joinDraft.baseTable, changed.table)
      next[index] = { ...changed, leftColumn: auto.leftColumn, rightColumn: auto.rightColumn }
    }
    joinDraft = { ...joinDraft, joins: next }
    joinError = ''
  }

  function removeJoinRow(index: number): void {
    joinDraft = { ...joinDraft, joins: joinDraft.joins.filter((_, i) => i !== index) }
    joinError = ''
  }

  function clearJoin(): void {
    excelJoin = null
    joinOpen = false
    joinError = ''
    if (excelSheetChoice === 'join') void selectExcelSheet('0')
  }

  function applyJoin(): void {
    const error = validateTableJoin(excelSheets, joinDraft)
    if (error) {
      joinError = error
      return
    }
    excelJoin = JSON.parse(JSON.stringify(joinDraft)) as TableJoinConfig
    joinOpen = false
    joinError = ''
    void selectExcelSheet('join')
  }

  function dataProfileBaseName(): string {
    if (dataKind === 'sqlite') {
      const parts = sqlitePath.split(/[\\/]+/).filter(Boolean)
      return parts[parts.length - 1] || 'SQLite data'
    }
    return dataDatabaseLabel()
  }

  function dataDatabaseLabel(): string {
    return (sqlDatabase || '').trim() || (sqlServer || '').trim() || 'SQL Server'
  }

  function uniqueDataProfileName(base: string): string {
    const names = new Set(dataProfiles.map((profile) => profile.name.toLowerCase()))
    if (!names.has(base.toLowerCase())) return base
    let suffix = 2
    while (names.has(`${base} (${suffix})`.toLowerCase())) suffix += 1
    return `${base} (${suffix})`
  }

  function applyDataProfile(id: string): void {
    dataProfileId = id
    if (!id) {
      try { localStorage.removeItem(LAST_DATA_PROFILE_KEY) } catch {}
      dynamicStatus = 'New data source. Fill the connection fields, then Load via agent.'
      return
    }
    const profile = dataProfiles.find((item) => item.id === id)
    if (!profile) return
    dataKind = profile.kind
    sqlitePath = profile.path || 'test/sample.sqlite'
    sqlServer = profile.server || '192.168.80.162:1433'
    sqlDatabase = profile.database || ''
    sqlUser = profile.user || ''
    sqlPassword = ''
    sqlEncrypt = profile.encrypt !== false
    dataQuery = profile.query || ''
    dataFormats = profile.formats || '{}'
    dataFormatSpecs = parseDataFormats(dataFormats)
    try { localStorage.setItem(LAST_DATA_PROFILE_KEY, profile.id) } catch {}
    dynamicStatus = `Profile “${profile.name}” loaded. Enter the password if required, then Load via agent.`
  }

  function persistLoadedDataProfile(): DataProfile {
    const existing = dataProfiles.find((item) => item.id === dataProfileId)
    const profile: DataProfile = {
      id: existing?.id || `dprof_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 5)}`,
      name: existing?.name || uniqueDataProfileName(dataProfileBaseName()),
      kind: dataKind === 'sqlserver' ? 'sqlserver' : 'sqlite',
      path: sqlitePath,
      server: sqlServer,
      database: sqlDatabase,
      user: sqlUser,
      encrypt: sqlEncrypt,
      query: dataQuery,
      formats: dataFormats,
    }
    const next = existing
      ? dataProfiles.map((item) => item.id === profile.id ? profile : item)
      : [...dataProfiles, profile]
    dataProfiles = next
    dataProfileId = profile.id
    writeDataProfiles(next)
    try { localStorage.setItem(LAST_DATA_PROFILE_KEY, profile.id) } catch {}
    return profile
  }

  function deleteDataProfile(): void {
    const profile = dataProfiles.find((item) => item.id === dataProfileId)
    if (!profile) return
    if (!window.confirm(`Delete data source “${profile.name}”?`)) return
    dataProfiles = dataProfiles.filter((item) => item.id !== profile.id)
    dataProfileId = ''
    writeDataProfiles(dataProfiles)
    try { localStorage.removeItem(LAST_DATA_PROFILE_KEY) } catch {}
    dynamicStatus = `Data source “${profile.name}” deleted.`
  }

  function openColumnFormatDialog(): void {
    formatDraftSpecs = JSON.parse(JSON.stringify(dataFormatSpecs)) as Record<string, DataFormatSpec>
    formatDraftJson = JSON.stringify(formatDraftSpecs, null, 2)
    formatError = ''
    formatOpen = true
  }

  function clearFormatDraft(): void {
    formatDraftSpecs = {}
    formatDraftJson = '{}'
  }

  function syncDraftJson(): void {
    formatDraftJson = JSON.stringify(formatDraftSpecs, null, 2)
  }

  function formatSpec(column: string): DataFormatSpec {
    return formatDraftSpecs[column] || {}
  }

  function updateFormat(column: string, patch: Partial<DataFormatSpec>): void {
    formatDraftSpecs = { ...formatDraftSpecs, [column]: { ...(formatDraftSpecs[column] || {}), ...patch } }
    syncDraftJson()
  }

  function updateFormatsText(raw: string): void {
    formatDraftJson = raw
    const parsed = parseDataFormatsOrNull(raw)
    if (parsed) formatDraftSpecs = parsed
  }

  async function formatRecordRows(
    rows: Record<string, unknown>[],
    specs: Record<string, DataFormatSpec>,
  ): Promise<Record<string, unknown>[]> {
    if (!rows.length) return []
    if (!specs || !Object.keys(specs).length) return rows.map((row) => ({ ...row }))
    return await applyDataFormats(specs as Record<string, unknown>, rows)
  }

  async function applyColumnFormats(): Promise<void> {
    formatBusy = true
    formatError = ''
    try {
      const text = formatDraftJson.trim()
      const parsed = text ? parseDataFormatsOrNull(text) : {}
      if (!parsed) throw new Error('Formats must be a JSON object')
      const formatted = await formatRecordRows(rawRecords, parsed)
      dataFormatSpecs = parsed
      dataFormats = JSON.stringify(parsed, null, 2)
      formatDraftSpecs = JSON.parse(JSON.stringify(parsed)) as Record<string, DataFormatSpec>
      formatDraftJson = JSON.stringify(parsed, null, 2)
      if (rawRecords.length) {
        setRows(formatted)
        records = getRows()
        if (recordIndex >= records.length) recordIndex = Math.max(0, records.length - 1)
      }
      scheduleAutosave()
      formatOpen = false
      status = `Applied column formats to ${formatted.length} record(s)`
    } catch (error) {
      formatError = (error as Error).message
    } finally {
      formatBusy = false
    }
  }

  async function loadDynamicData() {
    const token = localStorage.getItem('sld.agentToken')
    if (!token) {
      dynamicStatus = 'Pair the agent first'
      return
    }
    dataBusy = true
    dynamicStatus = 'Loading data via agent…'
    try {
      const body: Record<string, unknown> = {
        kind: dataKind,
        query: dataQuery,
        formats: {},
        limit: 1000,
      }
      if (dataKind === 'sqlite') {
        body.path = sqlitePath
      } else {
        body.server = sqlServer
        body.database = sqlDatabase
        body.user = sqlUser
        body.password = sqlPassword
        body.encrypt = sqlEncrypt
      }
      const response = await fetch(`${AGENT_URL}/v1/data/query`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      })
      const data = (await response.json()) as { rows?: Record<string, unknown>[]; error?: string; rowCount?: number; truncated?: boolean }
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`)
      const rows = data.rows || []
      if (!rows.length) throw new Error('query returned no rows')
      const formatted = await formatRecordRows(rows, dataFormatSpecs)
      rawRecords = rows
      setRows(formatted)
      records = getRows()
      recordIndex = 0
      excelSheets = []
      excelSheetChoice = '0'
      excelFileName = ''
      excelJoin = null
      joinOpen = false
      scheduleAutosave()
      const profile = persistLoadedDataProfile()
      dynamicStatus = `Loaded ${rows.length} dynamic record(s) via agent${data.truncated ? ' (limit 1000 rows)' : ''} · ${profile.name}`
      status = dynamicStatus
    } catch (error) {
      dynamicStatus = `Dynamic data failed: ${(error as Error).message}`
    } finally {
      dataBusy = false
    }
  }

  function templateFontFamilies(): Set<string> {
    const families = new Set<string>()
    const add = (family: unknown) => {
      const value = String(family || '').trim().toLowerCase()
      if (value) families.add(value)
    }
    for (const page of doc.pages) {
      for (const element of page.elements || []) {
        add(element.style?.fontFamily)
        for (const run of element.runs || []) add(run.fontFamily)
        for (const row of element.table?.rows || []) {
          for (const cell of row.cells || []) add(cell.fontFamily)
        }
      }
    }
    return families
  }

  function arrayBufferToBase64(buffer: ArrayBuffer): string {
    const bytes = new Uint8Array(buffer)
    const chunk = 0x8000
    let binary = ''
    for (let index = 0; index < bytes.length; index += chunk) {
      binary += String.fromCharCode(...bytes.subarray(index, index + chunk))
    }
    return btoa(binary)
  }

  async function syncAgentFonts(token: string): Promise<number> {
    const families = templateFontFamilies()
    if (!families.size) return 0
    const fonts: Array<{ family: string; style: string; data: string }> = []
    const custom = await listCustomFonts()
    for (const font of custom) {
      if (!families.has(font.family.trim().toLowerCase())) continue
      fonts.push({ family: font.family, style: 'regular', data: arrayBufferToBase64(font.data) })
    }
    const manifestResponse = await fetch('/fonts/manifest.json', { cache: 'no-cache' })
    if (!manifestResponse.ok) throw new Error(`cannot load fonts manifest (HTTP ${manifestResponse.status})`)
    const manifest = (await manifestResponse.json()) as {
      fonts?: Array<{ family?: string; style?: string; file?: string; lazy?: boolean }>
    }
    for (const entry of manifest.fonts || []) {
      if (!entry.lazy || !entry.family || !entry.style || !entry.file) continue
      if (!families.has(entry.family.trim().toLowerCase())) continue
      const response = await fetch(`/fonts/${entry.file}`)
      if (!response.ok) throw new Error(`cannot load bundled font ${entry.file} (HTTP ${response.status})`)
      fonts.push({
        family: entry.family,
        style: entry.style,
        data: arrayBufferToBase64(await response.arrayBuffer()),
      })
    }
    if (!fonts.length) return 0
    let synced = 0
    for (let index = 0; index < fonts.length; index += 8) {
      const chunk = fonts.slice(index, index + 8)
      const response = await fetch(`${AGENT_URL}/v1/fonts`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
        body: JSON.stringify({ fonts: chunk }),
      })
      const data = (await response.json().catch(() => ({}))) as { ok?: boolean; error?: string; count?: number }
      if (!response.ok || !data.ok) throw new Error(data.error || `font sync HTTP ${response.status}`)
      synced += Number.isFinite(Number(data.count)) ? Number(data.count) : chunk.length
    }
    return synced
  }

  async function printAllViaAgent() {
    const token = localStorage.getItem('sld.agentToken')
    if (!records.length) {
      agentMessage = 'No records to print'
      return
    }
    if (!token || !printerId) {
      agentMessage = 'Pair the agent and choose a printer first'
      return
    }
    const jobs = orderedPageJobs('all', printPageScope, printOrder)
    let printed = 0
    agentPrintBusy = true
    agentMessage = 'Syncing fonts to agent…'
    try {
      const templates = await Promise.all(jobs.map((job) => templateForAgent(job.template)))
      const synced = await syncAgentFonts(token)
      agentMessage = synced
        ? `Synced ${synced} font(s); printing 1/${jobs.length} via agent…`
        : `Printing 1/${jobs.length} via agent…`
      for (let index = 0; index < jobs.length; index += 1) {
        const job = jobs[index]
        agentMessage = `Printing ${index + 1}/${jobs.length} via agent…`
        const response = await fetch(`${AGENT_URL}/v1/print`, {
          method: 'POST',
          headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
          body: JSON.stringify({ printer: printerId, template: templates[index], data: job.row, index: job.recordIndex, copies, darkness, speed }),
        })
        const data = (await response.json()) as { ok?: boolean; error?: string }
        if (!response.ok || !data.ok) throw new Error(data.error || `HTTP ${response.status}`)
        printed += 1
      }
      agentMessage = doc.pages.length > 1
        ? `Printed ${printed} page(s) via agent (${records.length} record${records.length === 1 ? '' : 's'} × ${jobs.length / records.length} page${jobs.length / records.length === 1 ? '' : 's'})`
        : `Printed ${printed} record(s) via agent`
    } catch (error) {
      agentMessage = `Print all failed after ${printed} page(s): ${(error as Error).message}`
    } finally {
      agentPrintBusy = false
    }
  }

  async function exportAllRecords() {
    if (!records.length) {
      status = 'No records to export'
      return
    }
    exportBusy = true
    status = `Exporting ${records.length} record(s)…`
    try {
      let result: { blob: Blob; filename: string }
      if (doc.pages.length <= 1) {
        result = await exportAllDocs(editorDocForPage(doc, 0), records.map((record, index) => withCode(record, index)), batchFormat)
      } else {
        const exported = await exportTemplatePages(doc, records.map((record, index) => withCode(record, index)), batchFormat, {
          pageIndices: selectedPageIndexList(exportPageScope),
          order: exportOrder,
          startIndex: 0,
          baseName: doc.name,
          filenameSuffix: '-all',
        })
        result = { blob: exported.blob, filename: exported.filename }
      }
      downloadBlob(result.blob, result.filename)
      status = `Exported ${records.length} record(s) as ${batchFormat.toUpperCase()}`
    } catch (error) {
      status = `Batch export failed: ${(error as Error).message}`
    } finally {
      exportBusy = false
    }
  }

  function openSaveAs() {
    saveAsName = doc.name || 'Untitled'
    saveAsOpen = true
  }

  async function confirmSaveAs() {
    doc = { ...doc, id: `tpl_${Date.now().toString(36)}`, name: saveAsName.trim() || 'Untitled' }
    await saveTemplate()
    saveAsOpen = false
  }

  function downloadBlob(blob: Blob, filename: string) {
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.append(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  async function runExport() {
    exportBusy = true
    status = exportScope === 'all' ? `Exporting ${records.length} record(s)…` : 'Exporting current record…'
    try {
      const isAll = exportScope === 'all'
      const rows = isAll ? records.map((record, index) => withCode(record, index)) : [withCode(getRecord(recordIndex), recordIndex)]
      const startIndex = isAll ? 0 : recordIndex
      let result: { blob: Blob; filename: string }
      if (doc.pages.length <= 1) {
        const singlePage = editorDocForPage(doc, 0)
        result = isAll
          ? await exportAllDocs(singlePage, rows, exportFormat)
          : await exportDoc(singlePage, rows[0], exportFormat, recordIndex)
      } else {
        const exported = await exportTemplatePages(doc, rows, exportFormat, {
          pageIndices: selectedPageIndexList(exportPageScope),
          order: exportOrder,
          startIndex,
          baseName: doc.name,
          filenameSuffix: isAll ? '-all' : '',
        })
        result = { blob: exported.blob, filename: exported.filename }
      }
      downloadBlob(result.blob, result.filename)
      const pageNote = doc.pages.length > 1 ? ` · ${selectedPageIndexList(exportPageScope).length} page${selectedPageIndexList(exportPageScope).length === 1 ? '' : 's'}` : ''
      status = `Exported ${isAll ? `${records.length} record(s)` : 'current record'}${pageNote} as ${exportFormat.toUpperCase()}`
      exportOpen = false
    } catch (error) {
      status = `Export failed: ${(error as Error).message}`
    } finally {
      exportBusy = false
    }
  }

  function selectedPageIndexList(scope: 'all' | 'current'): number[] {
    if (scope === 'current' || doc.pages.length <= 1) return [Math.max(0, Math.min(doc.pages.length - 1, activePageIndex))]
    return doc.pages.map((_, index) => index)
  }

  function selectedPagesMixed(indices: number[]): boolean {
    if (indices.length <= 1) return false
    const first = effectivePageSettings(doc, doc.pages[indices[0]])
    return indices.some((index) => {
      const settings = effectivePageSettings(doc, doc.pages[index])
      return JSON.stringify(first.size) !== JSON.stringify(settings.size) ||
        JSON.stringify(first.layout) !== JSON.stringify(settings.layout)
    })
  }

  function pageWarningLines(indices: number[], includePrinter: boolean): string[] {
    if (!indices.length) return []
    const lines: string[] = []
    if (doc.pages.length > 1 || pageOverrideLines(doc).length) {
      const overrides = pageOverrideLines(doc)
      if (overrides.length) lines.push(`Page overrides: ${overrides.join('; ')}`)
      if (indices.length > 1) {
        const first = effectivePageSettings(doc, doc.pages[indices[0]])
        const differs = indices.some((index) => {
          const settings = effectivePageSettings(doc, doc.pages[index])
          return JSON.stringify(first.size) !== JSON.stringify(settings.size) ||
            first.dpi !== settings.dpi ||
            JSON.stringify(first.layout) !== JSON.stringify(settings.layout)
        })
        if (differs) lines.push('Selected pages differ in size, DPI or layout; check printer profile / media before printing.')
      }
      if (includePrinter && selectedPrinter) {
        for (const index of indices) {
          const page = doc.pages[index]
          const settings = effectivePageSettings(doc, page)
          if (selectedPrinter.dpi && Number(selectedPrinter.dpi) !== settings.dpi) {
            lines.push(`${pageLabel(page, index)} uses ${settings.dpi} dpi but printer profile is ${selectedPrinter.dpi} dpi.`)
          }
          if (selectedPrinter.widthMm && Math.abs(Number(selectedPrinter.widthMm) - settings.size.widthMm) > 0.5) {
            lines.push(`${pageLabel(page, index)} width ${settings.size.widthMm} mm differs from printer profile ${selectedPrinter.widthMm} mm.`)
          }
          if (selectedPrinter.heightMm && Math.abs(Number(selectedPrinter.heightMm) - settings.size.heightMm) > 0.5) {
            lines.push(`${pageLabel(page, index)} height ${settings.size.heightMm} mm differs from printer profile ${selectedPrinter.heightMm} mm.`)
          }
        }
      }
    }
    return [...new Set(lines)]
  }

  interface PageJob {
    row: Record<string, unknown>
    recordIndex: number
    pageIndex: number
    template: EditorDoc
  }

  function orderedPageJobs(scope: 'current' | 'all', pageScope: 'all' | 'current', order: 'record' | 'page'): PageJob[] {
    const pageIndices = selectedPageIndexList(pageScope)
    const rows = scope === 'all'
      ? records.map((record, index) => ({ row: withCode(record, index), index }))
      : [{ row: withCode(getRecord(recordIndex), recordIndex), index: recordIndex }]
    const jobs: PageJob[] = []
    const add = (rowInfo: { row: Record<string, unknown>; index: number }, pageIndex: number) => {
      jobs.push({ row: rowInfo.row, recordIndex: rowInfo.index, pageIndex, template: editorDocForPage(doc, pageIndex) })
    }
    if (order === 'page') {
      for (const pageIndex of pageIndices) for (const rowInfo of rows) add(rowInfo, pageIndex)
    } else {
      for (const rowInfo of rows) for (const pageIndex of pageIndices) add(rowInfo, pageIndex)
    }
    return jobs
  }

  function withCode(record: Record<string, unknown>, index: number): Record<string, unknown> {
    const pattern = doc.code?.pattern?.trim()
    if (!pattern) return record
    return { ...record, code: resolveCodePattern(pattern, record, index, doc.code) }
  }

  async function browserPrint(scope: 'current' | 'all') {
    if (printBusy) return
    if (scope === 'all' && !records.length) {
      status = 'No records to print'
      return
    }
    printBusy = true
    status = 'Preparing browser print…'
    document.getElementById('sld-print-root')?.remove()
    document.getElementById('sld-print-style')?.remove()
    const urls: string[] = []
    let printRoot: HTMLDivElement | null = null
    let printStyle: HTMLStyleElement | null = null
    try {
      const jobs = orderedPageJobs(scope, printPageScope, printOrder)
      if (!jobs.length) throw new Error('no pages to print')
      if (selectedPagesMixed(selectedPageIndexList(printPageScope))) {
        throw new Error('Browser print requires all selected pages to share the same size/layout. Use Export PDF or agent print for mixed page sizes.')
      }
      const settings = browserPrintSettings
      const page = browserPageSize()
      const paperWidthMm = Math.max(1, page.widthMm)
      const paperHeightMm = Math.max(1, page.heightMm)
      const firstPageSettings = effectivePageSettings(doc, doc.pages[jobs[0].pageIndex])
      const imageWidthMm = Math.max(1, firstPageSettings.size.widthMm)
      const imageHeightMm = Math.max(1, firstPageSettings.size.heightMm)
      const marginTopMm = Math.max(0, Number(settings.marginTopMm) || 0)
      const marginRightMm = Math.max(0, Number(settings.marginRightMm) || 0)
      const marginBottomMm = Math.max(0, Number(settings.marginBottomMm) || 0)
      const marginLeftMm = Math.max(0, Number(settings.marginLeftMm) || 0)
      const contentWidthMm = Math.max(0.1, paperWidthMm - marginLeftMm - marginRightMm)
      const contentHeightMm = Math.max(0.1, paperHeightMm - marginTopMm - marginBottomMm)
      const imageXmm = Math.round((marginLeftMm + Math.max(0, (contentWidthMm - imageWidthMm) / 2)) * 1000) / 1000
      const imageYmm = Math.round((marginTopMm + Math.max(0, (contentHeightMm - imageHeightMm) / 2)) * 1000) / 1000
      const useVectorPages = jobs.length > 10
      const pageMarkup: string[] = []
      for (let index = 0; index < jobs.length; index += 1) {
        status = `Preparing browser print ${index + 1}/${jobs.length}…`
        const job = jobs[index]
        const exportDocSource = { ...job.template, dpi: Number(settings.dpi) || 300 }
        if (useVectorPages) {
          const result = await exportDoc(exportDocSource, job.row, 'svg', job.recordIndex)
          const svgText = (await result.blob.text()).replace(/^<\?xml[^>]*>\s*/, '')
          pageMarkup.push(`<div class="sld-print-page">${svgText}</div>`)
        } else {
          const result = await exportDoc(exportDocSource, job.row, 'png', job.recordIndex)
          urls.push(URL.createObjectURL(result.blob))
        }
        await new Promise<void>((resolve) => setTimeout(resolve, 0))
      }
      const widthMm = paperWidthMm
      const heightMm = paperHeightMm
      printRoot = document.createElement('div')
      printRoot.id = 'sld-print-root'
      printRoot.setAttribute('aria-hidden', 'true')
      printRoot.innerHTML = useVectorPages
        ? pageMarkup.join('')
        : urls.map((url) => `<div class="sld-print-page"><img src="${url}" alt=""></div>`).join('')
      printStyle = document.createElement('style')
      printStyle.id = 'sld-print-style'
      printStyle.textContent = `
        #sld-print-root { position: fixed; left: -100000px; top: 0; display: block; visibility: hidden; pointer-events: none; }
        @media print {
          @page { size: ${widthMm}mm ${heightMm}mm; margin: 0; }
          html, body { margin: 0 !important; padding: 0 !important; background: #fff !important; height: auto !important; min-height: 0 !important; overflow: visible !important; }
          body > *:not(#sld-print-root) { display: none !important; }
          #sld-print-root { position: static !important; left: auto !important; width: auto !important; height: auto !important; max-height: none !important; overflow: visible !important; visibility: visible !important; display: block !important; }
          .sld-print-page { position: relative; display: block; width: ${widthMm}mm; height: ${heightMm}mm; overflow: hidden; page-break-after: always; break-after: page; }
          .sld-print-page:last-child { page-break-after: auto; break-after: auto; }
          .sld-print-page img, .sld-print-page > svg { position: absolute; left: ${imageXmm}mm; top: ${imageYmm}mm; display: block; width: ${imageWidthMm}mm; height: ${imageHeightMm}mm; object-fit: contain; }
        }
      `
      document.head.append(printStyle)
      document.body.append(printRoot)
      const images = Array.from(printRoot.querySelectorAll('img'))
      if (images.length > 0) status = 'Preparing browser print images 1/' + images.length + '…'
      for (let index = 0; index < images.length; index += 1) {
        status = `Preparing browser print images ${index + 1}/${images.length}…`
        const image = images[index]
        if (!(image.complete && image.naturalWidth > 0)) {
          await new Promise<void>((resolve) => {
            let settled = false
            const finish = () => {
              if (settled) return
              settled = true
              resolve()
            }
            image.onload = finish
            image.onerror = finish
            setTimeout(finish, 3000)
            void image.decode().then(finish).catch(finish)
          })
        }
        await new Promise<void>((resolve) => setTimeout(resolve, 0))
      }
      const cleanup = () => {
        for (const url of urls) URL.revokeObjectURL(url)
        printRoot?.remove()
        printStyle?.remove()
        printRoot = null
        printStyle = null
      }
      window.addEventListener('afterprint', cleanup, { once: true })
      setTimeout(cleanup, 120000)
      window.print()
      status = `Browser print: ${jobs.length} page${jobs.length === 1 ? '' : 's'} on ${widthMm} × ${heightMm} mm ${settings.dpi} dpi`
    } catch (error) {
      for (const url of urls) URL.revokeObjectURL(url)
      printRoot?.remove()
      printStyle?.remove()
      status = `Browser print failed: ${(error as Error).message}`
    } finally {
      printBusy = false
    }
  }

  function browserPageSize(): { widthMm: number; heightMm: number } {
    const settings = browserPrintSettings
    const preset = BROWSER_PAPER_SIZES[settings.paper]
    const baseWidth = preset ? preset.widthMm : Number(settings.widthMm || 210)
    const baseHeight = preset ? preset.heightMm : Number(settings.heightMm || 297)
    const landscape = settings.orientation === 'landscape'
    return landscape
      ? { widthMm: Math.max(baseWidth, baseHeight), heightMm: Math.min(baseWidth, baseHeight) }
      : { widthMm: Math.min(baseWidth, baseHeight), heightMm: Math.max(baseWidth, baseHeight) }
  }

  function browserPrintSummary(): string {
    const size = browserPageSize()
    const margins = [browserPrintSettings.marginTopMm, browserPrintSettings.marginRightMm, browserPrintSettings.marginBottomMm, browserPrintSettings.marginLeftMm]
    const marginText = margins.some((value) => Number(value) > 0) ? ` · margins ${margins.join('/')} mm` : ''
    return `${browserPrintSettings.paper} · ${browserPrintSettings.orientation} · ${size.widthMm} × ${size.heightMm} mm · ${browserPrintSettings.dpi} dpi${marginText}`
  }

  function setBrowserPaper(paper: string) {
    browserPrintSettings.paper = paper
    const preset = BROWSER_PAPER_SIZES[paper]
    if (preset) {
      browserPrintSettings.widthMm = preset.widthMm
      browserPrintSettings.heightMm = preset.heightMm
    }
  }

  $effect(() => {
    localStorage.setItem('sld.browserPrint', JSON.stringify(browserPrintSettings))
  })

  function applyPrinterDefaults() {
    const profile = selectedPrinter
    if (!profile) return
    if (profile.darkness !== undefined) darkness = Math.max(0, Math.min(30, Number(profile.darkness)))
    if (profile.speed !== undefined) speed = Math.max(1, Math.min(14, Number(profile.speed)))
  }

  function selectPrinter(id: string) {
    printerId = id
    applyPrinterDefaults()
  }

  function blankPrinterDraft(): PrinterProfile {
    if (agentPlatform === 'windows') {
      return {
        id: '', name: 'Windows printer queue', protocol: 'spool', language: 'zpl', mode: 'native',
        address: '', dpi: 203, widthMm: 150, heightMm: 100,
        darkness: 15, speed: 4, offsetXMm: 0, offsetYMm: 0,
        mediaSensor: 'gap', gapMm: 2,
      }
    }
    return {
      id: '', name: 'Network label printer', protocol: 'tcp', language: 'zpl', mode: 'native',
      address: '127.0.0.1:9100', dpi: 203, widthMm: 150, heightMm: 100,
      darkness: 15, speed: 4, offsetXMm: 0, offsetYMm: 0,
      mediaSensor: 'gap', gapMm: 2,
    }
  }

  function openPrinterSettings(profile?: PrinterProfile | null) {
    printerSettingsOpen = true
    printerError = ''
    printerMessage = ''
    const chosen = profile || selectedPrinter || printers[0] || null
    if (chosen) {
      printerDraft = JSON.parse(JSON.stringify(chosen)) as PrinterProfile
      printerIsNew = false
    } else {
      printerDraft = blankPrinterDraft()
      printerIsNew = true
    }
    printerDpiCustom = printerDraft ? ![203, 300, 600].includes(Number(printerDraft.dpi || 0)) : false
  }

  function editPrinterDraft(id: string) {
    const found = printers.find((profile) => profile.id === id)
    if (!found) return
    printerDraft = JSON.parse(JSON.stringify(found)) as PrinterProfile
    if (printerDraft.protocol === 'spool' && printerDraft.address?.startsWith('spool:')) {
      printerDraft.address = printerDraft.address.slice('spool:'.length)
    }
    printerIsNew = false
    printerDpiCustom = ![203, 300, 600].includes(Number(printerDraft.dpi || 0))
    printerError = ''
    printerMessage = ''
  }

  function newPrinterDraft() {
    printerDraft = blankPrinterDraft()
    printerIsNew = true
    printerDpiCustom = false
    printerError = ''
    printerMessage = ''
  }

  function resetPrinterDraft() {
    if (!printerDraft) return
    const base = blankPrinterDraft()
    printerDraft = { ...base, id: printerDraft.id, name: printerDraft.name }
    printerDpiCustom = false
    printerMessage = 'Fields reset to defaults.'
    printerError = ''
  }

  function setPrinterProtocol(protocol: string) {
    if (!printerDraft) return
    printerDraft.protocol = protocol
    const previous = printerDraft.address || ''
    if (protocol === 'tcp') {
      if (!previous || previous.startsWith('spool:') || previous.startsWith('usb:') || previous.startsWith('file:')) printerDraft.address = '127.0.0.1:9100'
    } else if (protocol === 'spool') {
      printerDraft.address = ''
    } else if (protocol === 'usb') {
      if (!previous || !previous.startsWith('usb:') && !previous.startsWith('/dev/')) printerDraft.address = 'usb:/dev/usb/lp0'
    } else if (protocol === 'file') {
      if (!previous.startsWith('file:')) printerDraft.address = 'file:/tmp/sld-jobs'
    }
  }

  function setPrinterLanguage(language: string) {
    if (!printerDraft) return
    printerDraft.language = language
    printerDraft.mode = language.endsWith('-raster') || ['sbpl', 'dpl', 'ipl'].includes(language) ? 'raster' : 'native'
  }

  function profileLanguageKey(profile: PrinterProfile | null | undefined): string {
    if (!profile) return 'zpl'
    const language = profile.language || 'zpl'
    if (language === 'sbpl' || language === 'dpl' || language === 'ipl') return language
    if (language.endsWith('-raster')) return language
    if (profile.mode === 'raster' && (language === 'zpl' || language === 'tspl')) return `${language}-raster`
    return language
  }

  function printerSummary(profile: PrinterProfile | null): string {
    if (!profile) return ''
    const languageKey = profileLanguageKey(profile)
    const language = languageKey === 'tspl' ? 'TSPL'
      : languageKey === 'tspl-raster' ? 'TSPL raster'
        : languageKey === 'zpl-raster' ? 'ZPL raster'
          : languageKey === 'sbpl' ? 'SBPL raster'
            : languageKey === 'dpl' ? 'DPL raster'
              : languageKey === 'ipl' ? 'IPL raster'
                : 'ZPL'
    const connection = profile.protocol === 'spool' ? 'spooler' : profile.protocol === 'usb' ? 'USB' : profile.protocol === 'file' ? 'file' : 'TCP'
    return `${connection} · ${language} · ${profile.dpi || 203} dpi · ${profile.widthMm || 0} × ${profile.heightMm || 0} mm · dark ${profile.darkness ?? 15} · speed ${profile.speed ?? 4}`
  }

  async function agentJSON(path: string, body?: Record<string, unknown>): Promise<Record<string, unknown>> {
    const token = localStorage.getItem('sld.agentToken')
    if (!token) throw new Error('Pair the agent first')
    const response = await fetch(`${AGENT_URL}${path}`, {
      method: body ? 'POST' : 'GET',
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
      body: body ? JSON.stringify(body) : undefined,
    })
    const data = (await response.json().catch(() => ({}))) as Record<string, unknown>
    if (!response.ok) throw new Error(String(data.error || `HTTP ${response.status}`))
    return data
  }

  async function savePrinterSettings(): Promise<PrinterProfile | null> {
    if (!printerDraft) return null
    printerBusy = true
    printerError = ''
    printerMessage = ''
    try {
      if (!printerDraft.name.trim()) throw new Error('Display name is required')
      if (Number(printerDraft.widthMm) < 10 || Number(printerDraft.heightMm) < 10) throw new Error('Paper size must be at least 10 mm')
      if (printerDraft.protocol === 'spool' && !String(printerDraft.address || '').trim()) throw new Error('Windows printer queue name is required')
      const data = await agentJSON('/v1/printers', { ...printerDraft })
      const list = Array.isArray(data.printers) ? (data.printers as PrinterProfile[]) : []
      printers = list
      const saved = list.find((profile) => (printerDraft?.id && profile.id === printerDraft.id) || profile.name === printerDraft?.name) || null
      if (saved) {
        printerDraft = JSON.parse(JSON.stringify(saved)) as PrinterProfile
        selectPrinter(saved.id)
        printerIsNew = false
      } else {
        await checkAgent()
      }
      printerMessage = `Saved ${printerDraft?.name || 'printer'}.`
      return saved
    } catch (error) {
      printerError = `Save failed: ${(error as Error).message}`
      return null
    } finally {
      printerBusy = false
    }
  }

  async function testPrinterSettings() {
    if (!printerDraft) return
    const saved = await savePrinterSettings()
    if (!saved) return
    printerBusy = true
    printerError = ''
    printerMessage = ''
    try {
      const data = await agentJSON('/v1/printers/test', { id: saved.id })
      printerMessage = String(data.message || 'Connection OK.')
    } catch (error) {
      printerError = `Test failed: ${(error as Error).message}`
    } finally {
      printerBusy = false
    }
  }

  async function makeDefaultPrinter() {
    if (!printerDraft) return
    const saved = printerIsNew ? await savePrinterSettings() : printerDraft
    if (!saved?.id) return
    printerBusy = true
    printerError = ''
    try {
      const data = await agentJSON('/v1/printers/default', { id: saved.id })
      printers = Array.isArray(data.printers) ? (data.printers as PrinterProfile[]) : printers
      printerMessage = `${saved.name} is now the default printer.`
    } catch (error) {
      printerError = `Set default failed: ${(error as Error).message}`
    } finally {
      printerBusy = false
    }
  }

  async function deletePrinterProfile() {
    if (!printerDraft?.id) return
    if (!window.confirm(`Delete printer “${printerDraft.name}”?`)) return
    printerBusy = true
    printerError = ''
    try {
      const data = await agentJSON('/v1/printers/delete', { id: printerDraft.id })
      printers = Array.isArray(data.printers) ? (data.printers as PrinterProfile[]) : printers
      const fallback = printers.find((profile) => profile.default) || printers[0]
      printerId = fallback?.id || ''
      applyPrinterDefaults()
      openPrinterSettings(fallback || null)
      printerMessage = 'Printer deleted.'
    } catch (error) {
      printerError = `Delete failed: ${(error as Error).message}`
    } finally {
      printerBusy = false
    }
  }

  function openPrintModal(): void {
    printOpen = true
    void checkAgent()
  }

  function openAgentModal(): void {
    agentOpen = true
    void checkAgent()
  }

  function versionAtLeast(version: string, minimum: string): boolean {
    const parse = (value: string) => value.split(/[^0-9]+/).filter(Boolean).slice(0, 3).map((part) => Number(part) || 0)
    const have = parse(version)
    const need = parse(minimum)
    for (let index = 0; index < 3; index += 1) {
      const a = have[index] || 0
      const b = need[index] || 0
      if (a > b) return true
      if (a < b) return false
    }
    return true
  }

  async function fetchAgent(input: string, init?: RequestInit): Promise<Response> {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), 2500)
    try {
      return await fetch(input, { ...init, signal: controller.signal })
    } finally {
      clearTimeout(timer)
    }
  }

  async function checkAgent() {
    const seq = ++agentCheckSeq
    agentPaired = Boolean(localStorage.getItem('sld.agentToken'))
    try {
      const health = await fetchAgent(`${AGENT_URL}/v1/health`).then((r) => r.json())
      if (seq !== agentCheckSeq) return
      if (!health?.ok) throw new Error('Agent is not ready')
      agentOnline = true
      agentBlockedOrigin = false
      agentPlatform = String(health.platform || '')
      if (agentPaired) {
        const token = localStorage.getItem('sld.agentToken') || ''
        const response = await fetchAgent(`${AGENT_URL}/v1/printers`, {
          headers: { Authorization: `Bearer ${token}` },
        })
        if (seq !== agentCheckSeq) return
        if (response.status === 401) {
          localStorage.removeItem('sld.agentToken')
          agentPaired = false
          printers = []
          agentMessage = 'Agent found. Pairing token expired.'
          return
        }
        if (!response.ok) throw new Error(`printers HTTP ${response.status}`)
        const data = (await response.json()) as { printers?: PrinterProfile[]; defaultId?: string }
        if (seq !== agentCheckSeq) return
        const nextPrinters = Array.isArray(data.printers) ? data.printers : []
        if (JSON.stringify(nextPrinters) !== JSON.stringify(printers)) {
          printers = nextPrinters
        }
        const current = printers.some((profile) => profile.id === printerId)
        const nextId = current ? printerId : (data.defaultId || printers.find((profile) => profile.default)?.id || printers[0]?.id || '')
        if (nextId !== printerId) {
          printerId = nextId
          applyPrinterDefaults()
        }
        const version = String(health.version || '?')
        const nextMessage = versionAtLeast(version, '1.2.0')
          ? `Agent v${version} connected · ${printers.length} printer(s)`
          : `Agent v${version} connected · update agent for custom font sync · ${printers.length} printer(s)`
        if (nextMessage !== agentMessage) agentMessage = nextMessage
      } else {
        const nextMessage = `Agent found (v${health.version || '?'}). Enter pairing code.`
        if (nextMessage !== agentMessage) agentMessage = nextMessage
      }
    } catch {
      if (seq !== agentCheckSeq) return
      agentOnline = false
      agentPlatform = ''
      // A normal fetch can be blocked by CORS even when the agent is running.
      // An opaque no-cors probe distinguishes "not running" from "origin denied".
      let blocked = false
      try {
        await fetchAgent(`${AGENT_URL}/v1/health`, { mode: 'no-cors', cache: 'no-store' })
        blocked = true
      } catch {}
      if (seq !== agentCheckSeq) return
      agentBlockedOrigin = blocked
      const nextMessage = blocked
        ? `Agent is running at 127.0.0.1:17890, but this site origin (${SITE_ORIGIN}) is not allowed. Restart the agent with -allowed-origins ${SITE_ORIGIN}.`
        : agentPaired ? 'Agent offline at 127.0.0.1:17890' : 'Agent not found at 127.0.0.1:17890'
      if (nextMessage !== agentMessage) agentMessage = nextMessage
    }
  }

  async function pairAgent() {
    try {
      const response = await fetch(`${AGENT_URL}/v1/pair`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code: pairCode.trim() }),
      })
      const data = (await response.json()) as { token?: string; error?: string }
      if (!response.ok || !data.token) throw new Error(data.error || `HTTP ${response.status}`)
      localStorage.setItem('sld.agentToken', data.token)
      pairCode = ''
      await checkAgent()
    } catch (error) {
      agentMessage = `Pairing failed: ${(error as Error).message}`
    }
  }

  async function rotateAgentToken(): Promise<void> {
    const token = localStorage.getItem('sld.agentToken')
    if (!token) {
      agentMessage = 'Pair the agent first'
      return
    }
    if (!window.confirm('Rotate the agent token? Other browsers will need to pair again.')) return
    try {
      const response = await fetch(`${AGENT_URL}/v1/token/rotate`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
        body: '{}',
      })
      const data = (await response.json().catch(() => ({}))) as { ok?: boolean; token?: string; error?: string }
      if (!response.ok || !data.ok || !data.token) throw new Error(data.error || `HTTP ${response.status}`)
      localStorage.setItem('sld.agentToken', data.token)
      agentPaired = true
      agentMessage = 'Agent token rotated.'
    } catch (error) {
      agentMessage = `Token rotation failed: ${(error as Error).message}`
    }
  }

  function disconnectAgent() {
    localStorage.removeItem('sld.agentToken')
    agentPaired = false
    printers = []
    printerId = ''
    agentMessage = 'Agent disconnected'
  }

  function confirmReset(detail: string): boolean {
    return window.confirm(`Reset confirmation\n\n${detail}\n\nThis cannot be undone unless you downloaded a backup.`)
  }

  async function downloadBackup(): Promise<void> {
    resetBusy = true
    resetMessage = 'Preparing backup…'
    try {
      const savedTemplates = db
        ? await dbRequest<TemplateDoc[]>('readonly', 'templates', (store) => store.getAll())
        : []
      let customFontMeta: Array<{ id: string; family: string; fileName: string; createdAt: number }> = []
      try {
        customFontMeta = (await listCustomFonts()).map(({ id, family, fileName, createdAt }) => ({ id, family, fileName, createdAt }))
      } catch {}
      const payload = {
        app: 'Simple Label Designer Web Edition',
        version: APP_VERSION,
        exportedAt: new Date().toISOString(),
        currentTemplate: JSON.parse(JSON.stringify(doc)),
        rows: JSON.parse(JSON.stringify(records)),
        rawRows: JSON.parse(JSON.stringify(rawRecords)),
        formats: dataFormats,
        excel: excelState(),
        templates: savedTemplates,
        browserPrintSettings,
        dataProfiles,
        customFonts: customFontMeta,
      }
      const stamp = new Date().toISOString().replace(/[:.]/g, '-')
      downloadBlob(new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' }), `sld-web-backup-${stamp}.json`)
      resetMessage = 'Backup downloaded (templates, rows, print setup, data profiles; font binaries excluded).'
    } catch (error) {
      resetMessage = `Backup failed: ${(error as Error).message}`
    } finally {
      resetBusy = false
    }
  }

  function resetPageSetup(): void {
    if (!confirmReset('Reset browser print paper, orientation, DPI and margins to defaults?')) return
    browserPrintSettings = defaultBrowserPrintSettings()
    browserDpiCustom = false
    try { localStorage.removeItem('sld.browserPrint') } catch {}
    resetMessage = 'Page and print setup reset to defaults.'
    status = resetMessage
  }

  function resetWorkspace(): void {
    if (!confirmReset('Reset the current draft and loaded data to a blank label? Saved templates are kept.')) return
    newTemplate()
    resetMessage = 'Current workspace reset to a blank label.'
    status = resetMessage
  }

  function resetStaticData(): void {
    if (!confirmReset('Clear imported/static rows and saved data sources? The current label design is kept.')) return
    setRows([])
    records = []
    rawRecords = []
    recordIndex = 0
    excelSheets = []
    excelSheetChoice = '0'
    excelFileName = ''
    excelJoin = null
    joinOpen = false
    dataProfiles = []
    dataProfileId = ''
    dataFormats = '{}'
    dataFormatSpecs = {}
    formatDraftSpecs = {}
    formatDraftJson = '{}'
    sqlPassword = ''
    dynamicStatus = ''
    try {
      localStorage.removeItem(DATA_PROFILES_KEY)
      localStorage.removeItem(LAST_DATA_PROFILE_KEY)
    } catch {}
    scheduleAutosave()
    resetMessage = 'Static rows and saved data sources cleared. Label design kept.'
    status = resetMessage
  }

  async function resetSavedTemplates(): Promise<void> {
    if (!canWriteStorage()) return
    if (!db) {
      resetMessage = 'IndexedDB is not ready.'
      return
    }
    if (!confirmReset('Delete all saved templates? The current draft is kept.')) return
    resetBusy = true
    try {
      await dbRequest('readwrite', 'templates', (store) => store.clear())
      await refreshTemplates()
      selectedTemplate = ''
      resetMessage = 'All saved templates deleted. Current draft is unchanged.'
      status = resetMessage
    } catch (error) {
      resetMessage = `Template reset failed: ${(error as Error).message}`
    } finally {
      resetBusy = false
    }
  }

  async function resetCustomFonts(): Promise<void> {
    if (!confirmReset('Remove all uploaded custom fonts from this browser?')) return
    resetBusy = true
    try {
      await clearCustomFonts()
      editorApi?.resetFonts?.()
      resetMessage = 'Custom fonts removed.'
      status = resetMessage
    } catch (error) {
      resetMessage = `Font reset failed: ${(error as Error).message}`
    } finally {
      resetBusy = false
    }
  }

  function resetAgentPairing(): void {
    if (!confirmReset('Remove this browser’s agent pairing token? Printer profiles stored on the agent are not deleted.')) return
    disconnectAgent()
    resetMessage = 'Agent pairing removed. Printer profiles on the agent are unchanged.'
    status = resetMessage
  }

  async function resetOfflinePack(): Promise<void> {
    if (!confirmReset('Remove the downloaded offline renderer and cached fonts? Help → Offline can download them again.')) return
    resetBusy = true
    try {
      if ('caches' in window) await caches.delete('sld-pwa-offline-v1')
      editorApi?.forgetOfflinePack?.()
      resetMessage = 'Offline pack removed. Help → Offline can download it again.'
      status = resetMessage
    } catch (error) {
      resetMessage = `Offline pack reset failed: ${(error as Error).message}`
    } finally {
      resetBusy = false
    }
  }

  async function printViaAgent() {
    const token = localStorage.getItem('sld.agentToken')
    if (!token || !printerId) {
      agentMessage = 'Pair the agent and choose a printer first'
      return
    }
    const jobs = orderedPageJobs('current', printPageScope, printOrder)
    agentPrintBusy = true
    agentMessage = 'Syncing fonts to agent…'
    try {
      const templates = await Promise.all(jobs.map((job) => templateForAgent(job.template)))
      const synced = await syncAgentFonts(token)
      agentMessage = synced ? `Synced ${synced} font(s); printing current record…` : 'Printing current record via agent…'
      let last: { bytes?: number; jobId?: string } = {}
      for (let index = 0; index < jobs.length; index += 1) {
        const job = jobs[index]
        if (jobs.length > 1) agentMessage = `Printing page ${index + 1}/${jobs.length} via agent…`
        const response = await fetch(`${AGENT_URL}/v1/print`, {
          method: 'POST',
          headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
          body: JSON.stringify({ printer: printerId, template: templates[index], data: job.row, index: job.recordIndex, copies, darkness, speed }),
        })
        const data = (await response.json()) as { ok?: boolean; error?: string; bytes?: number; jobId?: string }
        if (!response.ok || !data.ok) throw new Error(data.error || `HTTP ${response.status}`)
        last = data
      }
      agentMessage = jobs.length > 1
        ? `Printed ${jobs.length} page(s) via agent`
        : `Printed ${last.bytes || 0} bytes · ${last.jobId || ''}`
    } catch (error) {
      agentMessage = `Print failed: ${(error as Error).message}`
    } finally {
      agentPrintBusy = false
    }
  }

  function markUpdateAvailable(worker: ServiceWorker | null): void {
    updateWorker = worker
    updateReady = true
    updateApplying = false
  }

  function onUpdateAvailable(event: Event): void {
    const detail = (event as CustomEvent<{ worker?: ServiceWorker }>).detail
    markUpdateAvailable(detail?.worker || null)
  }

  async function applyUpdate(): Promise<void> {
    if (updateApplying) return
    updateApplying = true
    try {
      let worker = updateWorker
      if (!worker && 'serviceWorker' in navigator) {
        const registration = await navigator.serviceWorker.getRegistration()
        worker = registration?.waiting || null
      }
      if (worker) {
        await new Promise<void>((resolve) => {
          let settled = false
          const finish = () => {
            if (settled) return
            settled = true
            resolve()
          }
          navigator.serviceWorker.addEventListener('controllerchange', finish, { once: true })
          worker?.postMessage({ type: 'SKIP_WAITING' })
          setTimeout(finish, 1500)
        })
      }
      window.location.reload()
    } catch {
      window.location.reload()
    }
  }

  onMount(() => {
    window.addEventListener('sld:update-ready', onUpdateAvailable)
    const pending = (window as unknown as { __sldUpdateWorker?: ServiceWorker }).__sldUpdateWorker
    if (pending) markUpdateAvailable(pending)
    return () => window.removeEventListener('sld:update-ready', onUpdateAvailable)
  })

  onMount(() => {
    const locks = (navigator as unknown as {
      locks?: { request: (name: string, options: { ifAvailable?: boolean }, callback: (lock: unknown) => Promise<void> | void) => Promise<void> }
    }).locks
    if (!locks) return
    void locks.request('sld-pwa-editor-write', { ifAvailable: true }, async (lock) => {
      if (!lock) {
        storageWritable = false
        return
      }
      storageWritable = true
      await new Promise<void>((resolve) => { releaseStorageLock = resolve })
    })
    return () => {
      releaseStorageLock?.()
      releaseStorageLock = null
    }
  })

  onMount(() => {
    if (typeof BroadcastChannel === 'undefined') return
    const channel = new BroadcastChannel('sld-pwa-tabs')
    const seen = new Map<string, number>()
    const announce = (type: string) => channel.postMessage({ type, id: TAB_ID, ts: Date.now() })
    const refresh = () => {
      const now = Date.now()
      for (const [id, timestamp] of seen) if (now - timestamp > 12000) seen.delete(id)
      otherTabCount = seen.size
    }
    channel.onmessage = (event: MessageEvent<{ type?: string; id?: string }>) => {
      const data = event.data
      if (!data?.id || data.id === TAB_ID) return
      seen.set(data.id, Date.now())
      if (seen.size > otherTabCount) tabWarningDismissed = false
      otherTabCount = seen.size
      if (data.type === 'hello') announce('ping')
    }
    announce('hello')
    const heartbeat = window.setInterval(() => {
      refresh()
      announce('ping')
    }, 5000)
    const bye = () => channel.postMessage({ type: 'bye', id: TAB_ID })
    window.addEventListener('beforeunload', bye)
    return () => {
      window.clearInterval(heartbeat)
      window.removeEventListener('beforeunload', bye)
      bye()
      channel.close()
    }
  })

  onMount(async () => {
    records = getRows()
    try {
      db = await openDB()
      const saved = await dbRequest<{
        template?: TemplateDoc
        rows?: Record<string, unknown>[]
        rawRows?: Record<string, unknown>[]
        formats?: string
        excel?: { fileName?: string; choice?: string; sheets?: ExcelSheet[]; join?: TableJoinConfig | null }
      } | undefined>('readonly', 'state', (s) => s.get('editor-current'))
      if (saved?.template?.pages?.length || saved?.template?.elements) {
        doc = normalizeTemplateDoc(saved.template)
        activePageIndex = 0
        pendingFocusElementId = ''
        editorKey += 1
      }
      if (typeof saved?.formats === 'string') {
        dataFormats = saved.formats
        dataFormatSpecs = parseDataFormats(saved.formats)
      }
      if (Array.isArray(saved?.rawRows)) rawRecords = saved.rawRows
      else if (Array.isArray(saved?.rows)) rawRecords = saved.rows
      if (Array.isArray(saved?.rows)) {
        setRows(saved.rows)
        records = getRows()
        recordIndex = 0
      }
      if (saved?.excel && Array.isArray(saved.excel.sheets)) {
        const restored = saved.excel.sheets.filter((sheet): sheet is ExcelSheet =>
          !!sheet && typeof sheet.name === 'string' && Array.isArray(sheet.rows))
        if (restored.length) {
          excelSheets = restored
          excelFileName = String(saved.excel.fileName || '')
          const savedJoin = saved.excel.join && saved.excel.join.baseTable && Array.isArray(saved.excel.join.joins)
            ? saved.excel.join
            : null
          excelJoin = savedJoin && !validateTableJoin(restored, savedJoin) ? savedJoin : null
          const choice = String(saved.excel.choice || '0')
          excelSheetChoice = (choice === 'join' && excelJoin) || choice === 'all' || (Number.isInteger(Number(choice)) && Number(choice) >= 0 && Number(choice) < restored.length) ? choice : '0'
        }
      }
      await refreshTemplates()
      dbReady = true
      status = 'Storage ready'
    } catch (error) {
      status = `Storage unavailable: ${(error as Error).message}`
    }
    if (dataProfileId && dataProfiles.some((profile) => profile.id === dataProfileId)) applyDataProfile(dataProfileId)
  })
  onMount(() => {
    const refresh = () => { if (!document.hidden) void checkAgent() }
    refresh()
    const timer = window.setInterval(refresh, 5000)
    window.addEventListener('focus', refresh)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      window.clearInterval(timer)
      window.removeEventListener('focus', refresh)
      document.removeEventListener('visibilitychange', refresh)
    }
  })
  function handleAppKeydown(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented) return
    const closers: Array<[boolean, () => void]> = [
      [pageSettingsOpen, () => { pageSettingsOpen = false }],
      [settingsOpen, () => { settingsOpen = false }],
      [iconsOpen, () => { iconsOpen = false }],
      [characterOpen, () => { characterOpen = false }],
      [joinOpen, () => { joinOpen = false }],
      [formatOpen, () => { formatOpen = false }],
      [dataOpen, () => { dataOpen = false }],
      [printerSettingsOpen, () => { printerSettingsOpen = false }],
      [storageOpen, () => { storageOpen = false }],
      [aboutOpen, () => { aboutOpen = false }],
      [agentOpen, () => { agentOpen = false }],
      [printOpen, () => { printOpen = false }],
      [exportOpen, () => { exportOpen = false }],
      [saveAsOpen, () => { saveAsOpen = false }],
      [openOpen, () => { openOpen = false }],
    ]
    const found = closers.find(([open]) => open)
    if (!found) return
    event.preventDefault()
    found[1]()
  }

</script>

<svelte:window onkeydown={handleAppKeydown} />

<div class="app-shell">
  {#if updateReady}
    <div class="update-banner" role="status">
      <span>New version available. Reload to apply it.</span>
      <button type="button" class="btn primary small" onclick={applyUpdate} disabled={updateApplying}>{updateApplying ? 'Updating…' : 'Reload'}</button>
      <button type="button" class="icon-btn" title="Later" onclick={() => (updateReady = false)}>×</button>
    </div>
  {/if}
  {#if !storageWritable}
    <div class="readonly-banner" role="status">
      <span>This tab is view-only because another SLD tab is active. Changes here are not saved.</span>
      <button type="button" class="btn small" onclick={() => window.location.reload()}>Reload</button>
    </div>
  {/if}
  {#if otherTabCount > 0 && !tabWarningDismissed}
    <div class="tab-banner" role="status">
      <span>{otherTabCount} other SLD tab{otherTabCount === 1 ? '' : 's'} open. Changes in this tab can overwrite the other tab; close one tab or export a backup.</span>
      <button type="button" class="btn small" onclick={() => (tabWarningDismissed = true)}>Dismiss</button>
    </div>
  {/if}
  <header class="app-toolbar">
    <div class="app-actions">
      <button type="button" onclick={newTemplate}><Icon name="filePlus" size={14} /> New</button>
      <button type="button" onclick={() => (openOpen = true)}><Icon name="folderOpen" size={14} /> Open</button>
      <button type="button" onclick={saveTemplate}><Icon name="save" size={14} /> Save</button>
      <button type="button" onclick={openSaveAs}><Icon name="saveAs" size={14} /> Save As</button>
      <button type="button" onclick={() => { exportScope = 'current'; exportOpen = true }}><Icon name="download" size={14} /> Export</button>
      <button type="button" onclick={() => editorApi?.openPreview()}><Icon name="eye" size={14} /> Preview</button>
      <button type="button" onclick={openPrintModal}><Icon name="print" size={14} /> Print</button>
      <span class="toolbar-divider"></span>
      <button type="button" class="icon-action" title="Undo" onclick={() => editorApi?.undo()} disabled={!editorCaps.canUndo}><Icon name="undo" size={15} /></button>
      <button type="button" class="icon-action" title="Redo" onclick={() => editorApi?.redo()} disabled={!editorCaps.canRedo}><Icon name="redo" size={15} /></button>
      <button type="button" class="icon-action" title="Cut" onclick={() => editorApi?.cut()} disabled={!editorCaps.hasSelection}><Icon name="cut" size={15} /></button>
      <button type="button" class="icon-action" title="Copy" onclick={() => editorApi?.copy()} disabled={!editorCaps.hasSelection}><Icon name="copy" size={15} /></button>
      <button type="button" class="icon-action" title="Paste" onclick={() => editorApi?.paste()} disabled={!editorCaps.canPaste}><Icon name="paste" size={15} /></button>
      <button type="button" class="icon-action" title="Duplicate" onclick={() => editorApi?.duplicate()} disabled={!editorCaps.hasSelection}><Icon name="duplicate" size={15} /></button>
      <button type="button" class="icon-action" title="Delete" onclick={() => editorApi?.remove()} disabled={!editorCaps.hasSelection}><Icon name="trash" size={15} /></button>
      <button type="button" onclick={() => (dataOpen = true)}><Icon name="connectors" size={14} /> Data</button>
      <button type="button" onclick={openIconsDialog}><Icon name="icons" size={14} /> SVG Icons</button>
      <button type="button" onclick={openCharacterDialog}><Icon name="text" size={14} /> Character</button>
      <div class="app-utility">
        <button type="button" class="icon-action" class:is-off={!leftPanelOpen} title={leftPanelOpen ? 'Hide objects panel' : 'Show objects panel'} onclick={() => (leftPanelOpen = !leftPanelOpen)}><Icon name="panelLeft" size={15} /></button>
        <button type="button" class="icon-action" class:is-off={!rightPanelOpen} title={rightPanelOpen ? 'Hide properties panel' : 'Show properties panel'} onclick={() => (rightPanelOpen = !rightPanelOpen)}><Icon name="panelRight" size={15} /></button>
        <span class="toolbar-divider"></span>
        <button type="button" class="icon-action" title="Validate" onclick={() => editorApi?.openValidation()}><Icon name="audit" size={15} /></button>
        <button type="button" class="icon-action" title="Settings" onclick={() => (settingsOpen = true)}><Icon name="sliders" size={15} /></button>
        <button type="button" class="icon-action" title="Setup" onclick={() => editorApi?.openSettings()}><Icon name="settings" size={15} /></button>
        <button type="button" class="icon-action" title="Maximize" onclick={() => editorApi?.toggleFullscreen()}><Icon name="fullscreen" size={15} /></button>
        <button type="button" class="icon-action" title="Agent" onclick={openAgentModal}><Icon name="agent" size={15} /></button>
        <button type="button" class="icon-action" title="Help" onclick={() => editorApi?.openHelp()}><Icon name="help" size={15} /></button>
        <button type="button" class="icon-action" title="About" onclick={() => (aboutOpen = true)}><Icon name="info" size={15} /></button>
      </div>
    </div>
  </header>

  <div class="editor-host">
    {#key `${editorKey}:${activePageIndex}`}
      <KonvaEditor
        doc={editorDoc}
        templateId={doc.id || 'local'}
        permissions={['template.edit']}
        leftPanelOpen={leftPanelOpen}
        rightPanelOpen={rightPanelOpen}
        {recordIndex}
        recordCount={records.length}
        dataRecords={records}
        onrecordchange={(index) => { recordIndex = index }}
        appStatus={status}
        agentStatus={agentStatusText}
        {theme}
        pages={pageSummaries}
        pageIndex={activePageIndex}
        pageEntries={pageEditorEntries}
        {multiPageEnabled}
        {enabledBarcodes}
        blockedByAppModal={appModalOpen}
        focusElementId={pendingFocusElementId}
        onFocusDone={() => { pendingFocusElementId = '' }}
        onFocusElement={focusPageElement}
        onSelectPage={selectPage}
        onAddPage={addPage}
        onDuplicatePage={duplicateActivePage}
        onMovePage={moveActivePage}
        onDeletePage={deleteActivePage}
        onRenamePage={renamePage}
        onPageSettings={openPageSettings}
        onready={(api) => { editorApi = api }}
        oncapabilities={(caps) => { editorCaps = caps }}
        onchange={onEditorChange}
        onthumbnail={() => {}}
        onerror={(message) => { status = message }}
      />
    {/key}
  </div>

  <input bind:this={fileInput} type="file" accept=".sld,application/json" class="hidden-input" onchange={onFile} />
  <input bind:this={dataInput} type="file" accept=".json,.csv,.tsv,.xlsx,.xls,.mdb,.accdb" class="hidden-input" onchange={importData} />

  {#if openOpen}
    <div class="modal-backdrop" onclick={() => (openOpen = false)}>
      <div class="modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <h2>Templates</h2>
          <button type="button" class="icon-btn" onclick={() => (openOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <div class="row">
            <button type="button" class="btn primary" onclick={() => { newTemplate(); openOpen = false }}><Icon name="filePlus" size={14} /> New blank</button>
            <button type="button" class="btn" onclick={openFile}><Icon name="folderOpen" size={14} /> Import .sld file…</button>
            <span class="hint" style="margin-left:auto">{templates.length} saved</span>
          </div>
          <h3>Saved templates</h3>
          {#if templates.length}
            <div class="template-manager">
              {#each templates as template (template.id)}
                <div class="template-row">
                  <div class="template-info">
                    <strong>{template.name}</strong>
                    <span>{template.widthMm || '?'} × {template.heightMm || '?'} mm · {template.objects} object{template.objects === 1 ? '' : 's'}{template.pages > 1 ? ` · ${template.pages} pages` : ''}</span>
                  </div>
                  <div class="template-actions">
                    <button type="button" class="btn small primary" onclick={() => { void loadTemplate(template.id); openOpen = false }}>Open</button>
                    <button type="button" class="btn small" onclick={() => duplicateTemplate(template.id)}>Duplicate</button>
                    <button type="button" class="btn small" onclick={() => downloadTemplate(template.id)}>Export</button>
                    <button type="button" class="btn small danger" onclick={() => deleteTemplate(template.id)}>Delete</button>
                  </div>
                </div>
              {/each}
            </div>
          {:else}
            <p class="hint">No saved templates yet. Save the current label or import a .sld file.</p>
          {/if}
        </div>
      </div>
    </div>
  {/if}

  {#if saveAsOpen}
    <div class="modal-backdrop" onclick={() => (saveAsOpen = false)}>
      <div class="modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <h2>Save As</h2>
          <button type="button" class="icon-btn" onclick={() => (saveAsOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <label class="field">Template name<input bind:value={saveAsName} /></label>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => (saveAsOpen = false)}>Cancel</button>
          <button type="button" class="btn primary" onclick={confirmSaveAs}>Save As</button>
        </div>
      </div>
    </div>
  {/if}

  {#if exportOpen}
    <div class="modal-backdrop" onclick={() => (exportOpen = false)}>
      <div class="modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <h2>Export</h2>
          <button type="button" class="icon-btn" onclick={() => (exportOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <div class="grid2">
            <label class="field">Records
              <select bind:value={exportScope}>
                <option value="current">Current record</option>
                <option value="all">All records ({records.length})</option>
              </select>
            </label>
            <label class="field">Format
              <select bind:value={exportFormat}>
                <option value="pdf">PDF</option>
                <option value="png">PNG</option>
                <option value="svg">SVG</option>
                <option value="jpeg">JPEG</option>
              </select>
            </label>
          </div>
          {#if doc.pages.length > 1}
            <div class="grid2">
              <label class="field">Pages
                <select bind:value={exportPageScope}>
                  <option value="all">All pages ({doc.pages.length})</option>
                  <option value="current">Current page ({pageLabel(doc.pages[activePageIndex], activePageIndex)})</option>
                </select>
              </label>
              <label class="field">Page order
                <select bind:value={exportOrder}>
                  <option value="record">Record → Pages</option>
                  <option value="page">Pages → Records</option>
                </select>
              </label>
            </div>
          {/if}
          {#if exportPageWarnings.length}
            <div class="warn-box" role="status">
              <strong>Page settings warning</strong>
              <ul>{#each exportPageWarnings as line}<li>{line}</li>{/each}</ul>
            </div>
          {/if}
          <p class="hint">All-record PNG, SVG and JPEG exports are packaged as ZIP files. Multiple pages with raster formats also produce a ZIP; PDF stays one multi-page document.</p>
          {#if exportFormat === 'pdf' || exportFormat === 'svg'}
            <p class="hint">Vector output: text, shapes, barcodes and tables stay editable; embedded images remain raster at their source resolution.</p>
          {/if}
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => (exportOpen = false)}>Cancel</button>
          <button type="button" class="btn primary" onclick={runExport} disabled={exportBusy}>{exportBusy ? 'Exporting…' : 'Export'}</button>
        </div>
      </div>
    </div>
  {/if}

  {#if printOpen}
    <div class="modal-backdrop" onclick={() => (printOpen = false)}>
      <div class="modal print-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <h2>Print</h2>
          <button type="button" class="icon-btn" onclick={() => (printOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          {#if doc.pages.length > 1}
            <div class="grid2">
              <label class="field">Pages
                <select bind:value={printPageScope}>
                  <option value="all">All pages ({doc.pages.length})</option>
                  <option value="current">Current page ({pageLabel(doc.pages[activePageIndex], activePageIndex)})</option>
                </select>
              </label>
              <label class="field">Print order
                <select bind:value={printOrder}>
                  <option value="record">Record → Pages</option>
                  <option value="page">Pages → Records</option>
                </select>
              </label>
            </div>
          {/if}
          {#if printWarnings.length}
            <div class="warn-box" role="status">
              <strong>Page settings warning</strong>
              <ul>{#each printWarnings as line}<li>{line}</li>{/each}</ul>
            </div>
          {/if}
          {#if browserPrintMixed}
            <p class="hint">Browser print is disabled because the selected pages use different sizes/layouts. Use Export PDF or agent print instead.</p>
          {/if}
          <h3>Browser print</h3>
          <p class="hint">Opens the normal browser print dialog. Works offline and needs no agent.</p>
          <details class="print-page-setup">
            <summary>Page setup · {browserPrintSummary()}</summary>
            <div class="grid2">
              <label class="field">Paper size
                <select value={browserPrintSettings.paper} onchange={(event) => setBrowserPaper(event.currentTarget.value)}>
                  <option value="A4">A4 · 210 × 297 mm</option>
                  <option value="A5">A5 · 148 × 210 mm</option>
                  <option value="Letter">Letter · 215.9 × 279.4 mm</option>
                  <option value="4x6">4 × 6 in</option>
                  <option value="Custom">Custom</option>
                </select>
              </label>
              <label class="field">Orientation
                <select value={browserPrintSettings.orientation} onchange={(event) => (browserPrintSettings.orientation = event.currentTarget.value as 'portrait' | 'landscape')}>
                  <option value="portrait">Portrait</option>
                  <option value="landscape">Landscape</option>
                </select>
              </label>
            </div>
            {#if browserPrintSettings.paper === 'Custom'}
              <div class="grid2">
                <label class="field">Paper width (mm)<input type="number" min="10" step="0.1" bind:value={browserPrintSettings.widthMm} /></label>
                <label class="field">Paper height (mm)<input type="number" min="10" step="0.1" bind:value={browserPrintSettings.heightMm} /></label>
              </div>
            {/if}
            <div class="grid2">
              <label class="field">Resolution
                <select value={browserDpiCustom || ![203, 300, 600].includes(Number(browserPrintSettings.dpi || 300)) ? 'custom' : String(browserPrintSettings.dpi || 300)} onchange={(event) => {
                  const value = event.currentTarget.value
                  if (value === 'custom') {
                    browserDpiCustom = true
                  } else {
                    browserDpiCustom = false
                    browserPrintSettings.dpi = Number(value)
                  }
                }}>
                  <option value="203">203 dpi</option>
                  <option value="300">300 dpi</option>
                  <option value="600">600 dpi</option>
                  <option value="custom">Custom…</option>
                </select>
              </label>
              {#if browserDpiCustom}
                <label class="field">Custom DPI (72–1200)<input type="number" min="72" max="1200" bind:value={browserPrintSettings.dpi} /></label>
              {/if}
            </div>
            <div class="grid4">
              <label class="field">Margin top (mm)<input type="number" min="0" step="0.1" bind:value={browserPrintSettings.marginTopMm} /></label>
              <label class="field">Right (mm)<input type="number" min="0" step="0.1" bind:value={browserPrintSettings.marginRightMm} /></label>
              <label class="field">Bottom (mm)<input type="number" min="0" step="0.1" bind:value={browserPrintSettings.marginBottomMm} /></label>
              <label class="field">Left (mm)<input type="number" min="0" step="0.1" bind:value={browserPrintSettings.marginLeftMm} /></label>
            </div>
          </details>
          <div class="print-browser-actions">
            <button type="button" class="btn primary" onclick={() => browserPrint('current')} disabled={printBusy || browserPrintMixed}>{printBusy ? 'Preparing…' : 'Print current'}</button>
            <button type="button" class="btn" onclick={() => browserPrint('all')} disabled={printBusy || browserPrintMixed}>{printBusy ? 'Preparing…' : `Print all (${records.length})`}</button>
          </div>
          <details class="optional-block" open={agentOnline || agentPaired}>
            <summary>Print via SLD Agent <span class="optional-tag">Optional</span></summary>
            <p class="hint">{agentMessage}</p>
            {#if !agentOnline}
              <p class="hint">Dedicated label printers require the optional local agent, running on demand. No service is needed.</p>
              <a class="btn" href={agentDownload.href} target="_blank" rel="noopener noreferrer">{agentDownload.label}</a>
              <p class="hint">Run <span class="mono">{agentDownload.command}</span> while printing, then refresh.</p>
            {:else if !agentPaired}
              <div class="row">
                <input bind:value={pairCode} placeholder="Pairing code" inputmode="numeric" />
                <button type="button" class="btn" onclick={pairAgent}>Pair agent</button>
              </div>
            {:else}
              <div class="print-printer-row">
                <label class="field">Printer
                  <select value={printerId} onchange={(event) => selectPrinter(event.currentTarget.value)}>
                    {#each printers as printer (printer.id)}
                      <option value={printer.id}>{printer.name}{printer.default ? ' · default' : ''}</option>
                    {/each}
                  </select>
                </label>
                <button type="button" class="btn" onclick={checkAgent}>Refresh</button>
              </div>
              {#if selectedPrinter}
                <p class="hint">{printerSummary(selectedPrinter)}</p>
              {/if}
              <div class="print-agent-controls">
                <label class="print-copies-inline">Copies<input type="number" min="1" max="99" bind:value={copies} /></label>
                <button type="button" class="btn" onclick={() => openPrinterSettings(selectedPrinter)}>Printer settings…</button>
              </div>
              <div class="print-agent-actions">
                <button type="button" class="btn" onclick={printViaAgent} disabled={agentPrintBusy}>Agent print current</button>
                <button type="button" class="btn" onclick={printAllViaAgent} disabled={agentPrintBusy}>{agentPrintBusy ? 'Printing…' : `Agent print all (${records.length})`}</button>
              </div>
            {/if}
          </details>
        </div>
      </div>
    </div>
  {/if}

  {#if agentOpen}
    <div class="modal-backdrop" onclick={() => (agentOpen = false)}>
      <div class="modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <h2>Agent & printer</h2>
          <button type="button" class="icon-btn" onclick={() => (agentOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <p class="hint">{agentMessage}</p>
          {#if !agentOnline}
            <p class="hint">SLD Agent is optional and runs on demand. Start it only while printing; there is no Windows service or auto-start.</p>
            <a class="btn" href={agentDownload.href} target="_blank" rel="noopener noreferrer">{agentDownload.label}</a>
            <p class="hint">Already downloaded? Run <span class="mono">{agentDownload.command}</span>, then refresh.</p>
          {:else if !agentPaired}
            <div class="row">
              <input bind:value={pairCode} placeholder="Pairing code" inputmode="numeric" />
              <button type="button" class="btn primary" onclick={pairAgent}>Connect</button>
            </div>
          {:else}
            <div class="row">
              <button type="button" class="btn" onclick={disconnectAgent}>Disconnect</button>
              <button type="button" class="btn" onclick={rotateAgentToken}>Rotate token</button>
            </div>
            <label class="field">Printer
              <select value={printerId} onchange={(event) => selectPrinter(event.currentTarget.value)}>
                {#each printers as printer (printer.id)}
                  <option value={printer.id}>{printer.name}{printer.default ? ' · default' : ''}</option>
                {/each}
              </select>
            </label>
            {#if selectedPrinter}<p class="hint">{printerSummary(selectedPrinter)}</p>{/if}
            <button type="button" class="btn" onclick={() => openPrinterSettings(selectedPrinter)}>Printer settings…</button>
            <p class="hint">Paper size, media, connection and calibration are stored in the agent printer profile. The agent is on demand: close it when you are done printing.</p>
          {/if}
          <button type="button" class="btn small" onclick={checkAgent}>Refresh</button>
        </div>
      </div>
    </div>
  {/if}

  {#if aboutOpen}
    <div class="modal-backdrop" onclick={() => (aboutOpen = false)}>
      <div class="modal about-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Simple Label Designer — Web Edition</h2>
            <p class="hint" style="margin:3px 0 0">Version {APP_VERSION}</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (aboutOpen = false)}>×</button>
        </div>
        <div class="modal-body about-body">
          <div class="about-row"><span>Product</span><strong>Simple Label Designer</strong></div>
          <div class="about-row"><span>Edition</span><strong>Web Edition</strong></div>
          <div class="about-row"><span>Version</span><strong>{APP_VERSION}</strong></div>
          <div class="about-row"><span>Company</span><strong>CORESYSTEM VN</strong></div>
          <div class="about-row"><span>Website</span><a href="https://coresystem.vn" target="_blank" rel="noopener noreferrer">https://coresystem.vn</a></div>
          <div class="about-row"><span>Support</span><a href="mailto:support@coresystem.vn">support@coresystem.vn</a></div>
          <div class="about-row"><span>Copyright</span><span>Copyright © 2026 CORESYSTEM VN</span></div>
          <p class="hint">The full-featured desktop edition adds advanced importers, automation and desktop workflows.</p>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => { aboutOpen = false; settingsOpen = true }}>Settings…</button>
          <button type="button" class="btn" onclick={() => { aboutOpen = false; storageOpen = true; resetMessage = '' }}>Storage &amp; reset…</button>
          <button type="button" class="btn primary" onclick={() => (aboutOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}

  {#if storageOpen}
    <div class="modal-backdrop" onclick={() => (storageOpen = false)}>
      <div class="modal storage-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Storage &amp; reset</h2>
            <p class="hint" style="margin:3px 0 0">Scoped resets with confirmation. Download a backup first; there is no single reset-all.</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (storageOpen = false)}>×</button>
        </div>
        <div class="modal-body storage-body">
          <div class="storage-row">
            <div>
              <strong>Backup local data</strong>
              <p class="hint">Templates, current rows, page setup and data-source profiles as JSON. Custom font binaries and the offline pack are not included.</p>
            </div>
            <button type="button" class="btn primary" onclick={downloadBackup} disabled={resetBusy}>{resetBusy ? 'Working…' : 'Download backup'}</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Page &amp; print setup</strong>
              <p class="hint">Reset browser-print paper, orientation, DPI and margins to A4 portrait, 300 dpi and zero margins.</p>
            </div>
            <button type="button" class="btn" onclick={resetPageSetup} disabled={resetBusy}>Reset page setup</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Current workspace</strong>
              <p class="hint">Replace the current draft and loaded rows with a blank label. Saved templates stay.</p>
            </div>
            <button type="button" class="btn" onclick={resetWorkspace} disabled={resetBusy}>Reset workspace</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Static data &amp; data sources</strong>
              <p class="hint">Clear imported/static rows and saved SQLite/SQL Server profiles. The label design stays.</p>
            </div>
            <button type="button" class="btn" onclick={resetStaticData} disabled={resetBusy}>Clear data</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Saved templates</strong>
              <p class="hint">Delete all templates saved in IndexedDB. The current draft stays open.</p>
            </div>
            <button type="button" class="btn" onclick={resetSavedTemplates} disabled={resetBusy}>Delete templates</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Custom fonts</strong>
              <p class="hint">Remove uploaded TTF/OTF fonts from this browser. Bundled and system fonts are unaffected.</p>
            </div>
            <button type="button" class="btn" onclick={resetCustomFonts} disabled={resetBusy}>Remove fonts</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Agent pairing</strong>
              <p class="hint">Remove this browser’s pairing token. Printer profiles stored on the agent are not deleted.</p>
            </div>
            <button type="button" class="btn" onclick={resetAgentPairing} disabled={resetBusy}>Unpair agent</button>
          </div>
          <div class="storage-row">
            <div>
              <strong>Offline pack</strong>
              <p class="hint">Remove cached WASM renderer and Latin fonts. Help → Offline can download them again.</p>
            </div>
            <button type="button" class="btn" onclick={resetOfflinePack} disabled={resetBusy}>Remove offline pack</button>
          </div>
          {#if resetMessage}<p class="hint storage-message">{resetMessage}</p>{/if}
        </div>
        <div class="modal-foot">
          <button type="button" class="btn primary" onclick={() => (storageOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}

  {#if printerSettingsOpen}
    <div class="modal-backdrop" onclick={() => (printerSettingsOpen = false)}>
      <div class="modal printer-settings-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Printer settings</h2>
            <p class="hint" style="margin:3px 0 0">Profiles are stored on the local agent. Web renders the label; the agent handles label-printer connection, media and calibration.</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (printerSettingsOpen = false)}>×</button>
        </div>
        <div class="modal-body printer-settings-body">
          <aside class="printer-list">
            <div class="printer-list-head">
              <strong>Printers</strong>
              <button type="button" class="btn small" onclick={newPrinterDraft}>+ New printer</button>
            </div>
            <div class="printer-list-items">
              {#each printers as profile (profile.id)}
                <button type="button" class="printer-list-item" class:active={printerDraft?.id === profile.id && !printerIsNew} onclick={() => editPrinterDraft(profile.id)}>
                  <strong>{profile.name}</strong>
                  <span>{printerSummary(profile)}</span>
                  {#if profile.default}<em>default</em>{/if}
                </button>
              {/each}
              {#if !printers.length}<p class="hint">No printers yet. Create one or refresh the agent.</p>{/if}
            </div>
          </aside>

          <section class="printer-form">
            {#if printerDraft}
              <label class="field">Display name<input bind:value={printerDraft.name} placeholder="Zebra / TSC / USB printer" /></label>
              <div class="grid3">
                <label class="field">Paper width (mm)<input type="number" min="10" step="0.1" bind:value={printerDraft.widthMm} /></label>
                <label class="field">Paper height (mm)<input type="number" min="10" step="0.1" bind:value={printerDraft.heightMm} /></label>
                <label class="field">Resolution
                  <select value={printerDpiCustom || ![203, 300, 600].includes(Number(printerDraft.dpi || 203)) ? 'custom' : String(printerDraft.dpi || 203)} onchange={(event) => {
                    const value = event.currentTarget.value
                    if (value === 'custom') {
                      printerDpiCustom = true
                    } else {
                      printerDpiCustom = false
                      printerDraft && (printerDraft.dpi = Number(value))
                    }
                  }}>
                    <option value="203">203 dpi</option>
                    <option value="300">300 dpi</option>
                    <option value="600">600 dpi</option>
                    <option value="custom">Custom…</option>
                  </select>
                </label>
              </div>
              {#if printerDpiCustom}
                <label class="field">Custom DPI (72–1200)<input type="number" min="72" max="1200" bind:value={printerDraft.dpi} /></label>
              {/if}
              <div class="grid2">
                <label class="field">Language
                  <select value={profileLanguageKey(printerDraft)} onchange={(event) => setPrinterLanguage(event.currentTarget.value)}>
                    <option value="zpl">ZPL native</option>
                    <option value="tspl">TSPL native</option>
                    <option value="zpl-raster">ZPL raster (exact preview)</option>
                    <option value="tspl-raster">TSPL raster (exact preview)</option>
                    <option value="sbpl">SBPL / SATO raster</option>
                    <option value="dpl">DPL / Datamax raster</option>
                    <option value="ipl">IPL / Intermec raster</option>
                  </select>
                </label>
                <label class="field">Connection
                  <select value={printerDraft.protocol || 'tcp'} onchange={(event) => setPrinterProtocol(event.currentTarget.value)}>
                    <option value="tcp">Network printer (TCP 9100)</option>
                    {#if agentPlatform === 'windows'}
                      <option value="spool">Windows printer queue (USB / shared)</option>
                    {:else}
                      <option value="usb">USB / parallel device (Linux)</option>
                      <option value="file">File sink (testing)</option>
                    {/if}
                    {#if agentPlatform === 'windows' && printerDraft.protocol && !['tcp', 'spool'].includes(printerDraft.protocol)}
                      <option value={printerDraft.protocol}>{printerDraft.protocol} (current)</option>
                    {/if}
                  </select>
                </label>
              </div>
              <div class="grid2">
                <label class="field">Darkness (0–30)<input type="number" min="0" max="30" bind:value={printerDraft.darkness} /></label>
                <label class="field">Speed (1–14)<input type="number" min="1" max="14" bind:value={printerDraft.speed} /></label>
              </div>
              <label class="field">{printerDraft.protocol === 'spool' ? 'Printer queue name' : 'Connection / address'}
                <input bind:value={printerDraft.address} placeholder={printerDraft.protocol === 'file' ? 'file:/tmp/sld-jobs' : printerDraft.protocol === 'spool' ? 'e.g. Zebra ZD230' : printerDraft.protocol === 'usb' ? 'usb:/dev/usb/lp0' : '192.168.1.50:9100'} />
              </label>
              <div class="grid3">
                <label class="field">Offset X (mm)<input type="number" step="0.1" bind:value={printerDraft.offsetXMm} /></label>
                <label class="field">Offset Y (mm)<input type="number" step="0.1" bind:value={printerDraft.offsetYMm} /></label>
                <label class="field">Gap / mark (mm)<input type="number" min="0" step="0.1" bind:value={printerDraft.gapMm} /></label>
              </div>
              <label class="field">Media sensor
                <select value={printerDraft.mediaSensor || 'gap'} onchange={(event) => printerDraft && (printerDraft.mediaSensor = event.currentTarget.value)}>
                  <option value="gap">Gap between labels</option>
                  <option value="continuous">Continuous media</option>
                  <option value="mark">Black mark</option>
                </select>
              </label>
              <div class="printer-summary">{printerSummary(printerDraft)}</div>
              {#if printerMessage}<p class="hint printer-ok">{printerMessage}</p>{/if}
              {#if printerError}<div class="error-box">{printerError}</div>{/if}
              <div class="printer-actions">
                <button type="button" class="btn primary" onclick={savePrinterSettings} disabled={printerBusy}>{printerBusy ? 'Saving…' : 'Save'}</button>
                <button type="button" class="btn" onclick={testPrinterSettings} disabled={printerBusy}>Test connection</button>
                <button type="button" class="btn" onclick={resetPrinterDraft} disabled={printerBusy}>Reset defaults</button>
                <button type="button" class="btn" onclick={makeDefaultPrinter} disabled={printerBusy}>Set default</button>
                {#if !printerIsNew && printerDraft.id}
                  <button type="button" class="btn danger" onclick={deletePrinterProfile} disabled={printerBusy}>Delete</button>
                {/if}
              </div>
            {/if}
          </section>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => (printerSettingsOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}

  {#if dataOpen}
    <div class="modal-backdrop" onclick={() => (dataOpen = false)}>
      <div class="modal wide" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <h2>Data</h2>
          <button type="button" class="icon-btn" onclick={() => (dataOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <h3>Static data</h3>
          <div class="row spread">
            <button type="button" class="btn" onclick={() => dataInput?.click()}>Import JSON / CSV / Excel / Access</button>
            <span class="hint">{records.length} record(s)</span>
          </div>
          <p class="hint">JSON, CSV, TSV, Excel and Microsoft Access (.mdb/.accdb) work offline and are stored locally in this browser. No agent required. Multi-table sources (Excel worksheets, Access tables, JSON arrays) can be switched, stacked, or joined by matching keys.</p>
          {#if excelSheets.length}
            <p class="hint">{isAccessSource ? 'Access source' : isJsonSource ? 'JSON source' : 'Excel source'}: <span class="mono">{excelFileName || (isAccessSource ? 'database' : isJsonSource ? 'JSON' : 'workbook')}</span> · {excelSheetChoice === 'join' && excelJoin ? `joined ${excelJoinSummary}` : excelSheetChoice === 'all' ? (isExcelSource ? 'all worksheets' : 'all tables') : (excelSheets[Number(excelSheetChoice)]?.name || (isAccessSource || isJsonSource ? 'table' : 'sheet'))}</p>
          {/if}
          {#if excelSheets.length > 1}
            <label class="field">{isExcelSource ? 'Worksheet' : 'Table'}
              <select value={excelSheetChoice} onchange={(event) => selectExcelSheet(event.currentTarget.value)}>
                {#each excelSheets as sheet, index (sheet.name)}
                  <option value={String(index)}>{sheet.name} ({sheet.rows.length})</option>
                {/each}
                <option value="all">{isExcelSource ? 'All worksheets' : 'All tables'} ({excelTotalRows})</option>
                {#if excelJoin}
                  <option value="join">Joined: {excelJoinSummary} ({excelJoinRowCount})</option>
                {/if}
              </select>
            </label>
            <div class="row static-join-actions">
              <button type="button" class="btn small" onclick={openJoinDialog}>Join tables…</button>
              {#if excelJoin}<button type="button" class="btn small" onclick={clearJoin}>Clear join</button>{/if}
              <span class="hint">Left join keeps every base row and adds columns from related tables.{#if excelSheetChoice === 'all'} Stacked rows are not linked between tables — use Join tables… for related data.{/if}</span>
            </div>
          {/if}
          <div class="data-preview-row">
            <label class="field">Preview record
              <select bind:value={recordIndex}>
                {#each records as record, index (index)}
                  <option value={index}>{recordLabel(record, index)}</option>
                {/each}
              </select>
            </label>
            <button type="button" class="btn" onclick={openColumnFormatDialog}>Column format</button>
          </div>
          {#if records[recordIndex]}
            <div class="data-record-preview" aria-label="Selected record data">
              {#each Object.entries(records[recordIndex]).slice(0, 12) as [key, value]}
                <span title={`${key}: ${recordValueText(value)}`}><strong>{key}</strong>{recordValueText(value) || '—'}</span>
              {/each}
              {#if Object.keys(records[recordIndex]).length > 12}
                <span class="more">+{Object.keys(records[recordIndex]).length - 12} more</span>
              {/if}
            </div>
          {/if}

          <details class="optional-block" open={agentPaired}>
            <summary>Dynamic data — SQLite / SQL Server <span class="optional-tag">Optional</span></summary>
            <fieldset class="agent-fieldset" disabled={!agentPaired}>
              <p class="hint">
                Dynamic queries require the optional local agent. Static imports and Column format above work without it. Use one read-only SELECT/WITH statement per load (comments and multiple statements are rejected; max 1000 rows).
              </p>
              <div class="data-profile-row">
                <label class="field">Saved data source
                  <select value={dataProfileId} onchange={(event) => applyDataProfile(event.currentTarget.value)}>
                    <option value="">New / unsaved</option>
                    {#each dataProfiles as profile (profile.id)}
                      <option value={profile.id}>{profile.name} · {profile.kind === 'sqlserver' ? 'SQL Server' : 'SQLite'}</option>
                    {/each}
                  </select>
                </label>
                {#if dataProfileId}
                  <button type="button" class="btn" onclick={deleteDataProfile}>Delete</button>
                {/if}
              </div>
              <p class="hint">Profiles store connection fields, query and formats in this browser. Passwords are never stored.</p>
              <div class="grid2">
                <label class="field">Source
                  <select bind:value={dataKind}>
                    <option value="sqlite">SQLite</option>
                    <option value="sqlserver">SQL Server</option>
                  </select>
                </label>
                {#if dataKind === 'sqlite'}
                  <label class="field">SQLite path<input bind:value={sqlitePath} placeholder="test/sample.sqlite" /></label>
                {:else}
                  <label class="field">Server<input bind:value={sqlServer} placeholder="host:1433" /></label>
                  <label class="field">Database<input bind:value={sqlDatabase} /></label>
                  <label class="field">User<input bind:value={sqlUser} /></label>
                  <label class="field">Password<input type="password" bind:value={sqlPassword} /></label>
                  <label class="field check"><input type="checkbox" bind:checked={sqlEncrypt} /> Encrypt</label>
                {/if}
              </div>
              <label class="field">Query<textarea bind:value={dataQuery} rows="3"></textarea></label>
              <button type="button" class="btn primary" onclick={loadDynamicData} disabled={dataBusy}>{dataBusy ? 'Loading…' : 'Load via agent'}</button>
              <p class="hint">{dynamicStatus}</p>
            </fieldset>
            {#if !agentPaired}
              <button type="button" class="btn small" onclick={() => { dataOpen = false; openPrintModal() }}>Connect agent…</button>
            {/if}
          </details>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => { dataOpen = false; editorApi?.openDataPanel() }}>Bind fields</button>
          <button type="button" class="btn" onclick={() => (dataOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}

  {#if joinOpen}
    <div class="modal-backdrop" onclick={() => (joinOpen = false)}>
      <div class="modal join-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Join tables</h2>
            <p class="hint" style="margin:3px 0 0">Left join: keep every base row and add columns from related tables by matching keys. Duplicate column names are prefixed with the table name (for example customers.name).</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (joinOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <label class="field">Base table
            <select value={joinDraft.baseTable} onchange={(event) => setJoinBase(event.currentTarget.value)}>
              {#each excelSheets as sheet (sheet.name)}
                <option value={sheet.name}>{sheet.name} ({sheet.rows.length})</option>
              {/each}
            </select>
          </label>
          {#if joinDraft.joins.length}
            <div class="join-rules">
              {#each joinDraft.joins as join, index (`join-${index}-${joinDraft.baseTable}-${join.table}`)}
                <div class="join-rule">
                  <label class="field">Join table
                    <select value={join.table} onchange={(event) => updateJoinRow(index, { table: event.currentTarget.value })}>
                      {#each excelSheets as sheet (sheet.name)}
                        {#if sheet.name !== joinDraft.baseTable && (sheet.name === join.table || !joinDraft.joins.some((other, otherIndex) => otherIndex !== index && other.table === sheet.name))}
                          <option value={sheet.name}>{sheet.name}</option>
                        {/if}
                      {/each}
                    </select>
                  </label>
                  <label class="field">Base column
                    <select value={join.leftColumn} onchange={(event) => updateJoinRow(index, { leftColumn: event.currentTarget.value })}>
                      <option value="">Choose…</option>
                      {#each tableColumnsFor(joinDraft.baseTable) as column}
                        <option value={column}>{column}</option>
                      {/each}
                    </select>
                  </label>
                  <span class="join-equals">=</span>
                  <label class="field">Joined column
                    <select value={join.rightColumn} onchange={(event) => updateJoinRow(index, { rightColumn: event.currentTarget.value })}>
                      <option value="">Choose…</option>
                      {#each tableColumnsFor(join.table) as column}
                        <option value={column}>{column}</option>
                      {/each}
                    </select>
                  </label>
                  <button type="button" class="icon-btn" title="Remove join" onclick={() => removeJoinRow(index)}>×</button>
                </div>
              {/each}
            </div>
          {:else}
            <p class="hint">No joins yet. Add a join to combine columns from another table.</p>
          {/if}
          <div class="row">
            <button type="button" class="btn small" onclick={addJoinRow} disabled={joinDraft.joins.length + 1 >= excelSheets.length}>+ Add join</button>
            {#if excelJoin}<button type="button" class="btn small" onclick={clearJoin}>Clear join</button>{/if}
          </div>
          {#if joinError}<div class="error-box">{joinError}</div>{/if}
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => (joinOpen = false)}>Cancel</button>
          <button type="button" class="btn primary" onclick={applyJoin}>Apply join</button>
        </div>
      </div>
    </div>
  {/if}
  {#if formatOpen}
    <div class="modal-backdrop" onclick={() => (formatOpen = false)}>
      <div class="modal column-format-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Column format</h2>
            <p class="hint" style="margin:3px 0 0">Format static and agent-loaded columns in this browser. Click Apply to update the current records.</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (formatOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <div class="data-format-editor">
            <div class="row spread">
              <span class="section-title">Columns</span>
              <span class="hint">{formatColumns.length} column(s)</span>
            </div>
            {#if formatColumns.length}
              <div class="data-format-list">
                {#each formatColumns as column (column)}
                  {@const spec = formatSpec(column)}
                  <div class="data-format-row">
                    <strong class="mono data-format-name" title={column}>{column}</strong>
                    <label class="mini-field">Type
                      <select value={spec.type || 'string'} onchange={(event) => updateFormat(column, { type: event.currentTarget.value })}>
                        <option value="string">Text</option>
                        <option value="number">Number</option>
                        <option value="date">Date</option>
                        <option value="boolean">Boolean</option>
                      </select>
                    </label>
                    {#if !spec.type || spec.type === 'string'}
                      <label class="mini-field">Case
                        <select value={spec.case || ''} onchange={(event) => updateFormat(column, { case: event.currentTarget.value })}>
                          <option value="">Keep</option>
                          <option value="upper">UPPER</option>
                          <option value="lower">lower</option>
                          <option value="title">Title</option>
                        </select>
                      </label>
                      <label class="mini-check"><input type="checkbox" checked={!!spec.trim} onchange={(event) => updateFormat(column, { trim: event.currentTarget.checked })} /> Trim</label>
                    {:else if spec.type === 'number'}
                      <label class="mini-field">Decimals
                        <input type="number" min="0" max="10" placeholder="auto" value={spec.decimals ?? ''} oninput={(event) => updateFormat(column, { decimals: event.currentTarget.value === '' ? undefined : Number(event.currentTarget.value) })} />
                      </label>
                      <label class="mini-check"><input type="checkbox" checked={!!spec.thousands} onchange={(event) => updateFormat(column, { thousands: event.currentTarget.checked })} /> 1000s</label>
                    {:else if spec.type === 'date'}
                      <label class="mini-field">Input
                        <select value={spec.dateInput || 'date'} onchange={(event) => updateFormat(column, { dateInput: event.currentTarget.value })}>
                          <option value="date">YYYY-MM-DD</option>
                          <option value="iso">ISO / RFC3339</option>
                          <option value="datetime">Datetime</option>
                          <option value="unix">Unix</option>
                        </select>
                      </label>
                      <label class="mini-field">Layout
                        <input value={spec.dateFormat || ''} placeholder="2006-01-02" oninput={(event) => updateFormat(column, { dateFormat: event.currentTarget.value })} />
                      </label>
                    {:else if spec.type === 'boolean'}
                      <label class="mini-field">True label
                        <input value={spec.trueLabel || ''} placeholder="Yes" oninput={(event) => updateFormat(column, { trueLabel: event.currentTarget.value })} />
                      </label>
                      <label class="mini-field">False label
                        <input value={spec.falseLabel || ''} placeholder="No" oninput={(event) => updateFormat(column, { falseLabel: event.currentTarget.value })} />
                      </label>
                    {/if}
                    <label class="mini-field">Prefix
                      <input value={spec.prefix || ''} placeholder="—" oninput={(event) => updateFormat(column, { prefix: event.currentTarget.value })} />
                    </label>
                    <label class="mini-field">Suffix
                      <input value={spec.suffix || ''} placeholder="—" oninput={(event) => updateFormat(column, { suffix: event.currentTarget.value })} />
                    </label>
                  </div>
                {/each}
              </div>
            {:else}
              <p class="hint">Import or load data first to list columns, or edit Advanced JSON.</p>
            {/if}
            <details class="data-format-advanced">
              <summary>Advanced formats JSON</summary>
              <textarea rows="6" value={formatDraftJson} oninput={(event) => updateFormatsText(event.currentTarget.value)}></textarea>
            </details>
            <p class="hint">Formats are stored with the current workspace and applied to static and dynamic rows, Preview, Export and print.</p>
          </div>
          {#if formatError}<div class="error-box">{formatError}</div>{/if}
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={clearFormatDraft} disabled={formatBusy}>Clear formats</button>
          <button type="button" class="btn" onclick={() => (formatOpen = false)} disabled={formatBusy}>Cancel</button>
          <button type="button" class="btn primary" onclick={applyColumnFormats} disabled={formatBusy}>{formatBusy ? 'Applying…' : 'Apply'}</button>
        </div>
      </div>
    </div>
  {/if}
  {#if iconsOpen}
    <div class="modal-backdrop" onclick={() => (iconsOpen = false)}>
      <div class="modal icons-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>SVG Icons</h2>
            <p class="hint" style="margin:3px 0 0">Tabler Icons {iconCatalog?.version || '3.60.0'} · MIT · click an icon to insert into the label</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (iconsOpen = false)}>×</button>
        </div>
        <div class="icons-toolbar">
          <input class="input" type="search" placeholder="Search by name, tag or category…" bind:value={iconSearch} oninput={() => (iconLimit = 120)} aria-label="Search SVG icons" />
          <div class="icons-variant" role="group" aria-label="Icon style">
            <button type="button" class="btn small" class:active={iconVariant === 'outline'} onclick={() => { iconVariant = 'outline'; iconLimit = 120 }}>Outline</button>
            <button type="button" class="btn small" class:active={iconVariant === 'filled'} onclick={() => { iconVariant = 'filled'; iconLimit = 120 }}>Filled</button>
          </div>
        </div>
        <div class="icons-summary">
          {#if iconCatalogLoading}Loading Tabler Icons…{:else if iconCatalog}{iconResults.length} icons · {iconVariant}{:else}Tabler Icons{/if}
        </div>
        <div class="modal-body icons-body">
          {#if iconCatalogError && !iconCatalog}
            <div class="error-box">{iconCatalogError}</div>
          {:else if !iconCatalog}
            <p class="hint">Loading icon catalog…</p>
          {:else if !iconResults.length}
            <p class="hint">No icons match “{iconSearch}”.</p>
          {:else}
            <div class="icons-grid">
              {#each visibleIcons as icon (icon.id)}
                <button type="button" class="icon-card" title={`${icon.id}${icon.category ? ' · ' + icon.category : ''}`} onclick={() => insertIcon(icon)}>
                  <span class="icon-preview">{@html iconSvg(icon, iconVariant, 'currentColor')}</span>
                  <span class="icon-name">{icon.id}</span>
                </button>
              {/each}
            </div>
            {#if iconResults.length > visibleIcons.length}
              <button type="button" class="btn icons-more" onclick={() => (iconLimit += 120)}>Show more ({iconResults.length - visibleIcons.length} remaining)</button>
            {/if}
          {/if}
        </div>
        <div class="modal-foot">
          <span class="hint icons-foot-hint">Tabler Icons {iconCatalog?.version || '3.60.0'} · MIT · bundled for offline use</span>
          <button type="button" class="btn primary" onclick={() => (iconsOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}
  {#if characterOpen}
    <div class="modal-backdrop" onclick={() => (characterOpen = false)}>
      <div class="modal icons-modal character-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Character</h2>
            <p class="hint" style="margin:3px 0 0">OpenMono Nerd {characterCatalog?.version || '1.002'} · {characterCatalog?.characters.length ? `${characterCatalog.characters.length} characters + ${characterCatalog.icons.length} icons` : 'bundled font + Nerd Fonts icons'} · click to insert as text</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (characterOpen = false)}>×</button>
        </div>
        <div class="character-tabs" role="tablist" aria-label="Character set">
          <button type="button" class="btn small" class:active={characterTab === 'characters'} onclick={() => { characterTab = 'characters'; characterLimit = 120 }}>Characters</button>
          <button type="button" class="btn small" class:active={characterTab === 'icons'} onclick={() => { characterTab = 'icons'; characterLimit = 120 }}>Nerd Icons</button>
        </div>
        <div class="icons-toolbar character-toolbar">
          <input class="input" type="search" placeholder={characterTab === 'icons' ? 'Search Nerd icons by name…' : 'Search characters by name, block or U+ code…'} bind:value={characterSearch} oninput={() => (characterLimit = 120)} aria-label="Search characters" />
          {#if characterTab === 'icons'}
            <select class="select" value={characterCategory} onchange={(event) => { characterCategory = event.currentTarget.value; characterLimit = 120 }} aria-label="Icon category">
              <option value="all">All categories</option>
              {#each characterCatalog?.categories || [] as category}
                <option value={category}>{category}</option>
              {/each}
            </select>
          {:else}
            <select class="select" value={characterBlock} onchange={(event) => { characterBlock = event.currentTarget.value; characterLimit = 120 }} aria-label="Unicode block">
              <option value="all">All blocks</option>
              {#each characterBlocks as block}
                <option value={block}>{block}</option>
              {/each}
            </select>
          {/if}
        </div>
        <div class="icons-summary">
          {#if characterLoading}Loading OpenMono Nerd…{:else if characterCatalog}{characterResults.length} {characterTab === 'icons' ? 'icons' : 'characters'} · OpenMono Nerd{:else}OpenMono Nerd{/if}
        </div>
        <div class="modal-body icons-body">
          {#if characterError && !characterCatalog}
            <div class="error-box">{characterError}</div>
          {:else if !characterCatalog}
            <p class="hint">Loading character catalog…</p>
          {:else if !characterResults.length}
            <p class="hint">No characters match “{characterSearch}”.</p>
          {:else}
            <div class="icons-grid character-grid">
              {#each visibleCharacterResults as item (('id' in item ? item.id : `u-${item.code}`))}
                <button type="button" class="icon-card character-card" title={`${'id' in item ? item.id : item.name} · U+${item.code.toUpperCase()}`} onclick={() => insertCharacterItem(item)}>
                  <span class="character-glyph">{item.char}</span>
                  <span class="icon-name">{item.name}</span>
                </button>
              {/each}
            </div>
            {#if characterResults.length > visibleCharacterResults.length}
              <button type="button" class="btn icons-more" onclick={() => (characterLimit += 120)}>Show more ({characterResults.length - visibleCharacterResults.length} remaining)</button>
            {/if}
          {/if}
        </div>
        <div class="modal-foot">
          <span class="hint icons-foot-hint">OpenMono Nerd 1.002 · SIL OFL 1.1 + Nerd Fonts 3.5.1 icons · bundled for offline use</span>
          <button type="button" class="btn primary" onclick={() => (characterOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}
  {#if settingsOpen}
    <div class="modal-backdrop" onclick={() => (settingsOpen = false)}>
      <div class="modal settings-modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Settings</h2>
            <p class="hint" style="margin:3px 0 0">Appearance and advanced features for this browser.</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (settingsOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <h3>Appearance</h3>
          <div class="about-row"><span>Color scheme</span><strong>{themeInfo.label}</strong></div>
          <div class="theme-grid" role="radiogroup" aria-label="Color scheme">
            {#each THEME_PROFILES as profile (profile.id)}
              <button type="button" class="theme-choice" class:active={theme === profile.id} role="radio" aria-checked={theme === profile.id} aria-label={`${profile.label} color scheme`} onclick={() => selectTheme(profile.id)}>
                <span class="theme-swatch" style={`background:${profile.accent}`}></span>
                <span>{profile.label}</span>
              </button>
            {/each}
          </div>
          <h3>Barcode symbologies</h3>
          <p class="hint" style="margin:0">Common formats are enabled by default. Turn on extra 1D/2D formats only when your labels need them; they also appear in the barcode Symbology menu. A template that already uses a hidden format still shows it on the canvas and in its inspector.</p>
          <div class="barcode-settings-actions">
            <button type="button" class="btn small" onclick={useCommonBarcodes}>Common only</button>
            <button type="button" class="btn small" onclick={enableAllBarcodes}>Enable all</button>
            <span class="hint">{enabledBarcodes.length} / {BARCODE_DEFS.length} visible</span>
          </div>
          {#each ['1D', '2D'] as group (group)}
            <div class="barcode-settings-group">
              <strong>{group}</strong>
              <div class="barcode-checks">
                {#each BARCODE_DEFS.filter((def) => def.group === group) as def (def.id)}
                  <label class="barcode-check" title={def.common ? 'Common format' : 'Less common format'}>
                    <input type="checkbox" checked={enabledBarcodes.includes(def.id)} onchange={() => toggleBarcodeSymbology(def.id)} />
                    <span>{def.label}{#if !def.common}<small>less common</small>{/if}</span>
                  </label>
                {/each}
              </div>
            </div>
          {/each}
          <h3>Advanced</h3>
          <label class="settings-toggle">
            <input type="checkbox" checked={multiPageEnabled} onchange={(event) => toggleMultiPage(event.currentTarget.checked)} />
            <span>
              <strong>Multi-page templates</strong>
              <small>Enable several label pages in one template. Experimental/advanced; off by default. Pages share the same data record; page size, DPI and layout overrides are allowed with print warnings.</small>
            </span>
          </label>
          {#if doc.pages.length > 1}
            <p class="hint">Current template has {doc.pages.length} pages. Turning this off keeps existing pages; turn it back on to add or remove pages.</p>
          {/if}
        </div>
        <div class="modal-foot">
          <button type="button" class="btn primary" onclick={() => (settingsOpen = false)}>Close</button>
        </div>
      </div>
    </div>
  {/if}

  {#if pageSettingsOpen}
    <div class="modal-backdrop" onclick={() => (pageSettingsOpen = false)}>
      <div class="modal" onclick={(event) => event.stopPropagation()}>
        <div class="modal-head">
          <div>
            <h2>Page setup</h2>
            <p class="hint" style="margin:3px 0 0">Page {activePageIndex + 1} of {doc.pages.length} · overrides apply to this page only.</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (pageSettingsOpen = false)}>×</button>
        </div>
        <div class="modal-body">
          <label class="field">Page name
            <input class="input" bind:value={pageSettingsDraft.name} maxlength="80" />
          </label>
          <label class="checkbox"><input type="checkbox" bind:checked={pageSettingsDraft.override} /> Override template size, DPI and layout for this page</label>
          {#if pageSettingsDraft.override}
            <div class="grid2">
              <label class="field">Width (mm)<input class="input" type="number" min="10" step="0.1" bind:value={pageSettingsDraft.widthMm} /></label>
              <label class="field">Height (mm)<input class="input" type="number" min="10" step="0.1" bind:value={pageSettingsDraft.heightMm} /></label>
            </div>
            <div class="grid2">
              <label class="field">Orientation
                <select class="select" bind:value={pageSettingsDraft.orientation}>
                  <option value="landscape">Landscape</option>
                  <option value="portrait">Portrait</option>
                </select>
              </label>
              <label class="field">DPI
                <input class="input" type="number" min="72" max="1200" bind:value={pageSettingsDraft.dpi} />
              </label>
            </div>
            <p class="hint">Printing warns when pages differ in size, DPI or layout; browser print requires all selected pages to share the same size.</p>
          {:else}
            <p class="hint">Inherits template defaults: {doc.size.widthMm} × {doc.size.heightMm} mm · {doc.dpi || 203} dpi.</p>
          {/if}
        </div>
        <div class="modal-foot">
          <button type="button" class="btn" onclick={() => (pageSettingsOpen = false)}>Cancel</button>
          <button type="button" class="btn primary" onclick={savePageSettings}>Apply</button>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  :global(html, body, #app) { height: 100%; margin: 0; }
  .app-shell { height: 100%; display: flex; flex-direction: column; background: #eef2f7; font: 13px/1.4 "Noto Sans", ui-sans-serif, system-ui, sans-serif; color: #0f172a; }
  .update-banner { display: flex; align-items: center; gap: 8px; padding: 5px 12px; background: color-mix(in srgb, var(--brand) 8%, #fff); border-bottom: 1px solid color-mix(in srgb, var(--brand) 25%, #fff); color: var(--brand); font-size: 11.5px; font-weight: 600; }
  .update-banner span { flex: 1; }
  .update-banner .btn { padding: 4px 9px; }
  .update-banner .icon-btn { font-size: 16px; color: var(--brand); }
  .tab-banner { display: flex; align-items: center; gap: 8px; padding: 5px 12px; background: #fffbeb; border-bottom: 1px solid #fde68a; color: #92400e; font-size: 11.5px; font-weight: 600; }
  .tab-banner span { flex: 1; }
  .tab-banner .btn { padding: 4px 9px; background: #fff; }
  .readonly-banner { display: flex; align-items: center; gap: 8px; padding: 5px 12px; background: #fef2f2; border-bottom: 1px solid #fecaca; color: #b91c1c; font-size: 11.5px; font-weight: 600; }
  .readonly-banner span { flex: 1; }
  .readonly-banner .btn { padding: 4px 9px; background: #fff; }
  .app-toolbar {
    display: flex; align-items: center; gap: 14px; padding: 7px 12px; background: #fff;
    border-bottom: 1px solid #dbe3ec; min-height: 48px;
  }
  .app-actions { display: flex; align-items: center; gap: 3px; flex-wrap: nowrap; overflow-x: auto; flex: 1; }
  .app-actions::-webkit-scrollbar { height: 0; }
  .app-actions button {
    font: inherit; border: 1px solid transparent; border-radius: 6px; padding: 6px 8px;
    background: transparent; color: #0f172a; cursor: pointer; white-space: nowrap;
    display: inline-flex; align-items: center; gap: 6px; line-height: 1;
  }
  .app-actions button :global(svg) { display: block; }
  .app-actions button:hover { background: #f1f5f9; border-color: #dbe3ec; }
  .app-actions button:disabled { opacity: .35; cursor: default; background: transparent; border-color: transparent; }
  .app-actions button:disabled:hover { background: transparent; border-color: transparent; }
  .app-actions .icon-action { padding: 6px; }
  .app-actions .icon-action.is-off { color: #94a3b8; opacity: .7; }
  .toolbar-divider { width: 1px; height: 22px; background: #dbe3ec; margin: 0 3px; }
  .app-utility { display: flex; align-items: center; gap: 2px; margin-left: auto; padding-left: 8px; }
  .editor-host { flex: 1; min-height: 0; }
  .hidden-input { display: none; }

  .modal-backdrop { position: fixed; inset: 0; background: rgba(15, 23, 42, 0.38); display: grid; place-items: center; z-index: 1000; padding: 20px; }
  .modal { width: min(520px, 100%); max-height: calc(100vh - 40px); overflow: auto; background: #fff; border-radius: 12px; box-shadow: 0 24px 70px rgba(15, 23, 42, 0.25); }
  .modal.wide { width: min(820px, 100%); }
  .modal-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 14px 16px; border-bottom: 1px solid #e2e8f0; }
  .modal-head h2 { margin: 0; font-size: 15px; }
  .modal-body { padding: 16px; display: grid; gap: 12px; }
  .modal-body h3 { margin: 4px 0 0; font-size: 12px; text-transform: uppercase; letter-spacing: .06em; color: #64748b; }
  .modal-foot { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 16px; border-top: 1px solid #e2e8f0; }
  .icon-btn { border: 0; background: transparent; font-size: 20px; line-height: 1; color: #64748b; cursor: pointer; }
  .btn { font: inherit; border: 1px solid #cbd5e1; border-radius: 6px; padding: 7px 11px; background: #fff; color: #0f172a; cursor: pointer; }
  .btn:hover { background: #f8fafc; }
  .btn.primary { background: var(--brand); border-color: var(--brand); color: #fff; }
  .btn.small { padding: 5px 8px; font-size: 11px; }
  .btn:disabled { opacity: .5; cursor: not-allowed; }
  .row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .spread { justify-content: space-between; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .grid3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
  .field { display: grid; gap: 4px; font-size: 11px; color: #475569; font-weight: 600; }
  .field.check { display: flex; align-items: center; gap: 6px; font-weight: 500; }
  .field input, .field select, .field textarea, .row input {
    font: inherit; font-weight: 400; border: 1px solid #cbd5e1; border-radius: 6px; padding: 7px 9px; background: #fff; color: #0f172a; min-width: 0;
  }
  .field textarea { resize: vertical; }
  .hint { margin: 0; color: #64748b; font-size: 11px; line-height: 1.5; }
  .template-manager { display: flex; flex-direction: column; gap: 6px; max-height: 360px; overflow: auto; }
  .template-row { display: flex; align-items: center; gap: 10px; padding: 9px 10px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fff; }
  .template-info { display: flex; flex-direction: column; gap: 2px; min-width: 0; flex: 1; }
  .template-info strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12.5px; }
  .template-info span { color: #64748b; font-size: 11px; }
  .template-actions { display: flex; gap: 4px; flex: 0 0 auto; }
  .template-actions .btn { padding: 4px 8px; font-size: 11px; }
  .data-profile-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 8px; align-items: end; }
  .data-preview-row { display: flex; align-items: end; gap: 8px; }
  .data-preview-row .field { flex: 1; min-width: 0; }
  .column-format-modal { width: min(900px, calc(100vw - 32px)); }
  .data-format-editor { border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; padding: 8px; display: flex; flex-direction: column; gap: 6px; }
  .data-format-list { display: flex; flex-direction: column; gap: 4px; max-height: 280px; overflow: auto; }
  .data-format-row { display: flex; flex-wrap: wrap; align-items: end; gap: 6px; padding: 5px 6px; border: 1px solid #eef2f7; border-radius: 6px; background: #fff; }
  .data-format-name { flex: 0 0 112px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 11px; }
  .mini-field { display: flex; flex-direction: column; gap: 2px; color: #64748b; font-size: 9.5px; font-weight: 700; letter-spacing: .03em; text-transform: uppercase; }
  .mini-field input, .mini-field select { height: 25px; min-width: 68px; padding: 2px 5px; border: 1px solid #cbd5e1; border-radius: 5px; background: #fff; color: #0f172a; font: 11px/1.2 "Noto Sans", ui-sans-serif, sans-serif; }
  .mini-check { display: inline-flex; align-items: center; gap: 3px; padding-bottom: 4px; color: #64748b; font-size: 10px; white-space: nowrap; }
  .data-format-advanced summary { padding: 3px 0; color: #475467; font-size: 11px; cursor: pointer; }
  .data-format-advanced textarea { width: 100%; min-height: 110px; padding: 7px 9px; border: 1px solid #cbd5e1; border-radius: 6px; color: #0f172a; font: 11px/1.45 ui-monospace, monospace; }
  .data-record-preview { display: flex; flex-wrap: wrap; gap: 4px; max-height: 104px; overflow: auto; padding: 8px; border: 1px solid #e2e8f0; border-radius: 8px; background: #f8fafc; }
  .data-record-preview span { max-width: 260px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 2px 8px; border-radius: 999px; background: #fff; border: 1px solid #e2e8f0; color: #475569; font-size: 10.5px; }
  .data-record-preview strong { margin-right: 4px; color: #0f172a; }
  .data-record-preview span.more { background: #eef2f7; border-color: transparent; color: #64748b; }
  .agent-fieldset { border: 1px solid #dbe3ec; border-radius: 8px; padding: 12px; display: grid; gap: 10px; margin: 0; }
  .optional-block { border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; padding: 0 12px 12px; }
  .optional-block > summary { display: flex; align-items: center; gap: 8px; padding: 10px 0; color: #475467; font-size: 12px; font-weight: 650; cursor: pointer; }
  .optional-block[open] > summary { border-bottom: 1px solid #e2e8f0; margin-bottom: 10px; }
  .optional-block .agent-fieldset { border: 0; padding: 0; }
  .optional-tag { padding: 1px 7px; border-radius: 999px; background: #eef2f7; color: #64748b; font-size: 9.5px; font-weight: 700; letter-spacing: .05em; text-transform: uppercase; }
  .printer-settings-modal { width: min(1000px, calc(100vw - 32px)); }
  .print-modal { width: min(580px, calc(100vw - 32px)); }
  .print-modal { width: min(580px, calc(100vw - 32px)); }
  .icons-modal { width: min(920px, calc(100vw - 32px)); height: min(720px, calc(100vh - 36px)); display: flex; flex-direction: column; }
  .icons-toolbar { display: flex; align-items: center; gap: 8px; padding: 10px 16px 0; flex: 0 0 auto; }
  .icons-toolbar .input { flex: 1; height: 30px; padding: 0 9px; border: 1px solid #cbd5e1; border-radius: 6px; font: 12px/1.2 "Noto Sans", ui-sans-serif, sans-serif; color: #0f172a; background: #fff; }
  .icons-toolbar .input:focus { outline: none; border-color: var(--brand); box-shadow: 0 0 0 2px color-mix(in srgb, var(--brand) 16%, transparent); }
  .icons-variant { display: inline-flex; gap: 4px; flex: 0 0 auto; }
  .icons-variant .btn { padding: 4px 10px; font-size: 11px; }
  .icons-variant .btn.active { color: var(--brand); border-color: var(--brand); background: color-mix(in srgb, var(--brand) 8%, #fff); }
  .icons-summary { padding: 6px 16px 0; color: #64748b; font-size: 11px; flex: 0 0 auto; }
  .icons-body { padding: 10px 16px 14px; overflow: auto; align-content: start; }
  .icons-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(86px, 1fr)); gap: 6px; }
  .icon-card { display: flex; flex-direction: column; align-items: center; gap: 5px; min-width: 0; padding: 9px 4px 7px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fff; color: #334155; font: inherit; cursor: pointer; }
  .icon-card:hover { border-color: var(--brand); background: color-mix(in srgb, var(--brand) 6%, #fff); color: var(--brand); }
  .icon-preview { display: flex; align-items: center; justify-content: center; width: 34px; height: 34px; }
  .icon-preview :global(svg) { display: block; width: 28px; height: 28px; }
  .icon-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: #64748b; font-size: 9.5px; }
  .icon-card:hover .icon-name { color: var(--brand); }
  .icons-more { margin: 10px auto 0; display: flex; }
  .icons-foot-hint { margin-right: auto; align-self: center; }
  .character-tabs { display: flex; gap: 6px; padding: 10px 16px 0; flex: 0 0 auto; }
  .character-tabs .btn { padding: 4px 10px; font-size: 11px; }
  .character-tabs .btn.active { color: var(--brand); border-color: var(--brand); background: color-mix(in srgb, var(--brand) 8%, #fff); }
  .character-toolbar { padding-top: 8px; }
  .character-toolbar .select { height: 30px; padding: 0 8px; border: 1px solid #cbd5e1; border-radius: 6px; font-size: 12px; background: #fff; color: #0f172a; max-width: 220px; }
  .character-grid { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); }
  .character-glyph { display: flex; align-items: center; justify-content: center; width: 34px; height: 34px; font-family: "OpenMono Nerd", ui-monospace, monospace; font-size: 26px; line-height: 1; color: #0f172a; font-variant-ligatures: none; }
  .character-card .icon-name { white-space: normal; text-align: center; line-height: 1.2; max-height: 2.4em; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; }
  .settings-modal { width: min(680px, calc(100vw - 32px)); }
  .barcode-settings-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .barcode-settings-actions .hint { margin-left: auto; }
  .barcode-settings-group { display: flex; flex-direction: column; gap: 5px; padding: 8px 10px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; }
  .barcode-settings-group > strong { color: #64748b; font-size: 10.5px; letter-spacing: .04em; }
  .barcode-checks { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px 12px; }
  .barcode-check { display: flex; align-items: flex-start; gap: 6px; font-size: 11px; line-height: 1.35; color: #334155; cursor: pointer; }
  .barcode-check input { margin-top: 1px; accent-color: var(--brand); }
  .barcode-check small { display: block; color: #94a3b8; font-size: 9.5px; }
  .settings-toggle { display: flex; align-items: flex-start; gap: 9px; padding: 10px 11px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; cursor: pointer; }
  .settings-toggle input { margin-top: 2px; accent-color: var(--brand); }
  .settings-toggle span { display: flex; flex-direction: column; gap: 3px; }
  .settings-toggle strong { font-size: 12px; color: #0f172a; }
  .settings-toggle small { font-size: 11px; line-height: 1.45; color: #64748b; }
  .warn-box { padding: 8px 10px; border: 1px solid #fde68a; border-left: 3px solid #d97706; border-radius: 7px; background: #fffbeb; color: #92400e; font-size: 11px; line-height: 1.45; }
  .warn-box ul { margin: 4px 0 0; padding-left: 17px; }
  .about-modal { width: min(560px, calc(100vw - 32px)); }
  .storage-modal { width: min(720px, calc(100vw - 32px)); }
  .storage-body { gap: 0; }
  .storage-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 14px; align-items: center; padding: 11px 0; border-bottom: 1px solid #eef2f7; }
  .storage-row:last-of-type { border-bottom: 0; }
  .storage-row strong { font-size: 12.5px; }
  .storage-row .hint { margin: 3px 0 0; }
  .storage-row .btn { white-space: nowrap; }
  .storage-message { padding: 9px 10px; border: 1px solid #dbe3ec; border-radius: 7px; background: #f8fafc; color: #475467; }
  .about-body { gap: 0; padding-top: 8px; }
  .about-row { display: grid; grid-template-columns: 130px minmax(0, 1fr); gap: 12px; align-items: baseline; padding: 9px 0; border-bottom: 1px solid #eef2f7; }
  .about-row:last-of-type { border-bottom: 0; }
  .about-row > span:first-child { color: #64748b; font-size: 11.5px; }
  .about-row strong { font-size: 12.5px; color: #0f172a; }
  .about-row a { font-size: 12px; overflow-wrap: anywhere; }
  .theme-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin-top: 2px; }
  .theme-choice { display: flex; align-items: center; gap: 8px; padding: 8px 10px; border: 1px solid #dbe3ec; border-radius: 7px; background: #fff; color: #475569; font: inherit; font-size: 11.5px; font-weight: 600; text-align: left; cursor: pointer; }
  .theme-choice:hover { border-color: #94a3b8; background: #f8fafc; }
  .theme-choice.active { border-color: var(--brand); background: color-mix(in srgb, var(--brand) 8%, #fff); color: var(--brand); box-shadow: inset 0 0 0 1px var(--brand); }
  .theme-swatch { width: 18px; height: 18px; flex: 0 0 auto; border-radius: 999px; border: 1px solid rgba(0,0,0,.12); box-shadow: inset 0 0 0 2px rgba(255,255,255,.65); }
  .print-browser-actions, .print-agent-actions { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
  .print-page-setup { border: 1px solid #dbe3ec; border-radius: 7px; padding: 0 10px 10px; background: #fbfcfe; margin-bottom: 4px; }
  .print-page-setup > summary { padding: 8px 0; color: #475467; font-size: 11px; font-weight: 650; cursor: pointer; }
  .print-page-setup[open] > summary { border-bottom: 1px solid #e2e8f0; margin-bottom: 8px; }
  .print-page-setup .grid2, .print-page-setup .grid4 { margin-bottom: 6px; }
  .grid4 { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
  .print-printer-row { display: grid; grid-template-columns: minmax(0, 340px) auto; gap: 8px; align-items: end; }
  .print-printer-row .btn { height: 30px; }
  .print-agent-controls { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 8px; align-items: center; margin: 8px 0 6px; }
  .print-agent-controls .btn { height: 30px; }
  .print-copies-inline { display: inline-flex; align-items: center; gap: 6px; height: 30px; color: #64748b; font-size: 11px; font-weight: 600; }
  .print-copies-inline input { width: 64px; height: 30px; padding: 0 7px; border: 1px solid #cbd5e1; border-radius: 6px; font: inherit; font-weight: 400; }
  .print-agent-actions { margin-top: 4px; }
  .printer-settings-body { grid-template-columns: 250px minmax(0, 1fr); display: grid; align-items: start; gap: 14px; overflow: auto; min-height: 0; }
  .printer-list { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  .printer-list-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .printer-list-head strong { font-size: 11px; letter-spacing: .05em; text-transform: uppercase; color: #64748b; }
  .printer-list-items { display: flex; flex-direction: column; gap: 5px; max-height: 54vh; overflow: auto; }
  .printer-list-item { display: flex; flex-direction: column; gap: 2px; padding: 8px 9px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fff; color: #334155; text-align: left; cursor: pointer; position: relative; }
  .printer-list-item:hover { border-color: #94a3b8; background: #f8fafc; }
  .printer-list-item.active { border-color: var(--brand); background: color-mix(in srgb, var(--brand) 8%, #fff); box-shadow: inset 0 0 0 1px var(--brand); }
  .printer-list-item strong { font-size: 11.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .printer-list-item span { color: #64748b; font-size: 10px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .printer-list-item em { align-self: flex-start; padding: 0 6px; border-radius: 999px; background: #fff7ed; color: #b45309; font-size: 8.5px; font-style: normal; font-weight: 800; letter-spacing: .05em; text-transform: uppercase; }
  .printer-form { display: grid; gap: 8px; min-width: 0; }
  .printer-summary { padding: 6px 9px; border: 1px solid #dbe3ec; border-radius: 6px; background: #f8fafc; color: #475467; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 10.5px; }
  .printer-actions { display: flex; flex-wrap: wrap; gap: 6px; padding-top: 4px; }
  .printer-ok { color: #047857 !important; }
  .agent-fieldset:disabled { opacity: .55; }
  .static-join-actions { align-items: center; gap: 6px; flex-wrap: wrap; margin: -2px 0 8px; }
  .static-join-actions .hint { margin-left: auto; text-align: right; }
  .join-modal { width: min(780px, calc(100vw - 32px)); }
  .join-rules { display: flex; flex-direction: column; gap: 8px; margin: 8px 0; }
  .join-rule { display: grid; grid-template-columns: minmax(130px, 1fr) minmax(130px, 1fr) auto minmax(130px, 1fr) auto; gap: 8px; align-items: end; padding: 8px; border: 1px solid #dbe3ec; border-radius: 8px; background: #fbfcfe; }
  .join-equals { padding-bottom: 8px; color: #64748b; font-weight: 700; }
  .join-modal .field { margin: 0; }
</style>
