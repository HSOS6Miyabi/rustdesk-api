package router

import (
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "sync"

 "github.com/gin-gonic/gin"
)

var consoleAssets = []string{"style.css", "client-local.js", "passkey.js", "device-group-manager.js", "avatar.js", "app.js"}

func consoleFileHash(content []byte) string {
 digest := sha256.Sum256(content)
 return hex.EncodeToString(digest[:])[:20]
}

type consoleCachedFile struct {
 info os.FileInfo
 content []byte
 hash string
}

type consoleCache struct {
 root string
 mu sync.Mutex
 files map[string]consoleCachedFile
 indexKey string
 index []byte
 indexETag string
 revision string
}

func newConsoleCache(root string) *consoleCache {
 return &consoleCache{root: root, files: make(map[string]consoleCachedFile)}
}

// Callers hold mu. Cached byte slices are immutable after publication.
func (cache *consoleCache) read(name string) (consoleCachedFile, error) {
 path := filepath.Join(cache.root, name)
 info, err := os.Stat(path)
 if err != nil { return consoleCachedFile{}, err }
 if entry, ok := cache.files[name]; ok && os.SameFile(info, entry.info) &&
    info.Size() == entry.info.Size() && info.ModTime().Equal(entry.info.ModTime()) {
  return entry, nil
 }
 // Read from a single open file so its metadata describes the returned bytes.
 file, err := os.Open(path)
 if err != nil { return consoleCachedFile{}, err }
 defer file.Close()
 info, err = file.Stat()
 if err != nil { return consoleCachedFile{}, err }
 content, err := io.ReadAll(file)
 if err != nil { return consoleCachedFile{}, err }
 entry := consoleCachedFile{info:info, content:content, hash:consoleFileHash(content)}
 cache.files[name] = entry
 return entry, nil
}

func (cache *consoleCache) asset(name string) (consoleCachedFile, error) {
 cache.mu.Lock()
 defer cache.mu.Unlock()
 return cache.read(name)
}

func (cache *consoleCache) indexDocument() ([]byte, string, string, error) {
 cache.mu.Lock()
 defer cache.mu.Unlock()
 template, err := cache.read("index.html")
 if err != nil { return nil, "", "", err }
 hashes := make(map[string]string, len(consoleAssets))
 var revision strings.Builder
 for _, name := range consoleAssets {
  asset, err := cache.read(name)
  if err != nil { return nil, "", "", err }
  hashes[name] = asset.hash
  revision.WriteString(asset.hash)
 }
 key := template.hash + revision.String()
 if key == cache.indexKey { return cache.index, cache.indexETag, cache.revision, nil }
 cache.revision = consoleFileHash([]byte(revision.String()))
 document := string(template.content)
 for _, name := range consoleAssets {
  document = strings.ReplaceAll(document, "/_admin/"+name, "/_admin/assets/"+hashes[name]+"/"+name)
 }
 document = strings.Replace(document, "</head>",
  `<meta name="rustdesk-console-revision" content="`+cache.revision+`">`+"\n</head>", 1)
 cache.index = []byte(document)
 cache.indexETag = `"`+consoleFileHash(cache.index)+`"`
 cache.indexKey = key
 return cache.index, cache.indexETag, cache.revision, nil
}

func (cache *consoleCache) serveIndex(c *gin.Context) {
 payload, etag, revision, err := cache.indexDocument()
 if err != nil { c.Status(http.StatusInternalServerError); return }
 c.Header("Cache-Control", "private, max-age=0, must-revalidate")
 c.Header("ETag", etag)
 c.Header("X-RustDesk-Console-Revision", revision)
 if c.GetHeader("If-None-Match") == etag { c.Status(http.StatusNotModified); return }
 c.Data(http.StatusOK, "text/html; charset=utf-8", payload)
}

func consoleResourceHandler(root string) gin.HandlerFunc {
 cache := newConsoleCache(root)
 return func(c *gin.Context) {
  name := strings.TrimPrefix(c.Param("filepath"), "/")
  if name == "" || name == "index.html" { cache.serveIndex(c); return }
  if strings.HasPrefix(name, "assets/") {
   fragments := strings.Split(name, "/")
   if len(fragments) != 3 { c.Status(http.StatusNotFound); return }
   expectedHash, assetName := fragments[1], fragments[2]
   valid := false
   for _, allowed := range consoleAssets { if assetName == allowed { valid = true; break } }
   if !valid { c.Status(http.StatusNotFound); return }
   asset, err := cache.asset(assetName)
   if err != nil {
    if errors.Is(err, os.ErrNotExist) { c.Status(http.StatusNotFound) } else { c.Status(http.StatusInternalServerError) }
    return
   }
   actualHash := asset.hash
   if expectedHash != actualHash { c.Status(http.StatusNotFound); return }
   etag := `"` + actualHash + `"`
   c.Header("Cache-Control", "public, max-age=31536000, immutable")
   c.Header("ETag", etag)
   c.Header("X-Content-Type-Options", "nosniff")
   if c.GetHeader("If-None-Match") == etag { c.Status(http.StatusNotModified); return }
   contentType := "application/javascript; charset=utf-8"
   if filepath.Ext(assetName) == ".css" { contentType = "text/css; charset=utf-8" }
   c.Data(http.StatusOK, contentType, asset.content)
   return
  }
  c.Header("Cache-Control", "public, max-age=3600, must-revalidate")
  http.StripPrefix("/_admin/", http.FileServer(http.Dir(root))).ServeHTTP(c.Writer, c.Request)
 }
}
