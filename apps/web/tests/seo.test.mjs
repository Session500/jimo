import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { pageHead } from '../src/seo.ts'

const sitemap = readFileSync(new URL('../public/sitemap.xml', import.meta.url), 'utf8')

for (const path of ['', 'guide/', 'cli/']) {
  test('canonical URL and share metadata for /jimo/' + path, () => {
    const url = 'https://nsgo-dev.github.io/jimo/' + path
    const { links, meta, scripts } = pageHead(path, '即墨', 'Markdown 编辑器')
    const fields = Object.fromEntries(meta.map(item => [item.name ?? item.property, item.content]))
    assert.equal(links.find(link => link.rel === 'canonical').href, url)
    assert.equal(fields['og:url'], url)
    assert.equal(fields['og:description'], fields.description)
    assert.equal(fields['og:image'], 'https://nsgo-dev.github.io/jimo/og.png')
    assert.equal(fields['twitter:image'], fields['og:image'])
    const schema = JSON.parse(scripts[0].children)
    assert.equal(schema.url, url)
    assert.equal(schema['@type'], path ? 'TechArticle' : 'SoftwareApplication')
    assert.ok(sitemap.includes('<loc>' + url + '</loc>'))
  })
}
