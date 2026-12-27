import { useState, type FormEvent } from 'react'
import { call, card, categories, errorText, input, primary, type Listing } from '../api'

export default function Publish() {
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const f = Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>
    setSending(true)
    try {
      const { status, data } = await call<Listing>('/listings', {
        seller: f.seller,
        title: f.title,
        description: f.description,
        category: f.category,
        // La plata viaja en centavos enteros: con decimales flotantes se pierden centavos.
        price_cents: Math.round(Number(f.price) * 100),
        stock: Number(f.stock),
      })
      if (status === 201) location.hash = `#/p/${data.id}`
      else setError(errorText(data))
    } catch {
      setError('No se pudo publicar.')
    } finally {
      setSending(false)
    }
  }

  const field = 'block space-y-1 text-sm font-medium'
  return (
    <form onSubmit={submit} className={`${card} max-w-lg space-y-3`}>
      <h2 className="font-semibold">Publicar un producto</h2>
      <label className={field}>Vendedor<input className={input} name="seller" defaultValue="patricio" required /></label>
      <label className={field}>Título<input className={input} name="title" required /></label>
      <label className={field}>Descripción<textarea className={input} name="description" rows={3} /></label>
      <label className={field}>
        Categoría
        <select className={input} name="category">{categories.map((c) => <option key={c}>{c}</option>)}</select>
      </label>
      <label className={field}>Precio ($)<input className={input} name="price" type="number" min="0.01" step="0.01" required /></label>
      <label className={field}>Stock<input className={input} name="stock" type="number" min="0" step="1" required /></label>
      <button className={primary} disabled={sending}>Publicar</button>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
    </form>
  )
}
