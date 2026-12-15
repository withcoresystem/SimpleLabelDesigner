import type { ConnectorPreview } from './types'

const sampleRows: Record<string, unknown>[] = [
  { customer: 'C-ALPHA', order_no: 'ORD-SO-1001', qty: '12 pcs' },
  { customer: 'C-BETA', order_no: 'ORD-SO-1002', qty: '4 pcs' },
  { customer: 'C-GAMMA', order_no: 'ORD-SO-1003', qty: '8 pcs' },
]

let rows: Record<string, unknown>[] = sampleRows
let columns: ConnectorPreview['columns'] = [
  { name: 'customer', type: 'text', nullable: false },
  { name: 'order_no', type: 'text', nullable: false },
  { name: 'qty', type: 'text', nullable: false },
]

export function getRows(): Record<string, unknown>[] {
  return rows
}

export function getRecord(index: number): Record<string, unknown> {
  return rows[index] || {}
}

export function setRows(next: Record<string, unknown>[]) {
  rows = next
  const keys = new Set<string>()
  for (const row of next) {
    for (const key of Object.keys(row)) keys.add(key)
  }
  columns = [...keys].map((name) => ({ name, type: 'text', nullable: false }))
}

export function getPreview(): ConnectorPreview {
  return {
    columns,
    rows,
    rowCount: rows.length,
    truncated: false,
    fingerprint: 'local-dataset',
    elapsedMs: 0,
  }
}
