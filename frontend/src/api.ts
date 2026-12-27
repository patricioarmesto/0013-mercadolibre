export type Listing = {
  id: string
  seller: string
  title: string
  description: string
  category: string
  price_cents: number
  stock: number
}
export type Hit = Listing & { score: number }
export type Order = {
  id: string
  title: string
  buyer: string
  quantity: number
  total_cents: number
  status: 'confirmed' | 'cancelled'
  created_at: string
}

export const categories = ['tecnologia', 'hogar', 'deportes']

export const money = (cents: number) =>
  (cents / 100).toLocaleString('es-AR', { style: 'currency', currency: 'ARS' })

export async function call<T>(path: string, body?: unknown): Promise<{ status: number; data: T; cache: string | null }> {
  const res = await fetch(path, body === undefined ? {} : { method: 'POST', body: JSON.stringify(body) })
  const data = await res.json().catch(() => null)
  return { status: res.status, data, cache: res.headers.get('X-Cache') }
}

export async function get<T>(path: string): Promise<T> {
  const { status, data } = await call<T>(path)
  if (status >= 300) throw new Error(`${path}: ${status}`)
  return data
}

export const errorText = (data: unknown) => (data as { error?: string } | null)?.error ?? 'error inesperado'

export const input = 'w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm'
export const primary = 'rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-700 disabled:opacity-50'
export const secondary = 'rounded-md border border-slate-300 bg-white px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-50'
export const card = 'rounded-lg border border-slate-200 bg-white p-4'
