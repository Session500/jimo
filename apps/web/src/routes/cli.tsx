import { useForm } from '@tanstack/react-form'
import { createFileRoute, Link } from '@tanstack/react-router'
import { actions, commandFor, type Action } from '../product'
import { Command, ShellCode } from '../shared'
import { pageHead } from '../seo'

export const Route = createFileRoute('/cli')({
  head: () => pageHead('cli/', 'Markdown 命令行工具与命令生成器 · 即墨 Jimo', '配置 jimo 命令行，按文件路径生成可复制的终端命令。用脚本新建和追加 Markdown 文稿、导出 HTML、提取大纲或统计字数。'),
  component: CLI,
})

function Composer() {
  const form = useForm({
    defaultValues: { action: 'open' as Action, path: 'notes.md', json: false, source: false },
  })
  return <section>
    <h2>生成命令</h2>
    <div className="fields">
      <form.Field name="action">{field => <label>操作
        <select value={field.state.value} onChange={event => field.handleChange(event.target.value as Action)}>
          {Object.entries(actions).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </label>}</form.Field>
      <form.Field name="path">{field => <label>Markdown 文件路径
        <input value={field.state.value} autoComplete="off" onChange={event => field.handleChange(event.target.value)}/>
      </label>}</form.Field>
    </div>
    <form.Subscribe selector={state => state.values}>{values => {
      const option = values.action === 'open' ? 'source' :
        values.action === 'stats' || values.action === 'outline' ? 'json' : null
      const text = commandFor(values)
      return <>
        {option && <form.Field name={option} key={option}>{field =>
          <label className="option"><input type="checkbox" checked={field.state.value} onChange={event => field.handleChange(event.target.checked)}/>
            {option === 'json' ? '输出 JSON' : '源码模式'}
          </label>}
        </form.Field>}
        {text ? <Command key={text} text={text}/> : <p role="alert">请输入有效的文件路径。</p>}
      </>
    }}</form.Subscribe>
  </section>
}

function CLI() {
  return <main className="doc">
    <h1>命令行</h1>
    <p className="intro">用 jimo 从终端打开文稿，或在脚本里处理 Markdown。</p>
    <section>
      <h2>连接到终端</h2>
      <p>将即墨<Link to="/guide/">安装到「应用程序」</Link>后，在终端创建符号链接。已有同名文件时，命令会停止。</p>
      <Command text={'mkdir -p "$HOME/.local/bin" && ln -s /Applications/Jimo.app/Contents/MacOS/Jimo "$HOME/.local/bin/jimo"'}/>
      <p>将 <code>~/.local/bin</code> 加入当前终端的搜索路径并确认版本。</p>
      <Command text={'export PATH="$HOME/.local/bin:$PATH" && jimo --version'}/>
    </section>
    <Composer/>
    <section>
      <h2>常用选项</h2>
      <p>用专注模式打开第 12 行，等待窗口关闭后再继续执行。</p>
      <Command text="jimo open --focus --line 12 --wait notes.md"/>
      <p>从标准输入读取 Markdown 并导出 HTML。</p>
      <Command text={"printf '%s\\n' '# 写作手记' | jimo export - -o notes.html"}/>
      <p>运行 <ShellCode text="jimo --help"/> 查看全部参数。</p>
    </section>
  </main>
}
