import { useEffect, useState } from 'react'
import { card, categories, get, input, money, type Hit } from '../api'

export default function Home() {
  const [q, setQ] = useState('')
  const [category, setCategory] = useState('')
  const [maxPrice, setMaxPrice] = useState('')
  const [sort, setSort] = useState('relevance')
  const [didactic, setDidactic] = useState(false)
  const [suggestions, setSuggestions] = useState<string[]>([])
  const [hits, setHits] = useState<Hit[] | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    // `stale` descarta respuestas viejas que llegan después de una más nueva.
    let stale = false
    const params = new URLSearchParams({ q, category, sort })
    if (Number(maxPrice) > 0) params.set('max_price_cents', String(Math.round(Number(maxPrice) * 100)))
    const timer = setTimeout(() => {
      get<Hit[]>(`/search?${params}`)
        .then((h) => { if (!stale) { setHits(h); setError('') } })
        .catch(() => { if (!stale) setError('El buscador no está disponible.') })
      get<string[]>(`/search/suggest?${new URLSearchParams({ q })}`)
        .then((s) => { if (!stale) setSuggestions(s) })
        .catch(() => {})
    }, 150)
    return () => { stale = true; clearTimeout(timer) }
  }, [q, category, maxPrice, sort])

  return (
    <>
      <div className="grid gap-2 sm:grid-cols-[2fr_1fr_1fr_1fr]">
        <input className={input} type="search" list="suggestions" aria-label="Buscar" placeholder="Buscar productos…"
          value={q} onChange={(e) => setQ(e.target.value)} />
        <datalist id="suggestions">
          {suggestions.map((s) => <option key={s} value={s} />)}
        </datalist>
        <select className={input} aria-label="Categoría" value={category} onChange={(e) => setCategory(e.target.value)}>
          <option value="">Todas las categorías</option>
          {categories.map((c) => <option key={c}>{c}</option>)}
        </select>
        <input className={input} type="number" min="0" aria-label="Precio máximo en pesos" placeholder="Precio máximo ($)"
          value={maxPrice} onChange={(e) => setMaxPrice(e.target.value)} />
        <select className={input} aria-label="Orden" value={sort} onChange={(e) => setSort(e.target.value)}>
          <option value="relevance">Relevancia</option>
          <option value="price_asc">Precio menor</option>
          <option value="price_desc">Precio mayor</option>
        </select>
      </div>
      <label className="flex items-center gap-2 text-sm text-slate-600">
        <input type="checkbox" checked={didactic} onChange={(e) => setDidactic(e.target.checked)} />
        Modo didáctico: mostrar el score de relevancia
      </label>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      {hits?.length === 0 && <p className="text-sm text-slate-500">No hay publicaciones con esos filtros.</p>}
      <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {hits?.map((h) => (
          <li key={h.id}>
            <a href={`#/p/${h.id}`} className={`${card} block h-full hover:border-slate-400`}>
              <h2 className="font-semibold">{h.title}</h2>
              <p className="mt-1 text-lg">{money(h.price_cents)}</p>
              {/* Este stock viene del índice y puede estar atrasado: es informativo. */}
              <p className="text-sm text-slate-600">{h.stock > 0 ? `Stock: ${h.stock}` : 'Sin stock'} · {h.seller}</p>
              {didactic && <p className="mt-1 font-mono text-xs text-slate-500">score {h.score.toFixed(3)}</p>}
            </a>
          </li>
        ))}
      </ul>
    </>
  )
}
