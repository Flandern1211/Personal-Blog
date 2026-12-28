package middleware

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gin-blog/internal/model/entity"
	"gin-blog/internal/service"

	"github.com/gin-gonic/gin"
)

type fakeOpLogSystemSvc struct {
	service.SystemService
	logs      []*entity.OperationLog
	createErr error
}

func (f *fakeOpLogSystemSvc) CreateOperationLog(log *entity.OperationLog) error {
	if f.createErr != nil {
		return f.createErr
	}
	cp := *log
	f.logs = append(f.logs, &cp)
	return nil
}

// # AC-09 getOptResource 对各种 handler 字符串均不 panic
func TestGetOptResourceRobust(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"gin-blog/api/v1.(*Resource).Delete-fm", "Resource"},
		{"gin-blog/internal/api/v1/article.(*ArticleController).Create", "Article"},
		{"pkg/pkg2.(*RoleController).Update", "Role"},
		{"", "Unknown"},
		{"   ", "Unknown"},
		{".", "Unknown"},
		{"..", "Unknown"},
		{"foo", "foo"},
		{"a.b", "b"},
		{"x()", "x"},
	}
	for _, c := range cases {
		got := getOptResource(c.in) // 不 panic
		if got == "" {
			t.Fatalf("getOptResource(%q) 不应返回空字符串", c.in)
		}
		if c.in == "gin-blog/api/v1.(*Resource).Delete-fm" && got != c.want {
			t.Fatalf("getOptResource(%q) = %q, want %q", c.in, got, c.want)
		}
		if c.in == "gin-blog/internal/api/v1/article.(*ArticleController).Create" && got != c.want {
			t.Fatalf("getOptResource(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// # AC-09 日志记录失败只记 error 日志，不修改主流程响应
func TestOperationLogCreateFailureDoesNotAffectResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sysSvc := &fakeOpLogSystemSvc{createErr: errors.New("db down")}
	r := gin.New()
	r.Use(OperationLog(nil, sysSvc))
	r.POST("/api/article", func(c *gin.Context) {
		c.JSON(200, gin.H{"code": 0, "message": "success", "data": "ok"})
	})

	body := strings.NewReader(`{"title":"hello"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/article", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("状态码不应被改变: got %d", w.Code)
	}
	if w.Body.String() != `{"code":0,"data":"ok","message":"success"}` {
		t.Fatalf("响应体不应被日志失败覆盖: got %s", w.Body.String())
	}
}

// # AC-09 multipart 文件上传也可记录文件名/大小摘要，不存全文请求体且不破坏 handler 文件读取
func TestOperationLogMultipartUploadSummary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sysSvc := &fakeOpLogSystemSvc{}

	r := gin.New()
	r.Use(OperationLog(nil, sysSvc))
	r.POST("/upload", func(c *gin.Context) {
		fh, err := c.FormFile("file")
		if err != nil {
			c.JSON(400, gin.H{"err": err.Error()})
			return
		}
		c.JSON(200, gin.H{"code": 0, "filename": fh.Filename, "size": fh.Size})
	})

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "cover.png")
	if err != nil {
		t.Fatal(err)
	}
	fileContent := strings.Repeat("A", 4096)
	if _, err := fw.Write([]byte(fileContent)); err != nil {
		t.Fatal(err)
	}
	_ = mw.WriteField("title", "my-cover")
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != 200 || !strings.Contains(w.Body.String(), `"filename":"cover.png"`) {
		t.Fatalf("handler 读取上传文件失败: status=%d body=%s", w.Code, w.Body.String())
	}
	if len(sysSvc.logs) != 1 {
		t.Fatalf("文件上传操作应记录一条日志, got %d", len(sysSvc.logs))
	}
	logEntry := sysSvc.logs[0]
	if !strings.Contains(logEntry.RequestParam, "cover.png") || !strings.Contains(logEntry.RequestParam, "4096") {
		t.Fatalf("日志应包含文件名与大小摘要: %s", logEntry.RequestParam)
	}
	if strings.Contains(logEntry.RequestParam, strings.Repeat("A", 200)) {
		t.Fatalf("日志不应包含文件全文内容")
	}
}
