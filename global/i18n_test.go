package global

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nicksnyder/go-i18n/v2/i18n"
)

func TestInitI18nIgnoresUnrelatedShortFileNames(t *testing.T) {
	oldPath,oldLang,oldLocalizer:=Config.Gin.ResourcesPath,Config.Lang,Localizer
	defer func(){Config.Gin.ResourcesPath,Config.Lang,Localizer=oldPath,oldLang,oldLocalizer}()
	Config.Gin.ResourcesPath=t.TempDir()
	Config.Lang="en"
	dir:=filepath.Join(Config.Gin.ResourcesPath,"i18n")
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,"x"),[]byte("ignored"),0600);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,"en.toml"),[]byte("[Hello]\nother = \"Hello\"\n"),0600);err!=nil{t.Fatal(err)}
	InitI18n()
	if got,err:=Localizer("").LocalizeMessage(&i18n.Message{ID:"Hello"});err!=nil||got!="Hello"{
		t.Fatalf("translation not loaded: %q %v",got,err)
	}
}
