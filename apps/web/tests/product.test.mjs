import assert from 'node:assert/strict'
import { test } from 'node:test'
import { commandFor, downloadFor, releaseFrom, stable } from '../src/product.ts'

test('upgrade the download only when both assets are published', () => {
  const tag_name = 'v0.3.1'
  const assets = [{ name: 'Jimo-0.3.1-macos-arm64.zip' }, { name: 'SHA256SUMS' }]
  const release = releaseFrom({ tag_name, assets })
  assert.equal(release.notarizationVerified, false)
  assert.equal(release.mac, 'https://github.com/nsgo-dev/jimo/releases/download/v0.3.1/Jimo-0.3.1-macos-arm64.zip')
  assert.equal(release.sums, 'https://github.com/nsgo-dev/jimo/releases/download/v0.3.1/SHA256SUMS')
  for (const data of [null, {}, { tag_name, assets: assets.slice(1) }, { tag_name, assets: assets.slice(0, 1) }, { tag_name: '../latest', assets }]) {
    assert.deepEqual(releaseFrom(data), downloadFor(stable))
  }
})

test('keep the verified build when GitHub is unavailable or still returns the ad hoc release', () => {
  const cached = { tag_name: 'v0.2.0', assets: [{ name: 'Jimo-0.2.0-macos-arm64.zip' }, { name: 'SHA256SUMS' }] }
  for (const data of [null, cached]) {
    const release = releaseFrom(data)
    assert.equal(release.tag, 'v0.3.0')
    assert.equal(release.notarizationVerified, true)
  }
})

test('only expose known assets from the same stable release with a checksum manifest', () => {
  const tag_name = 'v0.3.1'
  const assets = [
    'jimo-0.3.1-macos-universal.dmg', 'jimo-0.3.1-android-arm64.apk', 'jimo-0.3.1-windows-arm64-setup.exe',
    'jimo-0.3.1-linux-x64.tar.gz', 'jimo-0.3.1-linux-x64.deb', 'jimo-0.3.0-linux-arm64.deb', 'unknown.exe',
  ].map(name => ({ name, browser_download_url: 'https://example.invalid/' }))
  assert.deepEqual(releaseFrom({ tag_name, assets }), downloadFor(stable))
  assets.push({ name: 'SHA256SUMS' })
  const release = releaseFrom({ tag_name, assets })
  assert.equal(release.file, 'jimo-0.3.1-macos-universal.dmg')
  assert.equal(release.downloads.length, 4)
  assert.deepEqual(release.downloads.map(d => d.file).sort(), assets.slice(1, 5).map(d => d.name).sort())
  assert.ok(release.downloads.every(d => d.url === 'https://github.com/nsgo-dev/jimo/releases/download/v0.3.1/' + d.file))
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
