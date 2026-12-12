import { createFileRoute, Link } from '@tanstack/react-router'
import { getCoreRowModel, getFilteredRowModel, useReactTable } from '@tanstack/react-table'
import { ArrowRight, Search } from 'lucide-react'
import { useState } from 'react'
import { DownloadLink, useRelease, Command } from '../shared'
import { pageHead } from '../seo'

export const Route = createFileRoute('/guide')({
  head: () => pageHead('guide/', '安装与快捷键指南 · 即墨 Jimo', '在 Apple Silicon Mac 上下载、校验和安装即墨，开始第一篇 Markdown 文稿，并查询保存、查找、切换源码和专注模式的快捷键。'),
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
  const { file, sums, tag, notarizationVerified } = useRelease()
  return <main className="doc">
    <h1>使用指南</h1>
    <p className="intro">即墨 {tag} · macOS · Apple Silicon</p>
    <DownloadLink/>
    <section>
      <h2>安装即墨</h2>
      {notarizationVerified && <p>此版本由 YLDM Co., Ltd. 使用 Developer ID 签名，已通过 Apple 公证。团队 ID 为 <code>LXCL4Z68GU</code>。</p>}
      <p>将压缩包和 <a href={sums}>SHA256SUMS</a> 下载到同一目录。在该目录打开终端，运行校验命令。</p>
      <Command text="shasum -a 256 -c SHA256SUMS"/>
      <p>确认 <code>{file}</code> 显示 <code>OK</code> 后解压，将 Jimo.app 拖入「应用程序」。</p>
    </section>
    <section>
      <h2>第一篇文稿</h2>
      <p>按 <kbd>⌘ N</kbd> 新建文稿，输入 <code># </code> 和标题。按回车开始正文，选中文字即可用工具栏调整格式。按 <kbd>⌘ S</kbd> 保存为本地 Markdown 文件。</p>
      <Link to="/cli/">配置命令行 <ArrowRight size={16}/></Link>
    </section>
    <Shortcuts/>
  </main>
}
