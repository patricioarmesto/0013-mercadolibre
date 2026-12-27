import { useState } from 'react'
import { call, card, get, secondary, type Hit, type Listing } from '../api'

const demoListing = async (title: string, stock: number) => {
  const { status, data } = await call<Listing>('/listings', {
    seller: 'demo', title, description: 'Publicación de prueba', category: 'tecnologia', price_cents: 100000, stock,
  })
  if (status !== 201) throw new Error('no se pudo crear la publicación de prueba')
  return data
}

const buy = (l: Listing, buyer: string, quantity: number) =>
  call('/orders', { listing_id: l.id, buyer, quantity }).then((r) => r.status)

async function partial() {
  const suggest = await get<string[]>('/search/suggest?q=tec')
  const hits = await get<Hit[]>('/search?q=tec')
  const middle = await get<Hit[]>('/search?q=clado')
  return `Sugerencias para "tec": ${suggest.join(', ') || 'ninguna'}\nResultados de búsqueda para "tec": ${hits.length}\nResultados de búsqueda para "clado": ${middle.length}`
}

async function lag() {
  const token = `demo${Date.now()}`
  const started = performance.now()
  await demoListing(`Producto ${token}`, 1)
  const saved = Math.round(performance.now() - started)
  for (let i = 1; i <= 100; i++) {
    if ((await get<Hit[]>(`/search?q=${token}`)).length > 0) {
      return `Guardada en Postgres a los ${saved} ms\nVisible en la búsqueda a los ${Math.round(performance.now() - started)} ms (consulta ${i})`
    }
    await new Promise((done) => setTimeout(done, 50))
  }
  return 'No apareció; mirá los logs del indexer.'
}

async function oversell() {
  const l = await demoListing(`Demo stock ${Date.now()}`, 2)
  return `Stock 2, pido 3 unidades: HTTP ${await buy(l, 'ana', 3)}`
}

async function lastOne() {
  const l = await demoListing(`Demo último ${Date.now()}`, 1)
  // Las dos compras salen a la vez, sin esperar una por la otra.
  const [a, b] = await Promise.all([buy(l, 'ana', 1), buy(l, 'juan', 1)])
  return `ana: HTTP ${a}\njuan: HTTP ${b}`
}

const experiments = [
  { title: 'Buscar con texto parcial', run: partial,
    why: 'Elasticsearch compara palabras (ya pasadas por el analyzer spanish). match_phrase_prefix además completa la última palabra del título, pero no encuentra el medio de una palabra: para eso harían falta n-gramas.' },
  { title: 'Publicar y medir cuánto tarda en aparecer', run: lag,
    why: 'Consistencia eventual: Postgres, después Kafka, indexer y refresh de Elasticsearch (hasta ~1 s).' },
  { title: 'Comprar más que el stock', run: oversell,
    why: 'El UPDATE no encuentra ninguna fila con stock suficiente: 409 y no se crea la orden.' },
  { title: 'Comprar el último producto dos veces', run: lastOne,
    why: 'Un 201 y un 409, siempre. Cuál de los dos gana depende de quién llega primero a la fila.' },
]

export default function Break() {
  const [results, setResults] = useState<Record<string, string>>({})
  const [running, setRunning] = useState('')

  async function start(title: string, run: () => Promise<string>) {
    setRunning(title)
    const text = await run().catch((e: Error) => `Falló: ${e.message}`)
    setResults((r) => ({ ...r, [title]: text }))
    setRunning('')
  }

  return (
    <ol className="space-y-4">
      {experiments.map((e) => (
        <li key={e.title} className={`${card} space-y-2`}>
          <h2 className="font-semibold">{e.title}</h2>
          <p className="text-sm text-slate-600">{e.why}</p>
          <button className={secondary} disabled={running !== ''} onClick={() => start(e.title, e.run)}>
            {running === e.title ? 'Probando…' : 'Probar'}
          </button>
          <pre role="status" className="whitespace-pre-wrap text-sm">{results[e.title]}</pre>
        </li>
      ))}
    </ol>
  )
}
