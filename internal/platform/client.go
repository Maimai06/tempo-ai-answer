// Package platform 只在浏览器页面上下文发平台 fetch，保留 Cookie 与网关头。
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

const gateway = "/gateway/tempo-talents/api"

// Page 是 CDP 页面的最小接口，允许离线 fixture 验证协议。
type Page interface {
	Eval(context.Context, string, any) error
	Navigate(context.Context, string) error
}

// Client 持有页面会话、账号与运行期课堂，不使用全局配置。
type Client struct {
	mu                                       sync.Mutex
	Page                                     Page
	BaseURL, Username, Password, ClassroomID string
	Log                                      func(string)
}
type response struct {
	Status int       `json:"status"`
	JSON   *envelope `json:"json"`
	URL    string    `json:"url"`
	HTML   bool      `json:"html"`
	Empty  bool      `json:"empty"`
}
type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}

type apiFailure struct {
	path    string
	status  int
	message string
}

func (e *apiFailure) Error() string {
	return fmt.Sprintf("平台接口 %s 未成功（HTTP %d），请检查会话或实践环境", e.path, e.status)
}

// LogDetail 仅供私有日志记录平台业务错误；Message 不进入终端提示。
func (e *apiFailure) LogDetail() string {
	message := strings.Join(strings.Fields(e.message), " ")
	if runes := []rune(message); len(runes) > 240 {
		message = string(runes[:240]) + "…"
	}
	if message == "" {
		return e.Error()
	}
	return e.Error() + "；平台消息：" + message
}

