package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"gin-blog/internal/model/entity"
	"gin-blog/internal/service"
	"gin-blog/internal/utils"
	"io"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// TODO: 优化 API 路径格式
var optMap = map[string]string{
	"Article":      "文章",
	"BlogInfo":     "博客信息",
	"Category":     "分类",
	"Comment":      "评论",
	"Menu":         "菜单",
	"Message":      "留言",
	"OperationLog": "操作日志",
	"Resource":     "资源权限",
	"Role":         "角色",
	"Tag":          "标签",
	"User":         "用户",
	"Page":         "页面",
	// "Login":        "登录",

	"POST":   "新增或修改",
	"PUT":    "修改",
	"DELETE": "删除",
}

// maxLoggedBodySize 非 multipart 请求体写入日志的最大字节数（超出部分不写入日志，但不影响业务读取）
const maxLoggedBodySize = 2 << 20

func GetOptString(key string) string {
	return optMap[key]
}

// 在 gin 中获取 Response Body 内容: 对 gin 的 ResponseWriter 进行包装, 每次往请求方响应数据时, 将响应数据返回出去
type CustomResponseWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer // 响应体缓存
}

func (w CustomResponseWriter) Write(b []byte) (int, error) {
	w.body.Write(b) // 将响应数据存到缓存中
	return w.ResponseWriter.Write(b)
}

func (w CustomResponseWriter) WriteString(s string) (int, error) {
	w.body.WriteString(s) // 将响应数据存到缓存中
	return w.ResponseWriter.WriteString(s)
}

// 记录操作日志中间件
func OperationLog(authSvc service.AuthService, systemSvc service.SystemService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 不记录 GET 请求操作记录 (太多了)；文件上传记录文件名/大小摘要而非全文请求体
		if c.Request.Method == "GET" {
			c.Next()
			return
		}

		blw := &CustomResponseWriter{
			body:           bytes.NewBufferString(""),
			ResponseWriter: c.Writer,
		}
		c.Writer = blw

		var (
			userId   int
			nickname string
		)
		userId, nickname = currentUserForLog(c, authSvc)

		var paramSummary string
		if isMultipartRequest(c) {
			paramSummary = summarizeMultipartRequest(c)
		} else if c.Request.Body != nil {
			body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxLoggedBodySize))
			if err != nil {
				slog.Error("操作日志读取请求体失败", "err", err)
			} else {
				// 还原完整请求体，保证后续 handler 正常读取
				c.Request.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), c.Request.Body))
				paramSummary = string(body)
			}
		}

		ipAddress := utils.IP.GetIpAddress(c)
		ipSource := utils.IP.GetIpSource(ipAddress)

		moduleName := getOptResource(c.HandlerName())
		operationLog := entity.OperationLog{
			OptModule:     moduleName,
			OptType:       GetOptString(c.Request.Method),
			OptUrl:        c.Request.RequestURI,
			OptMethod:     c.HandlerName(),
			OptDesc:       GetOptString(c.Request.Method) + moduleName, // TODO: 优化
			RequestParam:  paramSummary,
			RequestMethod: c.Request.Method,
			UserId:        userId,
			Nickname:      nickname,
			IpAddress:     ipAddress,
			IpSource:      ipSource,
		}
		c.Next()
		operationLog.ResponseData = blw.body.String() // 从缓存中获取响应体内容

		if err := systemSvc.CreateOperationLog(&operationLog); err != nil {
			// 日志记录失败只记录 error 日志，不影响主流程响应
			slog.Error("操作日志记录失败", "err", err)
		}
	}
}

func isMultipartRequest(c *gin.Context) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.Request.Header.Get("Content-Type"))), "multipart/form-data")
}

type uploadFileSummary struct {
	Field string `json:"field"`
	Name  string `json:"filename"`
	Size  int64  `json:"size"`
}

// summarizeMultipartRequest 解析 multipart 表单，仅记录文件名、大小与非文件字段摘要，不读取文件内容写入日志。
// 解析后 c.Request.MultipartForm 已被缓存，后续 handler 的 FormFile / MultipartForm 调用不受影响。
func summarizeMultipartRequest(c *gin.Context) string {
	const maxMemory = 32 << 20 // 32 MB 内存阈值，超出部分由标准库落临时文件
	if err := c.Request.ParseMultipartForm(maxMemory); err != nil {
		slog.Error("操作日志解析 multipart 摘要失败", "err", err)
		return fmt.Sprintf("[multipart/form-data] content_length=%d (summary unavailable)", c.Request.ContentLength)
	}
	mf := c.Request.MultipartForm
	if mf == nil {
		return "[multipart/form-data] empty form"
	}

	files := make([]uploadFileSummary, 0)
	for field, fhs := range mf.File {
		for _, fh := range fhs {
			if fh == nil {
				continue
			}
			files = append(files, uploadFileSummary{Field: field, Name: fh.Filename, Size: fh.Size})
		}
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Field != files[j].Field {
			return files[i].Field < files[j].Field
		}
		return files[i].Name < files[j].Name
	})

	fields := make(map[string]string, len(mf.Value))
	for k, vs := range mf.Value {
		if len(vs) == 0 {
			continue
		}
		v := vs[0]
		if len(v) > 200 {
			v = v[:200] + "..."
		}
		fields[k] = v
	}

	summary := map[string]interface{}{
		"files":  files,
		"fields": fields,
	}
	b, err := json.Marshal(summary)
	if err != nil {
		slog.Error("操作日志序列化 multipart 摘要失败", "err", err)
		return "[multipart/form-data] summary marshal failed"
	}
	return string(b)
}

var handlerResourceRe = regexp.MustCompile(`\(\*?(?:[^)/]+\.)?([^).]+)\)`)

// getOptResource 从 handler 全名中提取模块名，无法识别时回退到末段名称或 "Unknown"，绝不 panic。
// 例: "gin-blog/api/v1.(*Resource).Delete-fm" => "Resource"
//
//	"gin-blog/internal/api/v1/article.(*ArticleController).Create" => "Article"
func getOptResource(handlerName string) string {
	handlerName = strings.TrimSpace(handlerName)
	if handlerName == "" {
		return "Unknown"
	}

	if m := handlerResourceRe.FindStringSubmatch(handlerName); len(m) > 1 && m[1] != "" {
		name := strings.TrimSuffix(m[1], "Controller")
		if name != "" {
			return name
		}
		return m[1]
	}

	// 非方法表达式时回退到最后一个非空函数/包段，去掉 -fm 后缀
	parts := strings.Split(handlerName, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		p := strings.TrimSuffix(strings.TrimSpace(parts[i]), "-fm")
		if p != "" {
			return p
		}
	}
	return "Unknown"
}

// currentUserForLog 获取日志用用户信息；未登录或未挂载 session 中间件时返回 0/空，绝不 panic 影响主流程
func currentUserForLog(c *gin.Context, authSvc service.AuthService) (userId int, nickname string) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("操作日志获取当前用户失败", "recover", r)
		}
	}()
	if auth, err := CurrentUserAuth(c, authSvc); err == nil && auth != nil {
		userId = auth.UserInfoId
		if auth.UserInfo != nil {
			nickname = auth.UserInfo.Nickname
		}
	}
	return userId, nickname
}
