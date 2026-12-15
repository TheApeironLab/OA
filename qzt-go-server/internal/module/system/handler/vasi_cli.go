package handler

import (
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"qzt-go-server/internal/model"
	"qzt-go-server/internal/module/system/service"
)

type cliLaunch struct {
	Port      int
	Challenge string
	State     string
}

func (a *VasiAuth) startCLI(c *gin.Context) {
	port, err := strconv.Atoi(c.Query("port"))
	launch := &cliLaunch{port, c.Query("code_challenge"), c.Query("state")}
	if err != nil || port < 1024 || port > 65535 || !validVasiKey(launch.Challenge) || !validVasiKey(launch.State) {
		c.Status(http.StatusBadRequest)
		return
	}
	a.begin(c, vasiFlow{CLI: launch})
}

func (l cliLaunch) callback() *url.URL {
	return &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(l.Port), Path: "/callback"}
}

var cliConsent = template.Must(template.New("cli").Parse(`<!doctype html><html lang="zh-CN"><meta charset="utf-8">
<title>OA 命令行登录</title><main><h1>允许本机 OA 命令行使用你的账号？</h1>
<p>当前用户 {{.Name}}。授权后 15 分钟内，命令行可以用你的权限操作办公单据和审批。</p>
<p>仅在你刚刚在这台电脑运行了 oa login 时继续。否则请关闭此页。</p>
<a href="{{.URL}}" rel="noreferrer">确认并返回本机命令行</a></main></html>`))

func (l cliLaunch) finish(c *gin.Context, user *model.SysUser) {
	code, err := service.NewCLICode(c.Request.Context(), user, l.Challenge)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	redirect := l.callback()
	redirect.RawQuery = url.Values{"state": {l.State}, "code": {code}}.Encode()
	c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
	c.Header("Content-Type", "text/html; charset=utf-8")
	_ = cliConsent.Execute(c.Writer, gin.H{"Name": user.Nickname, "URL": redirect.String()})
}

func exchangeCLI(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var body struct {
		Code     string `json:"code"`
		Verifier string `json:"code_verifier"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ShouldBindJSON(&body) != nil || !validVasiKey(body.Code) || !validVasiKey(body.Verifier) {
		c.Status(http.StatusBadRequest)
		return
	}
	token, err := service.ExchangeCLICode(c.Request.Context(), body.Code, body.Verifier)
	if err != nil {
		c.Status(http.StatusUnauthorized)
		return
	}
	c.JSON(http.StatusOK, gin.H{"access_token": token, "expires_in": int(service.CLISessionTTL.Seconds())})
}

func logoutCLI(c *gin.Context) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(token, service.CLIPrefix) || !validVasiKey(strings.TrimPrefix(token, service.CLIPrefix)) {
		c.Status(http.StatusUnauthorized)
		return
	}
	if service.RevokeCLI(c.Request.Context(), token) != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	c.Status(http.StatusNoContent)
}
