export type ThemeId = 'teal' | 'ocean' | 'graphite'

export interface ThemeProfile {
  id: ThemeId
  label: string
  accent: string
  hover: string
}

export const THEME_PROFILES: ThemeProfile[] = [
  { id: 'teal', label: 'Teal', accent: '#0f766e', hover: '#0d5f59' },
  { id: 'ocean', label: 'Ocean', accent: '#2563eb', hover: '#1d4ed8' },
  { id: 'graphite', label: 'Graphite', accent: '#334155', hover: '#1e293b' },
]

export const DEFAULT_THEME: ThemeId = 'teal'
export const THEME_STORAGE_KEY = 'sld.themeProfile'

function rgbParts(hex: string): [number, number, number] {
  const value = hex.replace('#', '')
  const full = value.length === 3 ? value.split('').map((part) => part + part).join('') : value
  const number = Number.parseInt(full, 16)
  if (!Number.isFinite(number)) return [15, 118, 110]
  return [(number >> 16) & 255, (number >> 8) & 255, number & 255]
}

export function rgba(hex: string, alpha: number): string {
  const [red, green, blue] = rgbParts(hex)
  return `rgba(${red}, ${green}, ${blue}, ${alpha})`
}

export function isThemeId(value: unknown): value is ThemeId {
  return value === 'teal' || value === 'ocean' || value === 'graphite'
}

export function themeProfile(id: string): ThemeProfile {
  return THEME_PROFILES.find((profile) => profile.id === id) ?? THEME_PROFILES[0]
}

export function loadThemeProfile(): ThemeId {
  try {
    const raw = typeof localStorage !== 'undefined' ? localStorage.getItem(THEME_STORAGE_KEY) : null
    if (isThemeId(raw)) return raw
  } catch {
    // Storage may be unavailable in private mode.
  }
  return DEFAULT_THEME
}

export function applyThemeProfile(id: string): ThemeProfile {
  const profile = themeProfile(id)
  if (typeof document === 'undefined') return profile
  const root = document.documentElement
  const [red, green, blue] = rgbParts(profile.accent)
  root.dataset.theme = profile.id
  root.style.setProperty('--brand', profile.accent)
  root.style.setProperty('--brand-hover', profile.hover)
  root.style.setProperty('--brand-rgb', `${red}, ${green}, ${blue}`)
  root.style.setProperty('--brand-soft', rgba(profile.accent, 0.1))
  root.style.setProperty('--brand-soft-strong', rgba(profile.accent, 0.16))
  const meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
  if (meta) meta.content = profile.accent
  return profile
}

export function brandColor(): string {
  if (typeof document === 'undefined') return THEME_PROFILES[0].accent
  const value = getComputedStyle(document.documentElement).getPropertyValue('--brand').trim()
  return value || THEME_PROFILES[0].accent
}

export function brandRgba(alpha: number): string {
  if (typeof document === 'undefined') return rgba(THEME_PROFILES[0].accent, alpha)
  const value = getComputedStyle(document.documentElement).getPropertyValue('--brand-rgb').trim()
  if (value) return `rgba(${value}, ${alpha})`
  return rgba(brandColor(), alpha)
}
