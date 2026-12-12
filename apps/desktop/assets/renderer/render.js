// This document contains only the jobs, never the user's HTML.
(async () => {
  const result = {items: []};
  const jobs = JSON.parse(document.getElementById('jobs').textContent);
  let index = 0;
  try {
    if (window.mermaid) {
      mermaid.initialize({startOnLoad: false, securityLevel: 'strict', htmlLabels: false,
        flowchart: {htmlLabels: false}, deterministicIds: true, deterministicIDSeed: 'jimo',
        maxTextSize: 50000, maxEdges: 500, suppressErrorRendering: true});
    }
    for (const job of jobs) {
      const source = job.source;
      if (job.type === 'mermaid') {
        // Keep diagram configuration under the application's control.
        if (/%%\s*\{|^\s*---|^\s*click\s|<\s*(?:img|script|iframe)\b/im.test(source)) {
          throw Error('Unsupported diagram directive');
        }
        const {svg} = await mermaid.render('jimo' + index, source);
        const parsed = new DOMParser().parseFromString(svg, 'image/svg+xml');
        if (parsed.querySelector('parsererror,script,image,iframe') || !parsed.querySelector('svg')) {
          throw Error('Unsupported SVG');
        }
        // Keep SVG out of the exported document tree. No callbacks, links or SVG scripts.
        result.items.push('<img class="diagram" alt="Mermaid" src="data:image/svg+xml;base64,' +
          btoa(unescape(encodeURIComponent(svg))) + '">');
      } else {
        const display = job.type === 'display';
        const markup = katex.renderToString(source, {output:'mathml', displayMode:display,
          throwOnError:true, strict:'error', trust:false, maxExpand:1000, maxSize:32});
        const template = document.createElement('template');
        template.innerHTML = markup;
        const math = template.content.querySelector('math');
        if (!math || template.content.querySelector('merror, [href], [src], [mathcolor="#cc0000"]')) {
          throw Error('Unsupported formula');
        }
        for (const element of [math, ...math.querySelectorAll('*')]) {
          if (element.namespaceURI !== 'http://www.w3.org/1998/Math/MathML' ||
              Array.from(element.attributes).some(a => /^on|href|src|style/i.test(a.name))) {
            throw Error('Unexpected MathML');
          }
        }
        result.items.push('<span dir="ltr" class="' + job.type + '">' + math.outerHTML + '</span>');
      }
      index++;
    }
  } catch (e) {
    result.error = String(e.message || e).slice(0, 220);
  }
  document.body.textContent = 'JIMO:' + btoa(unescape(encodeURIComponent(JSON.stringify(result))));
})();
