// SPDX-License-Identifier: GPL-3.0-or-later

export interface CustomFontRecord {
  id: string
  family: string
  fileName: string
  data: ArrayBuffer
  createdAt: number
}

const DB_NAME = 'sld-pwa-fonts'
const STORE_NAME = 'fonts'
const DB_VERSION = 1
const MAX_FONT_BYTES = 40 * 1024 * 1024

let dbPromise: Promise<IDBDatabase> | null = null

function openFontDB(): Promise<IDBDatabase> {
  if (dbPromise) return dbPromise
  dbPromise = new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, DB_VERSION)
    request.onupgradeneeded = () => {
      const db = request.result
      if (!db.objectStoreNames.contains(STORE_NAME)) db.createObjectStore(STORE_NAME, { keyPath: 'id' })
    }
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  }).catch((error: unknown) => {
    dbPromise = null
    throw error
  })
  return dbPromise
}

function requestResult<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
}

export async function listCustomFonts(): Promise<CustomFontRecord[]> {
  const db = await openFontDB()
  const records = await requestResult(
    db.transaction(STORE_NAME, 'readonly').objectStore(STORE_NAME).getAll() as IDBRequest<CustomFontRecord[]>,
  )
  return records.sort((a, b) => a.createdAt - b.createdAt)
}

function familyFromFileName(fileName: string): string {
  return (
    fileName
      .replace(/\.(ttf|otf)$/i, '')
      .replace(/[_-]+/g, ' ')
      .replace(/\s+/g, ' ')
      .trim() || 'Custom font'
  )
}

function fourCC(view: DataView, offset: number): string {
  if (offset + 4 > view.byteLength) return ''
  return String.fromCharCode(
    view.getUint8(offset),
    view.getUint8(offset + 1),
    view.getUint8(offset + 2),
    view.getUint8(offset + 3),
  )
}

function decodeUtf16BE(view: DataView, offset: number, length: number): string {
  let text = ''
  const end = offset + length
  for (let index = offset; index + 1 < end; index += 2) text += String.fromCharCode(view.getUint16(index))
  return text
}

function decodeMacRoman(view: DataView, offset: number, length: number): string {
  let text = ''
  const end = offset + length
  for (let index = offset; index < end; index += 1) text += String.fromCharCode(view.getUint8(index))
  return text
}

function fontFamilyFromBuffer(buffer: ArrayBuffer): string | null {
  const view = new DataView(buffer)
  let sfntOffset = 0
  if (view.byteLength < 12) return null
  if (fourCC(view, 0) === 'ttcf') {
    if (view.byteLength < 16) return null
    sfntOffset = view.getUint32(12)
  }
  if (sfntOffset + 12 > view.byteLength) return null
  const signature = view.getUint32(sfntOffset)
  const sfntTag = fourCC(view, sfntOffset)
  if (signature !== 0x00010000 && sfntTag !== 'OTTO' && sfntTag !== 'true') return null
  const tableCount = view.getUint16(sfntOffset + 4)
  let nameOffset = -1
  let nameLength = 0
  for (let index = 0; index < tableCount; index += 1) {
    const record = sfntOffset + 12 + index * 16
    if (record + 16 > view.byteLength) break
    if (fourCC(view, record) === 'name') {
      nameOffset = view.getUint32(record + 8)
      nameLength = view.getUint32(record + 12)
      break
    }
  }
  if (nameOffset < 0 || nameOffset + 6 > view.byteLength) return null
  const nameEnd = Math.min(view.byteLength, nameOffset + nameLength)
  const count = view.getUint16(nameOffset + 2)
  const storage = nameOffset + view.getUint16(nameOffset + 4)
  let best = ''
  let bestScore = -1
  for (let index = 0; index < count; index += 1) {
    const record = nameOffset + 6 + index * 12
    if (record + 12 > nameEnd) break
    const platform = view.getUint16(record)
    const encoding = view.getUint16(record + 2)
    const language = view.getUint16(record + 4)
    const nameID = view.getUint16(record + 6)
    const length = view.getUint16(record + 8)
    const offset = view.getUint16(record + 10)
    if (nameID !== 1 && nameID !== 16) continue
    if (length === 0 || storage + offset < nameOffset || storage + offset + length > nameEnd) continue
    let score = nameID === 16 ? 4 : 3
    if (platform === 3 && encoding === 1) score += 3
    else if (platform === 3) score += 2
    else if (platform === 0) score += 2
    else if (platform === 1) score += 1
    if (language === 0x0409) score += 2
    if (score <= bestScore) continue
    const text = platform === 3 || platform === 0
      ? decodeUtf16BE(view, storage + offset, length)
      : decodeMacRoman(view, storage + offset, length)
    const cleaned = text.replace(/[\u0000-\u001f]/g, '').trim()
    if (cleaned) {
      best = cleaned
      bestScore = score
    }
  }
  return best || null
}

export async function saveCustomFont(file: File): Promise<CustomFontRecord> {
  if (!/\.(ttf|otf)$/i.test(file.name)) throw new Error('Use a TTF or OTF font file.')
  if (file.size > MAX_FONT_BYTES) throw new Error('Font file is larger than 40 MB.')
  const data = await file.arrayBuffer()
  const family = fontFamilyFromBuffer(data) || familyFromFileName(file.name)
  const existing = (await listCustomFonts()).find((font) => font.family.toLowerCase() === family.toLowerCase())
  const record: CustomFontRecord = {
    id: existing?.id || `font_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`,
    family,
    fileName: file.name,
    data,
    createdAt: existing?.createdAt || Date.now(),
  }
  const db = await openFontDB()
  await requestResult(db.transaction(STORE_NAME, 'readwrite').objectStore(STORE_NAME).put(record))
  return record
}

export async function deleteCustomFont(id: string): Promise<void> {
  const db = await openFontDB()
  await requestResult(db.transaction(STORE_NAME, 'readwrite').objectStore(STORE_NAME).delete(id))
}

export async function clearCustomFonts(): Promise<void> {
  const db = await openFontDB()
  await requestResult(db.transaction(STORE_NAME, 'readwrite').objectStore(STORE_NAME).clear())
}
