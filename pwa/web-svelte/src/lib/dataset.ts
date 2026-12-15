import type { ConnectorPreview } from './types'

// First three records from examples/fixed-asset-tag-4x6/fixed-assets.csv.
const sampleRows: Record<string, unknown>[] = [
  {
    asset_tag: "FA-2026-0001",
    asset_name: "CNC Milling Machine",
    machine_type: "Machining",
    manufacturer: "DMG MORI",
    model: "DMU 50",
    serial: "SN-20260001-00",
    location: "A1-01",
    department: "Machining",
    status: "In Service",
    purchase_date: "2022-01-12",
    warranty_until: "2027-01-12",
    maintenance_due: "2026-12-15",
    operator: "Nguyễn Văn An",
    capacity: "800 x 500 x 500 mm",
  },
  {
    asset_tag: "FA-2026-0002",
    asset_name: "CNC Turning Center",
    machine_type: "Machining",
    manufacturer: "Mazak",
    model: "QT-250",
    serial: "SN-20260002-01",
    location: "A2-03",
    department: "Machining",
    status: "Maintenance Due",
    purchase_date: "2022-02-16",
    warranty_until: "2027-02-16",
    maintenance_due: "2026-12-18",
    operator: "Trần Thị Bình",
    capacity: "Ø 320 x 700 mm",
  },
  {
    asset_tag: "FA-2026-0003",
    asset_name: "Injection Molding Machine",
    machine_type: "Molding",
    manufacturer: "Engel",
    model: "DUO 350",
    serial: "SN-20260003-02",
    location: "B1-02",
    department: "Production",
    status: "Standby",
    purchase_date: "2022-03-23",
    warranty_until: "2027-03-23",
    maintenance_due: "2026-12-21",
    operator: "Lê Minh Cường",
    capacity: "350 t",
  },
]

let rows: Record<string, unknown>[] = sampleRows
let columns: ConnectorPreview['columns'] = [
  { name: 'asset_tag', type: 'text', nullable: false },
  { name: 'asset_name', type: 'text', nullable: false },
  { name: 'machine_type', type: 'text', nullable: false },
  { name: 'manufacturer', type: 'text', nullable: false },
  { name: 'model', type: 'text', nullable: false },
  { name: 'serial', type: 'text', nullable: false },
  { name: 'location', type: 'text', nullable: false },
  { name: 'department', type: 'text', nullable: false },
  { name: 'status', type: 'text', nullable: false },
  { name: 'purchase_date', type: 'text', nullable: false },
  { name: 'warranty_until', type: 'text', nullable: false },
  { name: 'maintenance_due', type: 'text', nullable: false },
  { name: 'operator', type: 'text', nullable: false },
  { name: 'capacity', type: 'text', nullable: false }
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
