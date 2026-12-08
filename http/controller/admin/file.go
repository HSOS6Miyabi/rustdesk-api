package admin

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/lib/storage"
	"github.com/lejianwen/rustdesk-api/v2/lib/upload"
)

type File struct{}

func (f *File) OssToken(c *gin.Context) {
	if global.Oss == nil || global.Oss.AccessKeyId == "" || global.Oss.AccessKeySecret == "" ||
		global.Oss.Host == "" || global.Oss.ExpireTime <= 0 || global.Oss.MaxByte <= 0 {
		response.Fail(c, 101, "对象存储上传尚未配置")
		return
	}
	response.Success(c, global.Oss.GetPolicyToken(""))
}

type FileBack struct {
	upload.CallbackBaseForm
	Url string `json:"url"`
}

func (f *File) Notify(c *gin.Context) {
	if global.Oss == nil || !global.Oss.Verify(c.Request) {
		response.Fail(c, 101, "无效的对象存储回调")
		return
	}
	fm := &FileBack{}
	if err := c.ShouldBind(fm); err != nil || fm.Filename == "" {
		response.Fail(c, 101, "无效的上传文件信息")
		return
	}
	fm.Url = strings.TrimRight(global.Config.Oss.Host, "/") + "/" + (&url.URL{Path: fm.Filename}).EscapedPath()
	response.Success(c, fm)
}

func (f *File) Upload(c *gin.Context) {
	limit := global.Config.Oss.MaxByte
	if limit <= 0 || limit > 1<<30 {
		limit = storage.DefaultMaxBytes
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit+(1<<20))
	file, err := c.FormFile("file")
	if err != nil || file == nil || file.Size < 0 || file.Size > limit {
		response.Fail(c, 101, "请选择大小符合限制的上传文件")
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	name := file.Filename
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		response.Fail(c, 101, "文件名称无效")
		return
	}
	source, err := file.Open()
	if err != nil {
		response.Error(c, "无法读取上传文件")
		return
	}
	defer source.Close()
	date := time.Now().Format("20060102")
	dir := filepath.Join(global.Config.Gin.ResourcesPath, "public", "upload", date)
	if err := os.MkdirAll(dir, 0750); err != nil {
		response.Error(c, "无法创建上传目录")
		return
	}
	extension := filepath.Ext(name)
	if len(extension) > 20 {
		extension = ""
	}
	destination, err := os.CreateTemp(dir, "upload-*"+extension)
	if err != nil {
		response.Error(c, "无法保存上传文件")
		return
	}
	saved := false
	defer func() {
		destination.Close()
		if !saved {
			os.Remove(destination.Name())
		}
	}()
	n, err := io.Copy(destination, io.LimitReader(source, limit+1))
	if err != nil || n != file.Size || n > limit {
		response.Error(c, "上传文件内容不完整或超出大小限制")
		return
	}
	if err := destination.Close(); err != nil {
		response.Error(c, "无法完成文件保存")
		return
	}
	saved = true
	response.Success(c, gin.H{"url": "/upload/" + date + "/" + url.PathEscape(filepath.Base(destination.Name()))})
}
