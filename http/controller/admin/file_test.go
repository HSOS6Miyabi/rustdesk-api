package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLegacyUploadRejectsMissingFile(t *testing.T) {
	router:=gin.New()
	router.POST("/upload",(&File{}).Upload)
	request:=httptest.NewRequest(http.MethodPost,"/upload",strings.NewReader(""))
	response:=httptest.NewRecorder()
	router.ServeHTTP(response,request)
	if response.Code!=http.StatusOK||!strings.Contains(response.Body.String(),`"code":101`){
		t.Fatalf("missing file returned %d %s",response.Code,response.Body.String())
	}
}
