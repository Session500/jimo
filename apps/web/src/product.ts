export const repo = 'https://github.com/nsgo-dev/jimo'
export const latestRelease = 'https://api.github.com/repos/nsgo-dev/jimo/releases/latest'

const packages = [
  ['macOS', '通用版 · DMG', 'macos-universal.dmg'],
  ['Windows', 'x64', 'windows-x64-setup.exe'],
  ['Windows', 'ARM64', 'windows-arm64-setup.exe'],
  ['Linux', 'x64 · DEB', 'linux-x64.deb'],
  ['Linux', 'ARM64 · DEB', 'linux-arm64.deb'],
  ['Linux', 'x64 · tar.gz', 'linux-x64.tar.gz'],
  ['Linux', 'ARM64 · tar.gz', 'linux-arm64.tar.gz'],
  ['Android', 'ARM64 · APK', 'android-arm64.apk'],
] as const

function downloadFor(tag: string) {
  const prefix = 'jimo-' + tag.slice(1) + '-'
  const base = repo + '/releases/download/' + tag + '/'
  const downloads = packages.map(([platform, label, suffix]) => {
    const file = prefix + suffix
    return { platform, label, file, url: base + file }
  })
  return { tag, downloads, sums: base + 'SHA256SUMS' }
}

type Release = ReturnType<typeof downloadFor>

export function releaseFrom(data: unknown, fallback: Release | null = null): Release | null {
  if (!data || typeof data !== 'object' || !('tag_name' in data) || !('assets' in data)) return fallback
  if (('draft' in data && data.draft) || ('prerelease' in data && data.prerelease)) return fallback
  const tag = data.tag_name
  if (typeof tag !== 'string' || !/^v\d+\.\d+\.\d+$/.test(tag) || !Array.isArray(data.assets)) return fallback
  if (fallback && tag.localeCompare(fallback.tag, 'en', { numeric: true }) <= 0) return fallback

  // GitHub can expose a release before all uploads finish. Keep one complete set of links.
  const names = new Set(data.assets.filter(asset => asset?.state === 'uploaded').map(asset => asset.name))
  const release = downloadFor(tag)
  if (!names.has('SHA256SUMS') || !release.downloads.every(d => names.has(d.file))) return fallback
  return release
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
