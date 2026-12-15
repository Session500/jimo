import { createFileRoute, Link } from '@tanstack/react-router'
import { getCoreRowModel, getFilteredRowModel, useReactTable } from '@tanstack/react-table'
import { ArrowRight, Search } from 'lucide-react'
import { useState } from 'react'
import { useRelease, Command } from '../shared'
import { repo } from '../product'
import { pageHead } from '../seo'

export const Route = createFileRoute('/guide')({
  head: () => pageHead('guide/', '安装与快捷键指南 · 即墨 Jimo', '下载、校验和安装即墨，开始第一篇 Markdown 文稿，并查询保存、查找、切换源码和专注模式的快捷键。'),
  component: Guide,
})

const shortcuts = [
  ['新建文稿', '⌘ N'], ['打开文件', '⌘ O'], ['保存', '⌘ S'], ['另存为', '⇧ ⌘ S'],
  ['切换源码', '⌘ /'], ['专注模式', '⇧ ⌘ F'], ['显示或隐藏大纲', '⇧ ⌘ O'],
  ['编辑链接', '⌘ K'], ['查找', '⌘ F'], ['查找下一个', '⌘ G'], ['查找上一个', '⇧ ⌘ G'],
  ['关闭窗口', '⌘ W'], ['退出即墨', '⌘ Q'],
].map(([action, keys]) => ({ action, keys }))

const columns = [{ accessorKey: 'action' }, { accessorKey: 'keys' }]

function Shortcuts() {
  const [term, setTerm] = useState('')
  const table = useReactTable({
    data: shortcuts, columns,
    state: { globalFilter: term.trim() },
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
  })
  const { rows } = table.getRowModel()
  return <section>
    <h2>快捷键</h2>
    <label className="search"><Search size={18}/><input type="search" aria-label="搜索快捷键" placeholder="搜索操作或按键" value={term} onChange={event => setTerm(event.target.value)}/></label>
    <table aria-label="macOS 快捷键"><tbody>
      {rows.map(({ id, original }) => <tr key={id}><th scope="row">{original.action}</th><td><kbd>{original.keys}</kbd></td></tr>)}
    </tbody></table>
    {!rows.length && <p role="status">没有匹配的快捷键</p>}
  </section>
}

function Guide() {
  const release = useRelease()
  const mac = release?.downloads.find(d => d.platform === 'macOS')
  return <main className="doc">
    <h1>使用指南</h1>
    <section id="downloads">
      <h2>下载即墨{release && ' ' + release.tag}</h2>
      {release ? <>
        {[...new Set(release.downloads.map(d => d.platform))].map(platform => <div className="packages" key={platform}>
          <strong>{platform}</strong>
          {release.downloads.filter(d => d.platform === platform).map(d => <a href={d.url} key={d.file} aria-label={platform + ' ' + d.label}>{d.label}</a>)}
        </div>)}
        <div className="packages"><strong>iOS</strong><span>TestFlight 需邀请</span></div>
        <p>下载后请对照 <a href={release.sums}>SHA256SUMS</a> 中的同名文件校验 SHA-256。Windows 安装程序尚未签名。</p>
      </> : <a href={repo + '/releases/latest'}>在 GitHub 下载最新版本</a>}
    </section>
    {mac && <section>
      <h2>在 macOS 上安装</h2>
      <p>通用版支持 Apple Silicon 与 Intel。在下载目录打开终端，运行以下命令校验文件。</p>
      <Command text={'shasum -a 256 ' + mac.file}/>
      <p>校验一致后打开磁盘映像，将 Jimo.app 拖入「应用程序」。复制完成后，在访达侧边栏推出即墨的安装磁盘，再从「应用程序」启动 Jimo。</p>
    </section>}
    <section id="start">
      <h2>第一篇文稿</h2>
      <p>按 <kbd>⌘ N</kbd> 新建文稿，输入 <code># </code> 和标题。按回车开始正文，选中文字即可用工具栏调整格式。按 <kbd>⌘ S</kbd> 保存为本地 Markdown 文件。</p>
      <Link to="/cli/">配置命令行 <ArrowRight size={16}/></Link>
    </section>
    <section>
      <h2>不同文件能做什么</h2>
      <p>以下是开发分支的能力，当前下载版本可能尚未包含。按 <kbd>⌘ O</kbd> 打开文件，菜单会随当前文档变化。</p>
      <table aria-label="开发版文档格式" className="formats"><tbody>
        <tr><th scope="row">Markdown</th><td>编辑正文或源码，审阅修改，导出 PDF 和 HTML。</td></tr>
        <tr><th scope="row">TXT</th><td>按纯文本编辑 UTF-8 文件。保留换行和正文里的 Markdown 符号。</td></tr>
        <tr><th scope="row">PDF</th><td>只读翻页、缩放。文件允许复制且有文字层时，可查找和摘录选中文字。</td></tr>
        <tr><th scope="row">Word</th><td>阅读 DOCX 正文、标题和表格。导入会新建 Markdown 副本，版面和修订信息可能丢失。旧版 DOC 通过系统预览打开。</td></tr>
        <tr><th scope="row">LaTeX</th><td>编辑和查找源码。打开文件不会运行编译器。</td></tr>
      </tbody></table>
      <p>从不同文档选取文字后按 <kbd>⇧ ⌘ E</kbd> 加入摘录。交付前可在摘录面板核对来源、调整顺序和编辑副本。</p>
    </section>
    <Shortcuts/>
  </main>
}
