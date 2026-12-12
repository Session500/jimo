import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createRootRoute, HeadContent, Link, Scripts } from '@tanstack/react-router'
import { ArrowUpRight } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import logo from '../../../desktop/assets/Icon.svg?url'
import styles from '../site.css?url'
import { repo } from '../product'

export const Route = createRootRoute({
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      { title: '即墨 Jimo · 原生 Markdown 编辑器' },
      { name: 'description', content: '即墨是一款基于 NSGo 的 macOS 原生 Markdown 编辑器，支持即时排版、源码编辑、专注写作与命令行操作。' },
    ],
    links: [{ rel: 'icon', href: logo }, { rel: 'stylesheet', href: styles }],
  }),
  shellComponent: Shell,
})

function Shell({ children }: { children: ReactNode }) {
  const [client] = useState(() => new QueryClient())
  return <html lang="zh-CN">
    <head><HeadContent/></head>
    <body>
      <QueryClientProvider client={client}>
        <header className="bar">
          <Link to="/" className="brand"><img src={logo} width="44" height="44" alt=""/>即墨 <span>Jimo</span></Link>
          <nav aria-label="主导航">
            <Link to="/" activeOptions={{ exact: true }}>概览</Link>
            <Link to="/guide/">使用指南</Link>
            <Link to="/cli/">命令行</Link>
          </nav>
          <a className="github" href={repo} aria-label="GitHub">
            <svg width="21" height="21" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
              <path d="M8 0C3.58 0 0 3.58 0 8a8 8 0 0 0 5.47 7.59c.4.07.55-.17.55-.39v-1.49c-2.23.49-2.7-.94-2.7-.94-.36-.93-.89-1.18-.89-1.18-.73-.5.05-.49.05-.49.81.06 1.24.83 1.24.83.71 1.23 1.87.88 2.33.67.07-.52.28-.87.51-1.07-1.78-.2-3.65-.89-3.65-3.96 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.22 2.2.82a7.65 7.65 0 0 1 4 0c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.28.82 2.15 0 3.08-1.87 3.75-3.66 3.95.29.25.55.74.55 1.49v2.2c0 .22.15.46.55.39A8 8 0 0 0 16 8c0-4.42-3.58-8-8-8Z"/>
            </svg>
            <span>GitHub</span><ArrowUpRight size={15}/>
          </a>
        </header>
        {children}
        <footer><span>即墨 Jimo · Built with NSGo</span><a href={repo + '/releases'}>版本记录</a><a href={repo + '/issues'}>反馈问题</a></footer>
      </QueryClientProvider>
      <Scripts/>
    </body>
  </html>
}