func requiresLogin(r response) bool {
	if r.Status == 401 || r.Status == 302 || r.HTML && (strings.Contains(strings.ToLower(r.URL), "login") || r.URL != "" && !strings.Contains(r.URL, gateway)) {
		return true
	}
	if r.JSON == nil || r.JSON.Success {
		return false
	}
	message := strings.ToLower(strings.Join(strings.Fields(r.JSON.Message), ""))
	for _, marker := range []string{
		"登录已过期", "登陆已过期", "登录过期", "登陆过期", "登录失效", "登陆失效", "会话已过期", "会话过期", "未登录",
		"sessionexpired", "sessionhasexpired", "notloggedin",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// sessionMissing 只用于用户状态接口；部分网关在会话失效时返回 HTTP 200 空正文。
func sessionMissing(r response) bool {
	return requiresLogin(r) || r.Status == 200 && (r.Empty || r.JSON != nil && r.JSON.Success && (len(r.JSON.Data) == 0 || string(r.JSON.Data) == "null"))
}

func (c *Client) fetch(ctx context.Context, path, method string, data url.Values) (response, error) {
	u, e := url.Parse(c.BaseURL)
	if e != nil {
		return response{}, e
	}
	prefix := strings.TrimRight(u.Path, "/")
	if i := strings.LastIndex(prefix, "/tempo-talents"); i >= 0 {
		prefix = prefix[:i]
	}
	u.Path = prefix + path
	u.RawPath = ""
	if method == "GET" {
		u.RawQuery = data.Encode()
	}
	args := map[string]any{"url": u.String(), "method": method, "body": data.Encode()}
	b, e := json.Marshal(args)
	if e != nil {
		return response{}, e
	}
	js := `(async(a)=>{const opt={method:a.method,credentials:'include',cache:'no-store',headers:{'X-Requested-With':'XMLHttpRequest'}};if(a.method!=='GET'){opt.headers['Content-Type']='application/x-www-form-urlencoded; charset=UTF-8';opt.body=a.body}const r=await fetch(a.url,opt);const text=await r.text();let json=null;try{json=JSON.parse(text)}catch{}return {status:r.status,json,url:r.url,empty:text.trim().length===0,html:/^\s*<(?:!doctype|html)/i.test(text)}})(` + string(b) + `)`
	var r response
	e = c.Page.Eval(ctx, js, &r)
	return r, e
}
func (c *Client) current(ctx context.Context) (core.User, bool) {
	r, e := c.fetch(ctx, gateway+"/tt-common/user/current", "GET", nil)
	if e != nil || r.Status != 200 || r.JSON == nil || !r.JSON.Success || string(r.JSON.Data) == "null" {
		return core.User{}, false
	}
	var u core.User
	if e = json.Unmarshal(r.JSON.Data, &u); e != nil || u.Name == "" {
		return core.User{}, false
	}
	return u, true
}

// Login 复用持久 profile，验证码交由可见浏览器中的用户完成。
func (c *Client) Login(ctx context.Context) (core.User, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.login(ctx)
}

func (c *Client) login(ctx context.Context) (core.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	if e := c.Page.Navigate(ctx, c.BaseURL); e != nil {
		return core.User{}, fmt.Errorf("打开平台失败: %w", e)
	}
	if e := core.Wait(ctx, 2500*time.Millisecond); e != nil {
		return core.User{}, e
	}
	if u, ok := c.current(ctx); ok {
		return u, nil
	}
	// SPA 可保留已失效的用户缓存与课堂路由，必须明确进入登录页后再等表单。
	loginURL, err := url.Parse(c.BaseURL)
	if err != nil {
		return core.User{}, fmt.Errorf("平台登录地址无效: %w", err)
	}
	loginURL.Fragment, loginURL.RawFragment = "/login", ""
	if err := c.Page.Navigate(ctx, loginURL.String()); err != nil {
		return core.User{}, fmt.Errorf("打开平台登录页失败: %w", err)
	}
	for {
		filled, err := c.submitLogin(ctx, false)
		if err != nil {
			return core.User{}, err
		}
		if filled {
			break
		}
		if err := core.Wait(ctx, time.Second); err != nil {
			return core.User{}, fmt.Errorf("等待平台登录表单超时或已取消: %w", err)
		}
	}
	if c.Log != nil {
		c.Log("正在登录；若有验证码，请在浏览器中完成")
	}
	lastSubmission, retries := time.Now(), 0
	for {
		if err := core.Wait(ctx, time.Second); err != nil {
			return core.User{}, fmt.Errorf("平台登录超时或已取消: %w", err)
		}
		if u, ok := c.current(ctx); ok {
			return u, nil
		}
		// 表单重建可能清空已填写内容；仅在没有验证提示且两个输入都为空时重填，最多两次。
		if retries < 2 && time.Since(lastSubmission) >= 3*time.Second {
			submitted, err := c.submitLogin(ctx, true)
			if err != nil {
				return core.User{}, err
			}
			if submitted {
				retries++
				lastSubmission = time.Now()
				if c.Log != nil {
					c.Log("登录页已重新加载，正在恢复自动填写")
				}
			}
		}
	}
}

// submitLogin 等待最新可见表单稳定后填写，onlyEmpty 防止覆盖人工输入或重复提交错误凭据。
func (c *Client) submitLogin(ctx context.Context, onlyEmpty bool) (bool, error) {
	credentials, _ := json.Marshal([]any{c.Username, c.Password, onlyEmpty})
	js := `(async(a)=>{const visible=e=>{const r=e.getBoundingClientRect();return r.width>0&&r.height>0};const button=[...document.querySelectorAll('button.login-button')].filter(e=>visible(e)&&!e.disabled).at(-1);if(!button||document.readyState!=='complete')return false;const form=button.closest('form')||document;const inputs=[...form.querySelectorAll('input.el-input__inner')].filter(visible);const password=inputs.find(e=>e.type==='password'),account=inputs.find(e=>['text','email','tel'].includes(e.type)&&!/验证码|captcha/i.test(e.placeholder+' '+e.name));if(!account||!password)return false;if(a[2]&&(account.value||password.value||/验证码|captcha/i.test(document.body.innerText)||[...document.querySelectorAll('.el-message,.el-form-item__error')].some(visible)))return false;await new Promise(resolve=>setTimeout(resolve,500));if(!account.isConnected||!password.isConnected||!button.isConnected||[...document.querySelectorAll('button.login-button')].filter(e=>visible(e)&&!e.disabled).at(-1)!==button)return false;for(const [input,value] of [[account,a[0]],[password,a[1]]]){Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,value);input.dispatchEvent(new Event('input',{bubbles:true}));input.dispatchEvent(new Event('change',{bubbles:true}))}await new Promise(resolve=>setTimeout(resolve,0));if(!account.isConnected||!password.isConnected||account.value!==a[0]||password.value!==a[1]||button.disabled)return false;button.click();return true})(` + string(credentials) + `)`
	var filled bool
	if err := c.Page.Eval(ctx, js, &filled); err != nil {
		return false, fmt.Errorf("读取平台登录表单失败: %w", err)
	}
	return filled, nil
}

// CheckSession 定时检查当前平台用户；只在用户态缺失或明确失效时重新登录。
func (c *Client) CheckSession(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	r, err := c.fetch(ctx, gateway+"/tt-common/user/current", "GET", nil)
	if err != nil {
		return fmt.Errorf("检查平台登录态失败: %w", err)
	}
	if sessionMissing(r) {
		return c.relogin(ctx)
	}
	if r.Status == 200 && r.JSON != nil && r.JSON.Success {
		var user core.User
		if err := json.Unmarshal(r.JSON.Data, &user); err != nil {
			return fmt.Errorf("平台登录态检查数据格式错误: %w", err)
		}
		if strings.TrimSpace(user.Name) == "" {
			return errors.New("平台登录态检查未返回有效用户")
		}
		return nil
	}
	return fmt.Errorf("平台登录态检查异常（HTTP %d）", r.Status)
}

func (c *Client) relogin(ctx context.Context) error {
	if c.Log != nil {
		c.Log("检测到平台登录态已失效，正在重新登录")
	}
	if _, err := c.login(ctx); err != nil {
		return fmt.Errorf("平台登录态失效，重新登录失败: %w", err)
	}
	if c.Log != nil {
		c.Log("平台登录态已恢复")
	}
	return nil
}

// API 检查网关响应，最多重登一次；不在错误中回显响应与凭据。
func (c *Client) API(ctx context.Context, path, method string, data url.Values, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	relogged := false
	for attempt := 0; attempt < 3; attempt++ {
		r, e := c.fetch(ctx, gateway+path, method, data)
		if e != nil {
			if method != "GET" || attempt == 2 {
				return fmt.Errorf("平台请求失败 %s: %w", path, e)
			}
			if e = core.Wait(ctx, time.Second); e != nil {
				return e
			}
			continue
		}
		needsLogin := requiresLogin(r)
		if !needsLogin && !relogged && r.Status == 200 && r.Empty {
			// 业务请求空响应可能有其他原因，先确认用户状态，避免盲目重放写请求。
			current, err := c.fetch(ctx, gateway+"/tt-common/user/current", "GET", nil)
			if err != nil {
				return fmt.Errorf("确认平台登录态失败: %w", err)
			}
			needsLogin = sessionMissing(current)
		}
		if needsLogin && !relogged {
			relogged = true
			if e = c.relogin(ctx); e != nil {
				return e
			}
			continue
		}
		if r.Status != 200 || r.JSON == nil || !r.JSON.Success {
			failure := &apiFailure{path: path, status: r.Status}
			if r.JSON != nil {
				failure.message = r.JSON.Message
			}
			return failure
		}
		if out == nil {
			return nil
		}
		if e = json.Unmarshal(r.JSON.Data, out); e != nil {
			return fmt.Errorf("平台接口 %s 数据格式错误: %w", path, e)
		}
		return nil
	}
	return fmt.Errorf("平台接口 %s 重试次数耗尽", path)
}
func vals(pairs ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return v
}

// ListClassrooms 读取用户已加入的进行中课堂。
func (c *Client) ListClassrooms(ctx context.Context) ([]core.Classroom, error) {
	var data struct {
		Info struct {
			Rows []core.Classroom `json:"rows"`
		} `json:"classroomListInfo"`
	}
	e := c.API(ctx, "/tt-classroom/list", "POST", vals("classroomStatus", "started", "page", "1", "rows", "50", "schoolYear", ""), &data)
	return data.Info.Rows, e
}

// EnsureClassroom 保留已指定课堂，仅在唯一课堂时自动选择，拒绝多课堂默认取首项。
func (c *Client) EnsureClassroom(ctx context.Context) error {
	if c.ClassroomID != "" && !strings.HasPrefix(c.ClassroomID, "YOUR_") {
		return nil
	}
	cs, e := c.ListClassrooms(ctx)
	if e != nil {
		return e
	}
	if len(cs) == 0 {
		return errors.New("没有找到已加入的课堂")
	}
	if len(cs) > 1 {
		return errors.New("有多个课堂，请先明确选择课堂")
	}
	if cs[0].ID == "" {
		return errors.New("课堂列表缺少课堂 ID")
	}
	c.ClassroomID = string(cs[0].ID)
	return nil
}

// ListCourses 拍平章节与实验，补齐所属章节及稳定编号。
func (c *Client) ListCourses(ctx context.Context, kind string) ([]core.Course, error) {
	var chapters []core.Course
	e := c.API(ctx, "/tt-classroom/classroomCourseListDetail", "POST", vals("classroomId", c.ClassroomID, "coursesName", "", "coursesState", "allStudent", "coursesType", kind), &chapters)
	if e != nil {
		return nil, e
	}
	out := []core.Course{}
	for i, ch := range chapters {
		no := ch.Sort
		if no == 0 {
			no = i + 1
		}
		for _, v := range ch.Children {
			v.Chapter = ch.Label()
			v.ChapterNo = no
			v.CourseNo = v.Sort
			v.CourseID = core.ID(v.Identifier())
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		for _, v := range chapters {
			if v.Type != "chapter" {
				out = append(out, v)
			}
		}
	}
	for i, course := range out {
		if course.Identifier() == "" {
			return nil, fmt.Errorf("课程列表第 %d 个实验缺少实验 ID，请检查平台课程数据", i+1)
		}
	}
	return out, nil
}

// ListSteps 读取某实验的关卡和完成状态。
func (c *Client) ListSteps(ctx context.Context, id string) ([]core.StepRef, error) {
	var data struct {
		Rows []core.StepRef `json:"rows"`
	}
	e := c.API(ctx, "/tt-course-challenge/challenge/list", "GET", vals("courseId", id, "classroomId", c.ClassroomID, "page", "1", "rows", "1000"), &data)
	return data.Rows, e
}

// Prepare 必要时初始化实践环境，并在限定时间内等待就绪。
func (c *Client) Prepare(ctx context.Context, id string) ([]core.StepRef, error) {
	if s, e := c.ListSteps(ctx, id); e == nil && len(s) > 0 {
		return s, nil
	}
	if e := c.API(ctx, "/tt-course-challenge/environment/initialize", "POST", vals("courseId", id, "classroomId", c.ClassroomID), nil); e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	for {
		if e := core.Wait(ctx, 3*time.Second); e != nil {
			return nil, fmt.Errorf("实践环境启动超时或取消: %w", e)
		}
		if s, e := c.ListSteps(ctx, id); e == nil && len(s) > 0 {
			return s, nil
		}
	}
}

// GetStep 读取原始题目详情。
func (c *Client) GetStep(ctx context.Context, id string) (core.Step, error) {
	var s core.Step
	e := c.API(ctx, "/tt-course-challenge/challenge", "GET", vals("courseStepId", id, "classroomId", c.ClassroomID), &s)
	if s.ID == "" {
		s.ID = core.ID(id)
	}
	return s, e
}
func (c *Client) save(ctx context.Context, id, key string, payload any) error {
	b, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	return c.API(ctx, "/tt-course-challenge/challenge/save", "POST", vals("courseStepId", id, "classroomId", c.ClassroomID, "newElapsedTime", "5", key, string(b)), nil)
}

// Evaluate 保存代码、等待同步、触发并轮询评测。
func (c *Client) Evaluate(ctx context.Context, id string, codes []core.Code) (core.Result, error) {
	if e := c.save(ctx, id, "codeJson", codes); e != nil {
		return core.Result{}, e
	}
	if e := core.Wait(ctx, 1500*time.Millisecond); e != nil {
		return core.Result{}, e
	}
	var ticket string
	if e := c.API(ctx, "/tt-course-challenge/challenge/code/verification/start", "POST", vals("courseStepId", id, "classroomId", c.ClassroomID), &ticket); e != nil {
		return core.Result{}, e
	}
	if ticket == "" {
		return core.Result{}, errors.New("评测未返回 ticket")
	}
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	for {
		var r core.Result
		e := c.API(ctx, "/tt-course-challenge/challenge/code/verification", "GET", vals("courseStepId", id, "classroomId", c.ClassroomID, "ticket", ticket), &r)
		if e != nil {
			return r, e
		}
		switch strings.ToLower(r.Phase) {
		case "succeeded", "failed", "error":
			return r, nil
		}
		if r.Phase == "" && len(r.Trials) > 0 {
			return r, nil
		}
		if e = core.Wait(ctx, 2*time.Second); e != nil {
			return r, fmt.Errorf("评测未完成: %w", e)
		}
	}
}

// EvaluateSelect 保存选择题答案并读取同步评测结果。
func (c *Client) EvaluateSelect(ctx context.Context, id string, choices []core.Choice) (core.Result, error) {
	if e := c.save(ctx, id, "selectOrJudgeJson", choices); e != nil {
		return core.Result{}, e
	}
	if e := core.Wait(ctx, time.Second); e != nil {
		return core.Result{}, e
	}
	var r core.Result
	e := c.API(ctx, "/tt-course-challenge/challenge/select-and-judge/verification", "POST", vals("classroomId", c.ClassroomID, "courseStepId", id), &r)
	return r, e
}
