package global

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

func InitI18n() {
	bundle := i18n.NewBundle(language.English)
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	dir := filepath.Join(Config.Gin.ResourcesPath, "i18n")
	fileInfos, err := os.ReadDir(dir)
	if err != nil {
		panic(err)
	}
	for _, fileInfo := range fileInfos {
		if fileInfo.IsDir() || !strings.HasSuffix(fileInfo.Name(), ".toml") {
			continue
		}
		if _, err := bundle.LoadMessageFile(filepath.Join(dir, fileInfo.Name())); err != nil {
			if Logger != nil {
				Logger.WithError(err).Warnf("cannot load translation file %s", fileInfo.Name())
			}
		}
	}
	Localizer = func(lang string) *i18n.Localizer {
		if lang == "" {
			lang = Config.Lang
		}
		return i18n.NewLocalizer(bundle, lang, "en")
	}
}
