package platform_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Maimai06/tempo-ai-answer/internal/browser"
	"github.com/Maimai06/tempo-ai-answer/internal/platform"
)

func TestLoginRestartsAndRecoversWithStaleSPARoute(t *testing.T) {
	if os.Getenv("TEMPO_BROWSER_TEST") != "1" {
		t.Skip("需要浏览器 fixture")
	}
	var expired atomic.Bool
	var submissions atomic.Int32
	var dropFirst atomic.Bool
	dropFirst.Store(true)
	expired.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		valid := func() bool {
			cookie, err := r.Cookie("fixture_session")
			return err == nil && cookie.Value == "valid" && !expired.Load()
		}
		switch r.URL.Path {
		case "/tempo-talents/":
			_, _ = fmt.Fprint(w, `<!doctype html><html><body><form id="stale"><input type="text" class="el-input__inner"><input type="password" class="el-input__inner"><button type="button" class="login-button">旧表单</button></form><div id="root">缓存的课堂页</div><script>
function render(){
 if(location.hash!=='#/login'){document.getElementById('root').textContent='缓存的课堂页';return;}
 document.getElementById('root').innerHTML='<form><input type="text" class="el-input__inner"><input type="password" class="el-input__inner"><button type="button" class="login-button">登录</button></form>';
 setTimeout(()=>{document.getElementById('root').innerHTML='<form><input style="display:none" class="el-input__inner"><input type="text" class="el-input__inner"><input type="password" class="el-input__inner"><button type="button" class="login-button">登录</button></form>';
 document.querySelector('#root button').onclick=async()=>{const form=new URLSearchParams();form.set('username',document.querySelector('#root input[type=text]').value);form.set('password',document.querySelector('#root input[type=password]').value);const r=await fetch('/fixture-login',{method:'POST',body:form});if((await r.text())==='ok')location.hash='#/classroom';else{document.querySelector('#root input[type=text]').value='';document.querySelector('#root input[type=password]').value='';}};},250);
}
window.onhashchange=render;render();</script></body></html>`)
		case "/fixture-login":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if r.Form.Get("username") != "fixture-user" || r.Form.Get("password") != "fixture-password" {
				t.Error("incorrect form fields submitted")
				w.WriteHeader(400)
				return
			}
			submissions.Add(1)
			if dropFirst.Swap(false) {
				_, _ = fmt.Fprint(w, "retry")
				return
			}
			expired.Store(false)
			http.SetCookie(w, &http.Cookie{Name: "fixture_session", Value: "valid", HttpOnly: true, Path: "/", MaxAge: 3600})
			_, _ = fmt.Fprint(w, "ok")
		case "/gateway/tempo-talents/api/tt-common/user/current":
			if !valid() {
				w.WriteHeader(200)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"success":true,"data":{"name":"测试用户"}}`)
		case "/gateway/tempo-talents/api/tt-classroom/list":
			if !valid() {
				w.WriteHeader(200)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"success":true,"data":{"classroomListInfo":{"rows":[]}}}`)
		default:
			w.WriteHeader(204)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	profile := t.TempDir()
	for run := 0; run < 2; run++ {
		session, err := browser.Start(ctx, profile, true)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer func() {
				if err := session.Close(); err != nil {
					t.Error(err)
				}
			}()
			client := platform.Client{Page: session.Root, BaseURL: server.URL + "/tempo-talents/", Username: "fixture-user", Password: "fixture-password"}
			user, err := client.Login(ctx)
			if err != nil || user.Name != "测试用户" {
				t.Fatalf("startup %d: user=%+v err=%v", run, user, err)
			}
			if submissions.Load() != 2 {
				t.Fatalf("startup %d lost persistent session; login submissions=%d", run, submissions.Load())
			}
			if run == 1 {
				expired.Store(true)
				if err := client.CheckSession(ctx); err != nil {
					t.Fatal(err)
				}
				if submissions.Load() != 3 {
					t.Fatalf("monitor did not restore login: %d", submissions.Load())
				}
				expired.Store(true)
				if _, err := client.ListClassrooms(ctx); err != nil {
					t.Fatal(err)
				}
				if submissions.Load() != 4 {
					t.Fatalf("gateway retry did not restore login: %d", submissions.Load())
				}
			}
		}()
	}
}
