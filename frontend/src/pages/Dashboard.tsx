import { useCallback, useEffect, useState } from 'react'
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { call, card, errorText, get, money, secondary, type Order } from '../api'

type ByDay = { day: string; count: number }
type ByCategory = { category: string; total_cents: number }

export default function Dashboard() {
  const [orders, setOrders] = useState<Order[]>([])
  const [byDay, setByDay] = useState<ByDay[]>([])
  const [byCategory, setByCategory] = useState<ByCategory[]>([])
  const [error, setError] = useState('')

  // Cada fuente se actualiza por separado: si ClickHouse se cae, las órdenes
  // (que salen de Postgres) se siguen viendo.
  const load = useCallback(() => {
    const failed = () => setError('Hay datos que no se pudieron actualizar; reintentando.')
    get<Order[]>('/orders').then((o) => { setOrders(o); setError('') }).catch(failed)
    get<ByDay[]>('/api/stats?by-day').then(setByDay).catch(failed)
    get<ByCategory[]>('/api/stats?by-category').then(setByCategory).catch(failed)
  }, [])
  useEffect(() => {
    load()
    const timer = setInterval(load, 2000)
    return () => clearInterval(timer)
  }, [load])

  async function cancel(id: string) {
    try {
      const { status, data } = await call(`/orders/${id}/cancel`, {})
      if (status !== 200) setError(errorText(data))
      load()
    } catch {
      setError('No se pudo cancelar.')
    }
  }

  return (
    <>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      <section className="grid gap-4 md:grid-cols-2">
        <div className={card}>
          <h2 className="mb-2 font-semibold">Ventas por día (UTC)</h2>
          <ResponsiveContainer width="100%" height={200}>
            <BarChart data={byDay}>
              <CartesianGrid strokeDasharray="3 3" vertical={false} />
              <XAxis dataKey="day" fontSize={12} />
              <YAxis allowDecimals={false} fontSize={12} />
              <Tooltip />
              <Bar dataKey="count" name="ventas" fill="#0f172a" isAnimationActive={false} />
            </BarChart>
          </ResponsiveContainer>
        </div>
        <div className={card}>
          <h2 className="mb-2 font-semibold">Vendido por categoría</h2>
          <dl className="space-y-1 text-sm">
            {byCategory.map((c) => (
              <div key={c.category} className="flex justify-between">
                <dt>{c.category}</dt>
                <dd className="tabular-nums">{money(c.total_cents)}</dd>
              </div>
            ))}
          </dl>
          {byCategory.length === 0 && <p className="text-sm text-slate-500">Todavía no hay ventas.</p>}
        </div>
      </section>
      <section className="overflow-x-auto rounded-lg border border-slate-200 bg-white">
        <table className="w-full text-left text-sm">
          <caption className="p-4 text-left font-semibold">Órdenes (últimas 50, desde Postgres)</caption>
          <thead className="border-y border-slate-200 text-slate-600">
            <tr>
              {['Producto', 'Comprador', 'Cantidad', 'Total', 'Estado', 'Acción'].map((h) => (
                <th key={h} className="px-4 py-2 font-medium">{h}</th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {orders.map((o) => (
              <tr key={o.id}>
                <td className="px-4 py-2">{o.title}</td>
                <td className="px-4 py-2">{o.buyer}</td>
                <td className="px-4 py-2 tabular-nums">{o.quantity}</td>
                <td className="whitespace-nowrap px-4 py-2 tabular-nums">{money(o.total_cents)}</td>
                <td className={`px-4 py-2 ${o.status === 'confirmed' ? 'text-emerald-700' : 'text-slate-500'}`}>{o.status}</td>
                <td className="px-4 py-2">
                  <button className={secondary} disabled={o.status !== 'confirmed'} onClick={() => cancel(o.id)}>Cancelar</button>
                </td>
              </tr>
            ))}
            {orders.length === 0 && (
              <tr><td colSpan={6} className="px-4 py-6 text-center text-slate-500">Todavía no hay órdenes.</td></tr>
            )}
          </tbody>
        </table>
      </section>
    </>
  )
}
