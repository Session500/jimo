import { createFileRoute, Link } from '@tanstack/react-router'
import { useHotkey } from '@tanstack/react-hotkeys'
import { useCreateStore, useSelector } from '@tanstack/react-store'
import { ArrowRight, ChevronRight, CodeXml, Download, Feather, Maximize2, PenLine, Scan, SquareTerminal, X } from 'lucide-react'
import { useRef } from 'react'
import { useRelease } from '../shared'
import { repo } from '../product'
import { pageHead } from '../seo'

export const Route = createFileRoute('/')({
  head: () => pageHead('', '即墨 Jimo · 原生 Markdown 编辑器', '即墨是一款基于 NSGo 的原生 Markdown 编辑器。即时排版、源码和专注模式随时切换，也可通过命令行导出 HTML、提取大纲和统计字数。'),
  component: Home,
})

const modes = [
  { name: '写作', icon: PenLine, image: 'writing', caption: '边写边排版，用大纲跳转到任意章节。' },
  { name: '源码', icon: CodeXml, image: 'source', caption: '直接修改 Markdown 标记，随时切回排版后的文稿。' },
  { name: '专注', icon: Scan, image: 'focus', caption: '收起工具栏和大纲，只留一页文字。' },
]

function Preview() {
  const store = useCreateStore(0)
  const index = useSelector(store, value => value)
  const mode = modes[index]
  const dialog = useRef<HTMLDialogElement>(null)
  const box = useRef<HTMLDivElement>(null)
  function move(step: number) {
    store.setState(current => (current + step + modes.length) % modes.length)
  }
  useHotkey('ArrowLeft', () => move(-1), { target: box })
  useHotkey('ArrowRight', () => move(1), { target: box })
  const controls = <div className="switch" role="group" aria-label="切换编辑模式">
    {modes.map(({ name, icon: Icon }, i) =>
      <button key={name} aria-pressed={i === index} onClick={() => store.setState(() => i)}><Icon size={15}/>{name}</button>)}
  </div>
  const screenshot = <img className="shot" width="2200" height="1560" src={import.meta.env.BASE_URL + mode.image + '.png'} alt={'即墨 · ' + mode.name + '模式'}/>
  return <div className="preview" ref={box}>
    <div className="window">
      <div className="titlebar">
        <div className="lights" aria-hidden="true"><i/><i/><i/></div>
        {controls}
        <button aria-label="放大预览" onClick={() => dialog.current?.showModal()}><Maximize2 size={16}/></button>
      </div>
      {screenshot}
    </div>
    <p aria-live="polite">{mode.caption}</p>
    <dialog ref={dialog} aria-label="编辑器预览">
      <div className="titlebar">{controls}<button aria-label="关闭预览" onClick={() => dialog.current?.close()}><X size={19}/></button></div>
      {screenshot}
    </dialog>
  </div>
}

function Home() {
  const release = useRelease()
  const platforms = [...new Set(release?.downloads.map(d => d.platform))]
  return <main>
    <section className="hero">
      <img className="landscape" alt="" src={import.meta.env.BASE_URL + 'ink-landscape.webp'}/>
      <a className="release" href={repo + (release ? '/releases/tag/' + release.tag : '/releases/latest')}><Feather size={15}/>{release?.tag ?? '最新版本'}<span/>查看更新<ChevronRight size={14}/></a>
      <h1>落笔，<em>即成文。</em></h1>
      <p className="lead">即墨，专注本地写作的原生 Markdown 编辑器。</p>
      <div className="actions">
        <Link className="button primary" to="/guide/" hash="downloads"><Download size={18}/>全平台下载</Link>
        <Link className="button" to="/guide/" hash="start">快速上手<ArrowRight size={17}/></Link>
      </div>
      {release && <p className="note">{[...platforms, 'iOS 需邀请'].join(' · ')}</p>}
    </section>
    <Preview/>
    <section className="terminal">
      <div><h2><SquareTerminal size={26}/>在终端里继续写</h2>
        <p>打开文稿、提取大纲，或将 Markdown 导出为 HTML。</p>
        <Link to="/cli/">生成命令 <ArrowRight size={16}/></Link>
      </div>
      <pre><span>$</span> jimo open notes.md{'\n'}<span>$</span> jimo outline notes.md --json{'\n'}<span>$</span> jimo export notes.md -o notes.html</pre>
    </section>
  </main>
}
