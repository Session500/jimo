import hljs from 'highlight.js/lib/core'
import bash from 'highlight.js/lib/languages/bash'

const shell = hljs.newInstance()
shell.registerLanguage('bash', api => {
  const grammar = bash(api)
  grammar.contains.unshift(
    { scope: 'meta', match: /^\$(?= )/ },
    { scope: 'built_in', match: /(?<!\S)(?:jimo|shasum)(?=\s|$)/ },
    { scope: 'keyword', match: /(?<!\S)(?:open|new|append|outline|stats|export)(?=\s|$)/ },
    { scope: 'attr', match: /(?<!\S)--?[a-z][a-z-]*/ },
    { scope: 'operator', match: /&&|\|/ },
  )
  return grammar
})

export function highlightCommand(text: string) {
  return shell.highlight(text, { language: 'bash' }).value
}
