import { useQuery } from '@tanstack/react-query'
import { Check, Copy, Download } from 'lucide-react'
import { useRef, useState } from 'react'
import { downloadFor, releaseFrom, stable } from './product'

export function useRelease() {
  return useQuery({
    queryKey: ['jimo-release'],
    queryFn: async ({ signal }) => {
      const response = await fetch('https://api.github.com/repos/nsgo-dev/jimo/releases/latest', { signal })
      if (!response.ok) throw new Error('Release lookup failed')
      return releaseFrom(await response.json())
    },
    retry: false,
    staleTime: 15 * 60 * 1000,
  }).data ?? downloadFor(stable)
}

export function DownloadLink() {
  const { mac } = useRelease()
  return <a className="button primary" href={mac}><Download size={18}/>下载 macOS 版</a>
}

export function Command({ text }: { text: string }) {
  const [status, setStatus] = useState('')
  const code = useRef<HTMLElement>(null)
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setStatus('已复制')
    } catch {
      if (code.current) window.getSelection()?.selectAllChildren(code.current)
      setStatus('请手动复制')
    }
    window.setTimeout(() => setStatus(''), 2000)
  }
  return <div className="command">
    <code ref={code}>{text}</code>
    <button type="button" onClick={copy} aria-label="复制命令">
      {status === '已复制' ? <Check size={17}/> : <Copy size={17}/>}
      <span role="status">{status}</span>
    </button>
  </div>
}
