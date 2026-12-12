export const repo = 'https://github.com/nsgo-dev/jimo'
export const stable = 'v0.2.1'

export function downloadFor(tag: string) {
  const file = 'Jimo-' + tag.slice(1) + '-macos-arm64.zip'
  const base = repo + '/releases/download/' + tag + '/'
  return { tag, file, zip: base + file, sums: base + 'SHA256SUMS', notarizationVerified: tag === 'v0.2.1' }
}

export function releaseFrom(data: unknown) {
  if (data && typeof data === 'object' && 'tag_name' in data && 'assets' in data) {
    const tag = data.tag_name
    // A cached response may still point to the original ad hoc build.
    if (tag === 'v0.2.0') return downloadFor(stable)
    if (typeof tag === 'string' && /^v\d+\.\d+\.\d+$/.test(tag) && Array.isArray(data.assets)) {
      const release = downloadFor(tag)
      const names = data.assets.map(asset => asset?.name)
      if (names.includes(release.file) && names.includes('SHA256SUMS')) return release
    }
  }
  return downloadFor(stable)
}

export const actions = { open: '打开文稿', new: '新建文件', append: '追加文本', export: '导出 HTML', outline: '提取大纲', stats: '字数统计' }
export type Action = keyof typeof actions

function quote(path: string) {
  return "'" + path.replaceAll("'", "'\\''") + "'"
}

export function commandFor(values: { action: Action, path: string, source: boolean, json: boolean }) {
  const { action, path, source, json } = values
  if (!path.trim() || path === '-' || /[\r\n\0]/.test(path)) return ''
  const args = ['jimo', action]
  if (action === 'open' && source) args.push('--source')
  if ((action === 'outline' || action === 'stats') && json) args.push('--json')
  if (action === 'export') args.push('-o', quote(path.replace(/\.md$/i, '') + '.html'))
  args.push('--', quote(path))
  const prefix = action === 'append' ? "printf '%s\\n' '新增一段文字' | " : ''
  return prefix + args.join(' ')
}
