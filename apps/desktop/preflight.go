package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"regexp"

	"jimo/apps/desktop/locales"
)

// Measure a private copy at the actual printable width after font loading.
// The printer receives the original script-free HTML with its original CSP.
const measureWidth = `
window.addEventListener("load",async()=>{
  await document.fonts.ready;
  const box = document.body.getBoundingClientRect();
  let status = "OK";
  const blocks = document.querySelectorAll("img,math,table,pre,blockquote,th,td,p,li,h1,h2,h3,h4,h5,h6");
  for (const [i,el] of blocks.entries()) {
    const rect = el.getBoundingClientRect();
    if (rect.width && (rect.right>box.right+2 || rect.left<box.left-2 ||
        (el.clientWidth && el.scrollWidth > el.clientWidth+2))) {
      status = el.localName+" #"+(i+1)+" "+Math.ceil(Math.max(rect.width,el.scrollWidth))+"px / "+Math.round(box.width)+"px";
      break;
    }
    if (el.localName==="img" && !el.naturalWidth) {
      status="img #"+(i+1);
      break;
    }
  }
  document.body.textContent="JIMO-CHECK:"+status;
});
`

var printStatus = regexp.MustCompile(`<body>JIMO-CHECK:([^<]{1,90})</body>`)

func checkPrintWidth(ctx context.Context, dir string, html []byte) error {
	// Narrow papers, wide tables, formulas and images need actual layout.
	// Plain text and code wrap within the printable area.
	if !bytes.Contains(html, []byte("<table")) && !bytes.Contains(html, []byte("<math")) && !bytes.Contains(html, []byte("<img")) {
		return nil
	}
	nonce := rand.Text()
	page := bytes.Replace(html, []byte("default-src 'none';"), []byte("default-src 'none'; script-src 'nonce-"+nonce+"';"), 1)
	probe := `<style>body{width:var(--print-width)}</style><script nonce="` + nonce + `">` + measureWidth + `</script></body>`
	page = bytes.Replace(page, []byte("</body>"), []byte(probe), 1)
	cmd, err := localChrome(ctx, dir, page, "--dump-dom", "--virtual-time-budget=10000")
	if err != nil {
		return err
	}
	out, err := cmd.Output()
	if err != nil {
		return &problem{message: locales.Messages.ChromeFailed, cause: err}
	}
	fields := printStatus.FindSubmatch(out)
	if len(fields) != 2 {
		return issue(locales.Messages.PreviewFailed)
	}
	if string(fields[1]) != "OK" {
		return &problem{message: locales.Messages.PreviewFailed, detail: string(fields[1])}
	}
	return nil
}
