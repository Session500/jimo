// Verify the exact disk image that will be published, after notarization.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type item struct {
	Version    string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle version"`
	Notes      string `xml:"description"`
	Enclosures []struct {
		URL       string `xml:"url,attr"`
		Length    int    `xml:"length,attr"`
		Hash      string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle sha256,attr"`
		Signature string `xml:"http://www.andymatuschak.org/xml-namespaces/sparkle edSignature,attr"`
	} `xml:"enclosure"`
}

func main() {
	if len(os.Args) != 5 {
		log.Fatal("expected public key, appcast, DMG and version")
	}
	key, err := base64.StdEncoding.DecodeString(os.Args[1])
	if err != nil || len(key) != ed25519.PublicKeySize {
		log.Fatal("invalid public update key")
	}
	feed, err := os.ReadFile(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	var rss struct {
		Items []item `xml:"channel>item"`
	}
	if xml.Unmarshal(feed, &rss) != nil || len(rss.Items) != 1 || len(rss.Items[0].Enclosures) != 1 {
		log.Fatal("expected exactly one macOS update")
	}
	dmg, version := os.Args[3], os.Args[4]
	data, err := os.ReadFile(dmg)
	if err != nil {
		log.Fatal(err)
	}
	release := rss.Items[0]
	pkg := release.Enclosures[0]
	url := "https://github.com/nsgo-dev/jimo/releases/download/v" + version + "/" + filepath.Base(dmg)
	if release.Version != version || strings.TrimSpace(release.Notes) == "" || pkg.URL != url || pkg.Length != len(data) || pkg.Hash != fmt.Sprintf("%x", sha256.Sum256(data)) {
		log.Fatal("appcast does not describe this release")
	}
	sig, err := base64.StdEncoding.DecodeString(pkg.Signature)
	if err != nil || !ed25519.Verify(key, data, sig) {
		log.Fatal("invalid update signature")
	}
}
