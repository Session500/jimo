const site = 'https://nsgo-dev.github.io/jimo/'
const image = site + 'og.png'
const imageAlt = '即墨 Jimo 的 macOS Markdown 写作界面'

export function pageHead(path: '' | 'guide/' | 'cli/', title: string, description: string) {
  const url = site + path
  const schema = path === '' ? {
    '@type': 'SoftwareApplication',
    name: '即墨 Jimo',
    operatingSystem: 'macOS',
    applicationCategory: 'ProductivityApplication',
    processorRequirements: 'Apple Silicon',
  } : {
    '@type': 'TechArticle',
    headline: title,
    about: { '@type': 'SoftwareApplication', name: '即墨 Jimo', url: site },
  }

  return {
    meta: [
      { title },
      { name: 'description', content: description },
      { name: 'robots', content: 'index, follow, max-image-preview:large' },
      { property: 'og:type', content: path === '' ? 'website' : 'article' },
      { property: 'og:site_name', content: '即墨 Jimo' },
      { property: 'og:locale', content: 'zh_CN' },
      { property: 'og:url', content: url },
      { property: 'og:title', content: title },
      { property: 'og:description', content: description },
      { property: 'og:image', content: image },
      { property: 'og:image:type', content: 'image/png' },
      { property: 'og:image:width', content: '1200' },
      { property: 'og:image:height', content: '630' },
      { property: 'og:image:alt', content: imageAlt },
      { name: 'twitter:card', content: 'summary_large_image' },
      { name: 'twitter:title', content: title },
      { name: 'twitter:description', content: description },
      { name: 'twitter:image', content: image },
      { name: 'twitter:image:alt', content: imageAlt },
    ],
    links: [{ rel: 'canonical', href: url }],
    scripts: [{
      type: 'application/ld+json',
      children: JSON.stringify({ '@context': 'https://schema.org', ...schema, url, image, description, inLanguage: 'zh-CN' }),
    }],
  }
}
