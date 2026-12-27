import { useCallback, useEffect, useState } from 'react'
import { call, card, errorText, input, money, primary, type Listing, type Order } from '../api'

export default function Detail({ id }: { id: string }) {
  const [listing, setListing] = useState<Listing | null>(null)
  const [cache, setCache] = useState<string | null>(null)
  const [quantity, setQuantity] = useState(1)
  const [buyer, setBuyer] = useState('ana')
  const [buying, setBuying] = useState(false)
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)

  const load = useCallback(async () => {
    try {
      const res = await call<Listing>(`/listings/${id}`)
      if (res.status !== 200) return setMessage({ ok: false, text: errorText(res.data) })
      setListing(res.data)
      setCache(res.cache)
    } catch {
      setMessage({ ok: false, text: 'No se pudo cargar la publicación.' })
    }
  }, [id])
  useEffect(() => { load() }, [load])

  async function buy() {
    setBuying(true)
    try {
      const { status, data } = await call<Order>('/orders', { listing_id: id, buyer, quantity })
      setMessage(status === 201
        ? { ok: true, text: `Compra confirmada por ${money(data.total_cents)}.` }
        : { ok: false, text: `${status}: ${errorText(data)}` })
      await load()
    } catch {
      setMessage({ ok: false, text: 'No se pudo comprar; revisá el dashboard antes de reintentar.' })
    } finally {
      setBuying(false)
    }
  }

  if (!listing) return <p role="status" className="text-sm">{message?.text ?? 'Cargando…'}</p>
  return (
    <article className={`${card} space-y-3`}>
      <h2 className="text-xl font-semibold">{listing.title}</h2>
      <p className="text-2xl">{money(listing.price_cents)}</p>
      <p className="text-sm text-slate-600">{listing.category} · vende {listing.seller}</p>
      <p className="whitespace-pre-line">{listing.description}</p>
      <p className="text-sm">
        Stock: <b>{listing.stock}</b>
        <span className="ml-2 font-mono text-xs text-slate-500">
          (X-Cache: {cache} · {cache === 'HIT' ? 'desde Redis' : 'desde Postgres'})
        </span>
      </p>
      <div className="flex flex-wrap items-end gap-2">
        <label className="text-sm">Comprador<input className={input} value={buyer} onChange={(e) => setBuyer(e.target.value)} /></label>
        {/* Sin max: dejamos pedir más que el stock para ver el 409. */}
        <label className="text-sm">
          Cantidad
          <input className={input} type="number" min="1" value={quantity} onChange={(e) => setQuantity(Number(e.target.value))} />
        </label>
        <button className={primary} disabled={buying} onClick={buy}>Comprar</button>
        <button className="text-sm underline" onClick={load}>Volver a consultar</button>
      </div>
      <p role="status" className={`min-h-5 text-sm ${message?.ok ? 'text-emerald-700' : 'text-rose-700'}`}>{message?.text}</p>
    </article>
  )
}
