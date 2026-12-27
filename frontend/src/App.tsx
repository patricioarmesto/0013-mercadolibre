import { useEffect, useState } from 'react'
import Break from './pages/Break'
import Dashboard from './pages/Dashboard'
import Detail from './pages/Detail'
import Home from './pages/Home'
import Publish from './pages/Publish'

const links = [
  ['#/', 'Buscar'],
  ['#/publicar', 'Publicar'],
  ['#/dashboard', 'Dashboard'],
  ['#/romper', 'Cómo romperlo'],
]

// Con cuatro pantallas alcanza el hash de la URL; no hace falta un router.
function useHash() {
  const [hash, setHash] = useState(location.hash || '#/')
  useEffect(() => {
    const update = () => setHash(location.hash || '#/')
    addEventListener('hashchange', update)
    return () => removeEventListener('hashchange', update)
  }, [])
  return hash
}

export default function App() {
  const hash = useHash()
  const id = hash.startsWith('#/p/') ? hash.slice(4) : null
  return (
    <main className="mx-auto max-w-5xl space-y-6 p-4">
      <header className="flex flex-wrap items-baseline justify-between gap-2">
        <h1 className="text-xl font-bold">¿Cómo funciona Mercado Libre?</h1>
        <nav className="flex flex-wrap gap-4 text-sm">
          {links.map(([href, text]) => (
            <a key={href} href={href} aria-current={hash === href ? 'page' : undefined}
              className={hash === href ? 'font-semibold underline' : 'text-slate-600 hover:underline'}>
              {text}
            </a>
          ))}
        </nav>
      </header>
      {id ? <Detail key={id} id={id} />
        : hash === '#/publicar' ? <Publish />
        : hash === '#/dashboard' ? <Dashboard />
        : hash === '#/romper' ? <Break />
        : <Home />}
    </main>
  )
}
