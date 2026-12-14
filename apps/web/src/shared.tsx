import { useQuery } from '@tanstack/react-query'
import { Check, Copy } from 'lucide-react'
import { useRef, useState, type Ref } from 'react'
import { latestRelease, releaseFrom } from './product'
import { highlightCommand } from './shell'

declare const __JIMO_RELEASE__: ReturnType<typeof releaseFrom>

export function useRelease() {
  return useQuery({
    queryKey: ['jimo-release'],
    queryFn: async ({ signal }) => {
      const response = await fetch(latestRelease, { signal })
      if (!response.ok) throw new Error('Release lookup failed')
      return releaseFrom(await response.json(), __JIMO_RELEASE__)
    },
    retry: false,
    staleTime: 15 * 60 * 1000,
  }).data ?? __JIMO_RELEASE__
}

export function ShellCode({ text, ref }: { text: string, ref?: Ref<HTMLElement> }) {
  return <code ref={ref} className="shell" dangerouslySetInnerHTML={{ __html: highlightCommand(text) }}/>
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
    <ShellCode ref={code} text={text}/>
    <button type="button" onClick={copy} aria-label="复制命令">
      {status === '已复制' ? <Check size={17}/> : <Copy size={17}/>}
      <span role="status">{status}</span>
    </button>
  </div>
}
