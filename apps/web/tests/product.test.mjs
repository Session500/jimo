import assert from 'node:assert/strict'
import { test } from 'node:test'
import { commandFor, releaseFrom } from '../src/product.ts'
import { highlightCommand } from '../src/shell.ts'

test('highlight shell commands while escaping user-supplied paths', () => {
  const result = highlightCommand('$ jimo open --source -- \'<notes>.md\'')
  assert.match(result, /hljs-built_in">jimo</)
  assert.match(result, /hljs-keyword">open</)
  assert.match(result, /hljs-attr">--source</)
  assert.match(result, /hljs-string"/)
  assert.ok(result.includes('&lt;notes&gt;.md'))
  assert.ok(!result.includes('<notes>'))
  assert.ok(highlightCommand('shasum -a 256 jimo-1.0.0-macos-universal.dmg').endsWith(' jimo-1.0.0-macos-universal.dmg'))
})

function published(version) {
  const files = [
    'macos-universal.dmg', 'windows-x64-setup.exe', 'windows-arm64-setup.exe',
    'linux-x64.deb', 'linux-arm64.deb', 'linux-x64.tar.gz', 'linux-arm64.tar.gz', 'android-arm64.apk',
  ].map(suffix => 'jimo-' + version + '-' + suffix)
  const assets = [...files, 'SHA256SUMS'].map(name => ({ name, state: 'uploaded', browser_download_url: 'https://example.invalid/' }))
  return { tag_name: 'v' + version, assets }
}

test('link all eight packages and checksums from the same stable release', () => {
  const data = published('0.3.1')
  data.assets.push({ name: 'unknown.exe' }, { name: 'jimo-0.3.0-linux-arm64.deb' })
  const release = releaseFrom(data)
  const base = 'https://github.com/nsgo-dev/jimo/releases/download/v0.3.1/'
  assert.equal(release.sums, base + 'SHA256SUMS')
  assert.deepEqual(release.downloads.map(d => d.url), data.assets.slice(0, 8).map(asset => base + asset.name))
  assert.deepEqual([...new Set(release.downloads.map(d => d.platform))], ['macOS', 'Windows', 'Linux', 'Android'])
})

test('reject incomplete, unpublished and malformed releases without fabricating links', () => {
  const data = published('0.3.2')
  for (const asset of data.assets) {
    assert.equal(releaseFrom({ ...data, assets: data.assets.filter(a => a !== asset) }), null)
  }
  for (const invalid of [null, {}, { ...data, draft: true }, { ...data, prerelease: true }, { ...data, tag_name: '../latest' }]) {
    assert.equal(releaseFrom(invalid), null)
  }
  data.assets[0].state = 'starter'
  assert.equal(releaseFrom(data), null)
})

test('preserve the built release on stale or invalid responses and accept newer patch numbers', () => {
  const built = releaseFrom(published('0.3.9'))
  assert.ok(built)
  for (const response of [null, published('0.3.8'), published('0.2.10'), { tag_name: 'v0.2.0', assets: [] }]) {
    assert.deepEqual(releaseFrom(response, built), built)
  }
  assert.equal(releaseFrom(published('0.3.10'), built).tag, 'v0.3.10')
})

test('quote paths literally and terminate flag parsing', () => {
  assert.equal(commandFor({ action: 'open', source: true, path: '-n' }), "jimo open --source -- '-n'")
  assert.equal(commandFor({ action: 'new', path: "O'Neil $HOME.md" }), "jimo new -- 'O'\\''Neil $HOME.md'")
  assert.equal(commandFor({ action: 'export', path: '每日 笔记.MD' }), "jimo export -o '每日 笔记.html' -- '每日 笔记.MD'")
})

test('only emit options supported by the selected action', () => {
  const values = { source: true, json: true, path: 'notes.md' }
  for (const action of ['outline', 'stats']) {
    assert.equal(commandFor({ ...values, action }), "jimo " + action + " --json -- 'notes.md'")
  }
  assert.equal(commandFor({ ...values, action: 'append' }), "printf '%s\\n' '新增一段文字' | jimo append -- 'notes.md'")
})

test('reject blank paths, stdin and control characters', () => {
  for (const path of ['', '  ', '-', 'a\n.md', '\r', '\0.md']) {
    assert.equal(commandFor({ action: 'open', path }), '')
  }
})
